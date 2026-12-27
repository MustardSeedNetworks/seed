package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// errOrphanedWAL is a write-ahead log whose database file is missing or empty.
// SQLite would delete the log and create an empty database, discarding every
// commit in it.
var errOrphanedWAL = errors.New("the database file is missing or empty, but its write-ahead log (-wal) holds data")

// primaryCodeMask reduces an extended SQLite result code to its primary code:
// SQLITE_CORRUPT_INDEX is SQLITE_CORRUPT with detail in the high bits.
const primaryCodeMask = 0xff

// OpenError is a database that could not be opened. Its message names the
// file, the cause and what the operator should do.
type OpenError struct {
	Path string
	err  error
}

func (e *OpenError) Error() string {
	return fmt.Sprintf("cannot open the database %s: %v. Seed did not replace or delete it. %s",
		e.Path, e.err, e.nextStep())
}

func (e *OpenError) Unwrap() error { return e.err }

// Corrupt reports whether SQLite judged the file itself damaged, or its
// write-ahead log has lost its database.
func (e *OpenError) Corrupt() bool {
	return isCorrupt(e.err) || errors.Is(e.err, errOrphanedWAL)
}

// Locked reports whether another process holds the database. See IsLocked.
func (e *OpenError) Locked() bool { return IsLocked(e.err) }

// IsLocked reports whether err is SQLite refusing because another connection
// holds the database, which passes by itself: a retry is worth making.
func IsLocked(err error) bool {
	code := resultCode(err)
	return code == sqlite3.SQLITE_BUSY || code == sqlite3.SQLITE_LOCKED
}

func (e *OpenError) nextStep() string {
	if e.Corrupt() {
		return "Restore a backup with 'seed restore FILE'. If there is none, 'seed reset-database' " +
			"moves the damaged files aside, keeping them, so that Seed starts with an empty database."
	}
	if e.Locked() {
		return "Another process is using it: close that process, then start Seed again."
	}
	if noRoom, ok := errors.AsType[*copySpaceError](e.err); ok {
		if noRoom.copied != "" {
			return "Free that much space on its disk, then start Seed again to finish the update. No data is lost, and " +
				noRoom.copied + " holds the database from before it."
		}
		return "Free that much space on its disk, then start Seed again. Your data is untouched, " +
			"and the previous version still opens it."
	}
	if _, ok := errors.AsType[*undoSpaceError](e.err); ok {
		return "Your data is untouched, and the previous version goes back on. " +
			"Free that much space, then install the update again."
	}
	if errors.Is(e.err, errOlderSchema) {
		return "Start Seed, which does that, then run this command again."
	}
	if newer, ok := errors.AsType[*NewerSchemaError](e.err); ok {
		return newer.wayBack(e.Path)
	}
	if errors.Is(e.err, errStalledLog) {
		return "Check that its disk is healthy, then start Seed again. Your data is untouched. " +
			"Do not delete or move the -wal file: it holds data that is not in the database yet."
	}
	switch resultCode(e.err) {
	case sqlite3.SQLITE_FULL:
		return "Free space on its disk, then start Seed again."
	case sqlite3.SQLITE_IOERR:
		return "Check that its disk is healthy, mounted and not full, then start Seed again."
	case sqlite3.SQLITE_CANTOPEN, sqlite3.SQLITE_PERM, sqlite3.SQLITE_READONLY:
		return "Check that Seed's account can read and write the file and its directory, then start Seed again."
	default:
		failed, ok := errors.AsType[*migrationError](e.err)
		if ok && failed.unchanged {
			return "Fix the cause, then start Seed again. The database is unchanged, so you can also " +
				"install the previous version again."
		}
		if ok && failed.copied != "" {
			return "Fix the cause, then start Seed again. To go back to the previous version instead, leave Seed " +
				"stopped, run 'seed restore' with that copy, which has no raw measurements, and only then " +
				"install the previous version."
		}
		return "Fix the cause, then start Seed again. If this followed an update, " +
			"reinstall the previous version and send 'seed support-bundle' to support."
	}
}

// resultCode is the primary SQLite result code err carries, or SQLITE_OK when
// it did not come from SQLite.
func resultCode(err error) int {
	if sqliteErr, ok := errors.AsType[*sqlite.Error](err); ok {
		return sqliteErr.Code() & primaryCodeMask
	}
	return sqlite3.SQLITE_OK
}

func isCorrupt(err error) bool {
	code := resultCode(err)
	return code == sqlite3.SQLITE_CORRUPT || code == sqlite3.SQLITE_NOTADB
}

// refuseUnusable reports damage, and a schema this version cannot use, without
// writing. Opening the file for writing is not harmless when it is damaged:
// closing the last connection checkpoints the write-ahead log into it and
// deletes the log. Every other failure is left for the real open to report,
// which can also repair what a read-only connection cannot, such as a journal
// left by a crash.
func refuseUnusable(path, uriPath string) error {
	size, err := fileSize(path)
	if err != nil {
		return err
	}
	if size == 0 {
		walSize, walErr := fileSize(path + walSuffix)
		if walErr != nil {
			return walErr
		}
		if walSize > 0 {
			return errOrphanedWAL
		}
		return nil
	}

	conn, err := sql.Open("sqlite", "file:"+uriPath+"?mode=ro")
	if err != nil {
		return fmt.Errorf("check database: %w", err)
	}
	defer func() { _ = conn.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), dbConnTimeoutSeconds*time.Second)
	defer cancel()
	// goose reports an unreadable version table as one that already exists,
	// without SQLite's result code, so it is read here. Before the first
	// migration it is missing, which is not damage.
	for _, table := range []string{"sqlite_schema", "goose_db_version"} {
		var rows int
		err = conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table).Scan(&rows)
		if isCorrupt(err) {
			return fmt.Errorf("check database: %w", err)
		}
	}
	if newer, ok := errors.AsType[*NewerSchemaError](refuseNewer(ctx, conn)); ok {
		return newer
	}
	return nil
}

// fileSize is the size of the file at path, 0 when there is none. What is not a
// file is refused: SQLite would wait for a pipe.
func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%s is not a regular file", path)
	}
	return info.Size(), nil
}
