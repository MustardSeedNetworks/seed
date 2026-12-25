package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"time"
)

// logRule decides whether the write-ahead log may be written back into the
// database. While a large log waits for writeBackLog nothing else may do it: on
// the connection that every save uses it would hold up all of them, and with too
// little free space it would fill the disk.
//
// It applies to each connection as it is opened, since database/sql replaces one
// whenever it likes: after its lifetime, and after a statement was canceled.
type logRule struct {
	keep atomic.Bool
}

// openHandle is [openHandle] for a connection that follows the rule.
func (r *logRule) openHandle(dsn string, maxOpen, maxIdle int, maxLifetime time.Duration) (*sql.DB, error) {
	plain, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	defer func() { _ = plain.Close() }() // it has not opened the file
	return sizeHandle(sql.OpenDB(&ruledConnector{rule: r, driver: plain.Driver(), dsn: dsn}),
		maxOpen, maxIdle, maxLifetime)
}

type ruledConnector struct {
	rule   *logRule
	driver driver.Driver
	dsn    string
}

func (c *ruledConnector) Connect(context.Context) (driver.Conn, error) {
	if c.rule.keep.Load() {
		return c.driver.Open(c.dsn + "&_pragma=wal_autocheckpoint(0)")
	}
	return c.driver.Open(c.dsn)
}

func (c *ruledConnector) Driver() driver.Driver { return c.driver }

// keepLog sets the rule, also for the open writer. The order matters: a writer
// opened in between follows the new rule already.
func (db *DB) keepLog(ctx context.Context, keep bool) error {
	db.rule.keep.Store(keep)
	pragma := "PRAGMA wal_autocheckpoint(1000)" // SQLite's default
	if keep {
		pragma = "PRAGMA wal_autocheckpoint(0)"
	}
	_, err := db.writeConn.ExecContext(ctx, pragma)
	return err
}

// checkpoint writes the log back on conn if it may be now, and does nothing
// otherwise: it stays in the log, which loses nothing.
func (db *DB) checkpoint(ctx context.Context, conn sqlConn, mode string) error {
	if db.rule.keep.Load() {
		return nil
	}
	if err := roomForLog(ctx, conn, db.path, freeSpace); errors.Is(err, errNoRoomToWriteBack) {
		return nil
	} else if err != nil {
		return err
	}
	_, err := conn.ExecContext(ctx, "PRAGMA wal_checkpoint("+mode+")")
	return err
}

var errNoRoomToWriteBack = errors.New("no room on the disk to write the log back")

// logSpaceError says how much room writing the log back needs.
type logSpaceError struct {
	need, free uint64
}

func (e *logSpaceError) Error() string {
	return fmt.Sprintf("%v: it needs %d MB free and %d MB is free: free at least %d MB more",
		errNoRoomToWriteBack, megabytesNeeded(e.need), e.free/megabyte, e.megabytesToFree())
}

func (e *logSpaceError) Unwrap() error { return errNoRoomToWriteBack }

func (e *logSpaceError) megabytesToFree() uint64 {
	return megabytesNeeded(e.need) - e.free/megabyte
}

// roomForLog refuses to write a large log back unless the database file has room
// to grow by what is only in the log, with largeLog to spare. SQLite would fill
// the disk before it failed, and then nothing could be saved. A small log fits
// into the space Seed leaves free, see diskReserve.
func roomForLog(ctx context.Context, conn sqlConn, path string, free func(dir string) (uint64, error)) error {
	logged, err := fileSize(path + walSuffix)
	if err != nil || logged < largeLog {
		return err
	}
	stored, err := fileSize(path)
	if err != nil {
		return err
	}
	var size int64
	if err = conn.QueryRowContext(ctx,
		"SELECT page_count * page_size FROM pragma_page_count, pragma_page_size").Scan(&size); err != nil {
		return fmt.Errorf("measure the database: %w", err)
	}
	available, err := free(filepath.Dir(path))
	if err != nil {
		return err
	}
	if need := uint64(max(size-stored, 0)) + largeLog; available < need {
		return &logSpaceError{need: need, free: available}
	}
	return nil
}
