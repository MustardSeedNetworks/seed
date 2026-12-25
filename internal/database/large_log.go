package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const (
	// largeLog is the size above which the write-ahead log is written back
	// beside the running service. Below it that takes a moment, and whichever
	// write comes first does it.
	largeLog = 64 * megabyte
	// readLogStall is how long reading a log may stand still.
	readLogStall = 15 * time.Minute
	readLogTell  = 30 * time.Second
	// The log's index has 8 bytes for every page of the log, which take 4120
	// bytes there: 4096 for the page, 24 before it.
	indexPerPage = 8
	loggedPage   = 4096 + 24
	percent      = 100
	// writeBackRetry is the pause before a failed attempt is made again, and
	// writeBackAttempts how many may fail before ordinary writes do it again.
	writeBackRetry    = time.Minute
	writeBackAttempts = 5
	// writeBackStop is how long Close waits for it. A stop takes up to
	// shutdownTimeoutSeconds before that, and launchd allows 20 seconds.
	writeBackStop = 3 * time.Second

	// waitBriefly is for emptying the log, which holds up writers while it waits
	// for readers: much less than a writer waits, or that would lose its row.
	waitBriefly = "PRAGMA busy_timeout(1000)"
)

// errStalledLog is a log whose reading stood still.
var errStalledLog = errors.New("the disk does not answer")

// readLargeLog has SQLite read a large write-ahead log that a crash left, which
// the first connection has to do before it can answer. The function it returns
// ends that connection: until another one is open, the next would read the log
// again.
//
// SQLite cannot be interrupted while it reads the log. When it gets nowhere for
// as long as stall, the read is left behind, and nothing may open the database
// after it: Seed ends, without the function. Any other failure is for the caller's own connection to
// report.
func readLargeLog(path, uriPath string, stall time.Duration, p Progress) (func(), error) {
	nothing := func() {}
	size, err := fileSize(path + walSuffix)
	if err != nil || size < largeLog {
		return nothing, err
	}
	// SQLite deletes the log of an empty database, see refuseUnusable.
	if stored, storedErr := fileSize(path); storedErr != nil || stored == 0 {
		return nothing, storedErr
	}
	conn, err := sql.Open("sqlite", "file:"+uriPath+"?mode=ro")
	if err != nil {
		return nothing, fmt.Errorf("read the database's log: %w", err)
	}
	log := logging.GetLogger()
	log.Info("Reading the database's log after an unclean stop",
		"file", path+walSuffix, "megabytes", size/megabyte)
	beginStep(context.Background(), p, "reading the database's log after an unclean stop")
	read := make(chan error, 1)
	go func() {
		var tables int
		read <- conn.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM sqlite_schema").Scan(&tables)
	}()
	err = followLogRead(read, path+shmSuffix, size, stall, p)
	if errors.Is(err, errStalledLog) {
		closeLater := func() {
			if readErr := <-read; readErr != nil {
				log.Warn("Could not read the database's log", "error", readErr)
			}
			_ = conn.Close()
		}
		return closeLater, fmt.Errorf("read the log %s (%d MB): no progress for %s: %w",
			path+walSuffix, size/megabyte, stall, err)
	}
	if err != nil {
		log.Warn("Could not read the database's log", "error", err)
	}
	return func() { _ = conn.Close() }, nil
}

// followLogRead waits for read, however long it takes, as long as it gets on.
// SQLite extends the log's index for every 4096 pages that it has read, and
// reports nothing else until it has read all of them. A limit on the whole
// would fail every start alike, since each reads the log from its beginning.
func followLogRead(read <-chan error, index string, logged int64, stall time.Duration, p Progress) error {
	look := time.NewTicker(min(stall, time.Second))
	defer look.Stop()
	var known int64
	grown, told := time.Now(), time.Now()
	for {
		select {
		case err := <-read:
			return err
		case <-look.C:
		}
		if size, err := fileSize(index); err == nil && size != known {
			if size > known {
				advance(p)
			}
			known, grown = size, time.Now()
		}
		if time.Since(grown) >= stall {
			return errStalledLog
		}
		if time.Since(told) >= readLogTell {
			told = time.Now()
			// The last part of the index is not full, so this can come out higher.
			read := min(logged, known/indexPerPage*loggedPage)
			logging.GetLogger().Info("Still reading the database's log", "percent", percent*read/logged)
		}
	}
}

