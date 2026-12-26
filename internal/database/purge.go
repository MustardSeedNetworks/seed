package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strconv"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const (
	// purgeBatch caps one purge statement. A whole backlog in one statement
	// held the single writer for 32 s on a 2.1-million-row table (D-SEED-160),
	// stalling every collector's insert; batches let them in. Each commit also
	// lets SQLite checkpoint the WAL, so a backlog does not grow it.
	purgeBatch = 50_000

	// minPurgeBatch is where a purge on a full disk gives up: a batch this
	// small needs a few hundred kilobytes of WAL.
	minPurgeBatch = 100

	// purgeBackoff divides the batch each time it does not fit.
	purgeBackoff = 2
)

// purgeOlderThan runs stmt, a DELETE taking (cutoff, row limit), until no row
// before cutoff is left, and returns the number of rows deleted.
func (db *DB) purgeOlderThan(ctx context.Context, table, stmt string, cutoff any) (int64, error) {
	return db.purge(ctx, table, purgeBatch, func(limit int64) (sql.Result, error) {
		return db.Exec(ctx, stmt, cutoff, limit)
	})
}

// purge runs deleteBatch, a DELETE of at most limit rows, until no row is left to
// delete, and returns the number of rows deleted. It begins with batches of batch rows.
func (db *DB) purge(
	ctx context.Context, table string, batch int64, deleteBatch func(limit int64) (sql.Result, error),
) (int64, error) {
	// Until a large log is written back it holds every page that a purge
	// touches, so a purge would take space instead of making some. The next one
	// catches up.
	if db.rule.keep.Load() {
		return 0, nil
	}
	// Move what the WAL already holds into the database file while there is
	// room for it: a batch that fills the disk would otherwise pin the WAL.
	// Best effort, since the purge can still work without it.
	_ = db.checkpoint(ctx, db.writeConn, "PASSIVE")

	total, err := purgeInBatches(
		batch,
		func(limit int64) (int64, error) {
			res, err := deleteBatch(limit)
			if err != nil {
				return 0, err
			}
			return res.RowsAffected()
		},
		func() error { return db.checkpoint(ctx, db.writeConn, "RESTART") },
	)
	if err != nil {
		return total, fmt.Errorf("purge %s: %w", table, err)
	}
	return total, nil
}

// purgeInBatches deletes in batches until one comes back short. A delete
// writes its pages to the WAL first, so a full disk fails it too. Restarting
// the WAL lets the next batch reuse the space the file already has, and a
// smaller batch fits in less of it, so the purge that frees space still runs
// when there is none (#4315).
func purgeInBatches(
	limit int64, deleteBatch func(limit int64) (int64, error), restartWAL func() error,
) (int64, error) {
	var total int64
	for {
		n, err := deleteBatch(limit)
		if isDiskFull(err) && limit > minPurgeBatch {
			limit = max(limit/purgeBackoff, minPurgeBatch)
			if walErr := restartWAL(); walErr != nil && !isDiskFull(walErr) {
				return total, errors.Join(err, walErr)
			}
			continue
		}
		if err != nil {
			return total, err
		}
		total += n
		if n < limit {
			return total, nil
		}
	}
}

// isDiskFull reports a write that ran out of disk. SQLite has a second code
// for it: the WAL index (the -shm file) could not grow.
func isDiskFull(err error) bool {
	var sqliteErr *sqlite.Error
	if !errors.As(err, &sqliteErr) {
		return false
	}
	return sqliteErr.Code() == sqlite3.SQLITE_FULL || sqliteErr.Code() == sqlite3.SQLITE_IOERR_SHMSIZE
}

// diskReserve is the free space the database leaves on its disk. Growth that
// fills the disk leaves the WAL with pages the database file has no room for,
// so it can neither be checkpointed nor reused, and not even a one-row delete
// fits.
const diskReserve = 256 << 20

// measurementReserve is the part of the remaining room that only sign-in,
// settings, alerts, audit records and the like may use. Measurements stop
// first, so an operator can still sign in and fix a full disk.
const measurementReserve = 256 << 20

// errMeasurementsPaused refuses a measurement. It carries SQLite's text, which
// is what the log throttle recognizes.
var errMeasurementsPaused = errors.New("measurements are paused: database or disk is full")

// LimitGrowth caps the database file so that it stops growing diskReserve
// bytes before its disk is full, and pauses measurements measurementReserve
// bytes before that; free is the disk's free space now. Past the cap a write
// that needs a new page fails as on a full disk, while purges work and the
// pages they free are reused. The cap belongs to the writer's connection,
// which is replaced hourly, so callers repeat this; measurements resume by
// themselves once a purge or the operator has made room.
func (db *DB) LimitGrowth(ctx context.Context, free uint64) error {
	var pages, unused, pageSize uint64
	if err := db.QueryRow(ctx,
		`SELECT page_count, freelist_count, page_size
		FROM pragma_page_count, pragma_freelist_count, pragma_page_size`,
	).Scan(&pages, &unused, &pageSize); err != nil {
		return fmt.Errorf("read database size: %w", err)
	}
	room := unused * pageSize
	if free > diskReserve {
		room += free - diskReserve
		pages += (free - diskReserve) / pageSize
	}
	db.pause.Store(room < measurementReserve)
	// SQLite numbers pages in 32 bits; a pragma takes no bound parameters.
	pages = min(pages, math.MaxUint32-1)
	if _, err := db.Exec(ctx, "PRAGMA max_page_count = "+strconv.FormatUint(pages, 10)); err != nil {
		return fmt.Errorf("cap database size: %w", err)
	}
	return nil
}

// execMeasurement is Exec for a measurement, refused while they are paused.
func (db *DB) execMeasurement(ctx context.Context, query string, args ...any) (sql.Result, error) {
	if db.pause.Load() {
		return nil, errMeasurementsPaused
	}
	return db.Exec(ctx, query, args...)
}

// withMeasurementTx is WithTx for measurements, refused while they are paused.
func (db *DB) withMeasurementTx(ctx context.Context, fn func(*sql.Tx) error) error {
	if db.pause.Load() {
		return errMeasurementsPaused
	}
	return db.WithTx(ctx, fn)
}

// UnusedBytes is the space inside the database file that holds nothing.
func (db *DB) UnusedBytes(ctx context.Context) (int64, error) {
	var unused int64
	if err := db.QueryRow(ctx, `SELECT freelist_count * page_size FROM pragma_freelist_count, pragma_page_size`).
		Scan(&unused); err != nil {
		return 0, fmt.Errorf("read the unused space in the database: %w", err)
	}
	return unused, nil
}

// SpaceNeeded is the free space a database with size bytes in use wants on its disk:
// both reserves, and a second copy of itself for a schema migration that
// rebuilds its largest table.
func SpaceNeeded(size int64) uint64 {
	return uint64(max(size, 0)) + diskReserve + measurementReserve
}
