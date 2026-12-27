package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/fsutil"
)

// compactMark names the unfinished copy Compact writes beside the database.
const compactMark = ".compact.part"

// CompactSpaceError is a disk with no room for the smaller copy Compact makes.
type CompactSpaceError struct {
	Need, Free uint64
}

func (e *CompactSpaceError) Error() string {
	return fmt.Sprintf("compacting writes a smaller copy of the database first, which needs %d MB free; %d MB is free",
		megabytesNeeded(e.Need), e.Free/megabyte)
}

// Compacted is a database's size before and after Compact, in bytes.
type Compacted struct {
	Before, After int64
}

// Compact gives the space Seed no longer uses inside the database at path back
// to the disk: free pages, and the metrics table that schema 53 replaced. It
// writes a copy without them beside the database and swaps it in once it
// is complete and on disk, so nothing Seed reads is lost if anything fails.
//
// Nothing may have the database open.
func Compact(ctx context.Context, path string) (Compacted, error) {
	return compactWith(ctx, path, freeSpace)
}

func compactWith(ctx context.Context, path string, free func(dir string) (uint64, error)) (Compacted, error) {
	before, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Compacted{}, fmt.Errorf("%w at %s", ErrNoDatabase, path)
	}
	if err != nil {
		return Compacted{}, err
	}
	part := path + compactMark
	if err = os.Remove(part); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Compacted{}, fmt.Errorf("remove an unfinished copy: %w", err)
	}
	defer func() { _ = os.Remove(part) }()

	if err = writeCompacted(ctx, path, part, before, free); err != nil {
		return Compacted{}, err
	}
	after, err := os.Stat(part)
	if err != nil {
		return Compacted{}, err
	}
	if err = os.Rename(part, path); err != nil {
		return Compacted{}, fmt.Errorf("swap in the compacted database: %w", err)
	}
	return Compacted{Before: before.Size(), After: after.Size()}, SyncDir(filepath.Dir(path))
}

// writeCompacted leaves the finished copy at part, and the database with no
// write-ahead log: a log left beside the swapped-in copy would be replayed
// over it.
func writeCompacted(
	ctx context.Context, path, part string, original os.FileInfo, free func(dir string) (uint64, error),
) error {
	conn, err := openHandle("file:" + sqliteURIPath(path) + "?mode=rw")
	if err != nil {
		return err
	}
	if err = roomForLog(ctx, conn, path, free); err != nil {
		// Closing it would write the log back, so it is left to the end of the
		// process.
		return err
	}
	defer func() { _ = conn.Close() }()

	if err = dropReplacedMetrics(ctx, conn); err != nil {
		return err
	}
	var busy, logged, moved int
	if err = conn.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &logged, &moved); err != nil {
		return fmt.Errorf("finish the write-ahead log: %w", err)
	}
	if busy != 0 {
		return errors.New("another program has the database open")
	}
	var size int64
	if err = conn.QueryRowContext(ctx, `SELECT (page_count - freelist_count) * page_size
		FROM pragma_page_count, pragma_freelist_count, pragma_page_size`).Scan(&size); err != nil {
		return fmt.Errorf("measure the database: %w", err)
	}
	available, err := free(filepath.Dir(path))
	if err != nil {
		return err
	}
	if need := uint64(max(size, 0)) + diskReserve; available < need {
		return &CompactSpaceError{Need: need, Free: available}
	}

	// SQLite would create the file with the umask's mode.
	file, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, dbFileMode)
	if err != nil {
		return fmt.Errorf("create the compacted database: %w", err)
	}
	defer func() { _ = file.Close() }()
	if err = fsutil.GiveToOwnerOf(file, original); err != nil {
		return fmt.Errorf("create the compacted database: %w", err)
	}
	if _, err = conn.ExecContext(ctx, "VACUUM INTO ?", part); err != nil {
		return fmt.Errorf("write the compacted database: %w", err)
	}
	if err = errors.Join(file.Sync(), file.Close(), conn.Close()); err != nil {
		return fmt.Errorf("write the compacted database: %w", err)
	}
	return noLogLeft(path)
}

// dropReplacedMetrics drops the old metrics table with whatever it still
// holds, in a database that has moved on from it.
func dropReplacedMetrics(ctx context.Context, conn *sql.DB) error {
	var replaced bool
	if err := conn.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name = 'metric_samples')`).Scan(&replaced); err != nil {
		return fmt.Errorf("read the schema: %w", err)
	}
	if !replaced {
		return nil
	}
	if _, err := conn.ExecContext(ctx, `DROP TABLE IF EXISTS metrics`); err != nil {
		return fmt.Errorf("drop the old metrics table: %w", err)
	}
	return nil
}

// noLogLeft refuses a write-ahead log with content: something wrote to the
// database while it was being copied.
func noLogLeft(path string) error {
	info, err := os.Stat(path + walSuffix)
	if errors.Is(err, os.ErrNotExist) || (err == nil && info.Size() == 0) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("the database changed while it was being compacted, last at %s",
		info.ModTime().Format(time.RFC3339))
}