// logWriteBack is the background work of writeBackLog.
type logWriteBack struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// writeBackLog has a large write-ahead log, as a migration or a crash leaves
// it, written back into the database in the background. The write that found it
// large would otherwise do so, for minutes, and Seed may not listen yet. Until
// then the log is kept, see logRule.
func (db *DB) writeBackLog(dsn string, retry time.Duration) error {
	size, err := fileSize(db.path + walSuffix)
	if err != nil {
		return fmt.Errorf("measure the write-ahead log: %w", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	if err = db.keepLog(ctx, size >= largeLog); err != nil {
		cancel()
		return fmt.Errorf("set up the write-ahead log: %w", err)
	}
	if size < largeLog {
		cancel()
		return nil
	}
	// Closing the last connection would write the log back as well.
	db.writeConn.SetConnMaxLifetime(0)
	logging.GetLogger().InfoContext(ctx, "Writing the database's log back in the background",
		"megabytes", size/megabyte)
	db.writeBack = &logWriteBack{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(db.writeBack.done)
		db.keepWritingBack(ctx, dsn, retry, freeSpace)
	}()
	return nil
}

func (db *DB) keepWritingBack(
	ctx context.Context, dsn string, retry time.Duration, free func(dir string) (uint64, error),
) {
	log := logging.GetLogger()
	copied := false
	// It stays open between the attempts: writeConn's can be gone for a moment,
	// and closing the last connection would write the log back.
	var conn *sql.DB
	defer func() {
		if conn != nil {
			_ = conn.Close()
		}
	}()
	for failed := 1; ; failed++ {
		var pages int
		var err error
		if conn == nil {
			conn, err = openHandle(dsn)
		}
		if err == nil {
			pages, err = db.writeBackOnce(ctx, conn, free)
		}
		if space, ok := errors.AsType[*logSpaceError](err); ok {
			db.logNeedsMB.Store(space.megabytesToFree())
		} else {
			db.logNeedsMB.Store(0)
		}
		copied = copied || pages > 0
		if err == nil {
			log.InfoContext(ctx, "The database's log is written back")
			return
		}
		if ctx.Err() != nil {
			return
		}
		switch {
		case errors.Is(err, errNoRoomToWriteBack):
			keepErr := db.keepLog(ctx, true)
			log.WarnContext(ctx, "Could not write the database's log back, trying again",
				"in", retry, "error", errors.Join(err, keepErr))
		case failed < writeBackAttempts:
			log.WarnContext(ctx, "Could not write the database's log back, trying again", "in", retry, "error", err)
		case copied:
			resumeErr := db.keepLog(ctx, false)
			log.WarnContext(ctx, "Could not write all of the database's log back; ordinary writes do it as well now, "+
				"and may take long", "failed", failed, "again_in", retry, "error", errors.Join(err, resumeErr))
		default:
			log.ErrorContext(ctx, "None of the database's log could be written back, and it keeps growing",
				"failed", failed, "again_in", retry, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(retry):
		}
	}
}

// writeBackOnce writes the log back without holding up readers or writers, and
// has ordinary writes keep it small from then on. Then it empties the log, for
// which nobody may be reading from it. It returns how many pages of the log are
// in the database now.
func (db *DB) writeBackOnce(
	ctx context.Context, conn *sql.DB, free func(dir string) (uint64, error),
) (int, error) {
	if _, err := conn.ExecContext(ctx, waitBriefly); err != nil {
		return 0, fmt.Errorf("write the log back: %w", err)
	}
	if err := roomForLog(ctx, conn, db.path, free); err != nil {
		return 0, err
	}
	var busy, pages, written int
	if err := conn.QueryRowContext(ctx, "PRAGMA wal_checkpoint(PASSIVE)").Scan(&busy, &pages, &written); err != nil {
		return 0, fmt.Errorf("write the log back: %w", err)
	}
	if busy != 0 || written < pages {
		return written, fmt.Errorf("write the log back: %d of %d pages, the rest is in use", written, pages)
	}
	if err := db.keepLog(ctx, false); err != nil {
		return written, fmt.Errorf("keep the log small again: %w", err)
	}
	if err := conn.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &pages, new(int)); err != nil {
		return written, fmt.Errorf("empty the log: %w", err)
	}
	if busy != 0 {
		return written, errors.New("empty the log: it is being read")
	}
	return written, nil
}

// LogNeedsMB is how many MB must be freed on the database's disk before its
// write-ahead log can be written back, as the last attempt found and logged. It
// is 0 when space is not what keeps the log.
func (db *DB) LogNeedsMB() uint64 { return db.logNeedsMB.Load() }

// waitForLogWriteBack returns once the log is written back, at once if there was
// nothing to write back. Work that writes a lot waits for it, because until then
// the log keeps all of it.
func (db *DB) waitForLogWriteBack(ctx context.Context) error {
	if db.writeBack == nil {
		return nil
	}
	select {
	case <-db.writeBack.done:
		return ctx.Err()
	case <-ctx.Done():
		return ctx.Err()
	}
}

// stopWriteBack ends the work and reports whether it cut it off. SQLite stops
// copying when asked, but not while it waits for the disk, so the wait has a
// limit; work left behind ends with the process and loses nothing.
func (db *DB) stopWriteBack() bool {
	if db.writeBack == nil {
		return false
	}
	select {
	case <-db.writeBack.done:
		return false
	default:
	}
	db.writeBack.cancel()
	select {
	case <-db.writeBack.done:
	case <-time.After(writeBackStop):
	}
	return true
}
