package database

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const (
	// largeLog is the size above which the write-ahead log is written back
	// beside the running service. Below it that takes a moment, and whichever
	// write comes first does it.
	largeLog = 64 * megabyte
	// readLogPerMegabyte is how long reading a log may take. A busy eight-core
	// host read one of 5.4 GB in 23 to 44 seconds.
	readLogPerMegabyte = 100 * time.Millisecond
	// writeBackRetry is the pause before a failed attempt is made again.
	writeBackRetry = time.Minute

	keepLog      = "PRAGMA wal_autocheckpoint(0)"
	writeLogBack = "PRAGMA wal_autocheckpoint(1000)" // SQLite's default
	// waitBriefly is for emptying the log, which holds up writers while it waits
	// for readers: much less than a writer waits, or that would lose its row.
	waitBriefly = "PRAGMA busy_timeout(1000)"
)

// readLargeLog has SQLite read a large write-ahead log that a crash left, which
// the first connection has to do before it can answer. The function it returns
// ends that connection: until another one is open, the next would read the log
// again. A failure is for the caller's own connection to report.
func readLargeLog(path, uriPath string) func() {
	size, err := fileSize(path + walSuffix)
	if err != nil || size < largeLog {
		return func() {}
	}
	// SQLite deletes the log of an empty database, see refuseCorrupt.
	if stored, storedErr := fileSize(path); storedErr != nil || stored == 0 {
		return func() {}
	}
	conn, err := sql.Open("sqlite", "file:"+uriPath+"?mode=ro")
	if err != nil {
		return func() {}
	}
	limit := dbConnTimeoutSeconds*time.Second + readLogPerMegabyte*time.Duration(size/megabyte)
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	logging.GetLogger().InfoContext(ctx, "Reading the database's log after an unclean stop",
		"megabytes", size/megabyte)
	var tables int
	if err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema").Scan(&tables); err != nil {
		logging.GetLogger().WarnContext(ctx, "Could not read the database's log", "error", err)
	}
	return func() { _ = conn.Close() }
}

// writeBackLog has a large write-ahead log, as a migration or a crash leaves
// it, written back into the database in the background. The write that found it
// large would otherwise do so, for minutes, and Seed may not listen yet.
func (db *DB) writeBackLog(dsn string, retry time.Duration) error {
	size, err := fileSize(db.path + walSuffix)
	if err != nil {
		return fmt.Errorf("measure the write-ahead log: %w", err)
	}
	if size < largeLog {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	if _, err = db.writeConn.ExecContext(ctx, keepLog); err != nil {
		cancel()
		return fmt.Errorf("keep the write-ahead log: %w", err)
	}
	logging.GetLogger().InfoContext(ctx, "Writing the database's log back in the background",
		"megabytes", size/megabyte)
	var running sync.WaitGroup
	db.stopWriteBack = func() {
		cancel()
		running.Wait()
	}
	running.Go(func() {
		for {
			attemptErr := db.writeBackOnce(ctx, dsn)
			if attemptErr == nil {
				logging.GetLogger().InfoContext(ctx, "The database's log is written back")
				return
			}
			if ctx.Err() != nil {
				return
			}
			logging.GetLogger().WarnContext(ctx, "Could not write the database's log back, trying again",
				"in", retry, "error", attemptErr)
			select {
			case <-ctx.Done():
				return
			case <-time.After(retry):
			}
		}
	})
	return nil
}

// writeBackOnce writes the log back without holding up readers or writers, then
// empties it, for which it waits until nobody reads from it, and has ordinary
// writes keep it small again.
func (db *DB) writeBackOnce(ctx context.Context, dsn string) error {
	conn, err := openHandle(dsn, 1, 1, 0)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	if _, err = conn.ExecContext(ctx, waitBriefly); err != nil {
		return fmt.Errorf("write the log back: %w", err)
	}
	for _, mode := range []string{"PASSIVE", "TRUNCATE"} {
		var busy, frames, written int
		if err = conn.QueryRowContext(ctx, "PRAGMA wal_checkpoint("+mode+")").
			Scan(&busy, &frames, &written); err != nil {
			return fmt.Errorf("write the log back: %w", err)
		}
		if busy != 0 {
			return fmt.Errorf("write the log back: another connection is using it (%s)", mode)
		}
	}
	if _, err = db.writeConn.ExecContext(ctx, writeLogBack); err != nil {
		return fmt.Errorf("keep the log small again: %w", err)
	}
	return nil
}
