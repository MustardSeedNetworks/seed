package database

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/pressly/goose/v3"
)

// A migration can leave a schema that earlier versions still work on, or one
// they do not. The number of the oldest schema whose Seed may open the database
// is in SQLite's user_version: a migration sets it, in its own transaction. The
// migrations before that rule leave it 0. ADR-0006 has the rule, and
// TestMigrationsSayWhichSeedMayOpenTheDatabase holds every migration to it.

// NewerSchemaError is a database that a later version of Seed changed so that
// this one cannot use it.
type NewerSchemaError struct {
	schema, known int64
}

func (e *NewerSchemaError) Error() string {
	return fmt.Sprintf("a later version of Seed changed it to schema %d, and this version can use schemas up to %d",
		e.schema, e.known)
}

// newestSchema is the schema this Seed's migrations lead to.
func newestSchema() (int64, error) {
	names, err := fs.Glob(migrationsFS, "migrations/*.sql")
	if err != nil {
		return 0, fmt.Errorf("list the migrations: %w", err)
	}
	if len(names) == 0 {
		return 0, errors.New("this Seed carries no migrations")
	}
	return goose.NumericComponent(names[len(names)-1])
}

// refuseNewer returns a [NewerSchemaError] unless this Seed may use the database.
func refuseNewer(ctx context.Context, q rowQuerier) error {
	known, err := newestSchema()
	if err != nil {
		return err
	}
	var versioned bool
	if err = q.QueryRowContext(ctx,
		`SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE name = 'goose_db_version')`).Scan(&versioned); err != nil {
		return fmt.Errorf("read the schema: %w", err)
	}
	if !versioned {
		return nil
	}
	var schema, oldest int64
	if err = q.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_id), 0), (SELECT user_version FROM pragma_user_version)
		FROM goose_db_version`).Scan(&schema, &oldest); err != nil {
		return fmt.Errorf("read the schema version: %w", err)
	}
	if schema <= known || oldest > 0 && oldest <= known {
		return nil
	}
	return &NewerSchemaError{schema: schema, known: known}
}

// errOlderSchema is a database whose migrations the service has yet to run.
var errOlderSchema = errors.New("this version of Seed has not brought it up to date yet")

// refuseOlder returns errOlderSchema if this Seed's migrations would change the
// database.
func refuseOlder(uriPath string) error {
	known, err := newestSchema()
	if err != nil {
		return err
	}
	conn, err := openFile("file:" + uriPath + "?mode=ro")
	if err != nil {
		return fmt.Errorf("check database: %w", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), dbConnTimeoutSeconds*time.Second)
	defer cancel()
	versioned, err := exists(ctx, conn, `SELECT 1 FROM sqlite_schema WHERE name = 'goose_db_version'`)
	if err != nil {
		return fmt.Errorf("read the schema: %w", err)
	}
	if !versioned {
		return errOlderSchema
	}
	var schema int64
	err = conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version`).Scan(&schema)
	if err != nil {
		return fmt.Errorf("read the schema version: %w", err)
	}
	if schema < known {
		return errOlderSchema
	}
	return nil
}

// RefuseNewer returns an [OpenError] if a later version changed the database at
// path, which no process may have open, so that this one cannot use it. One that
// cannot be read is left to whoever opens it next.
func RefuseNewer(ctx context.Context, path string) error {
	if _, err := fileSize(path); err != nil {
		return fmt.Errorf("check database: %w", err)
	}
	logged, err := fileSize(path + "-wal")
	if err != nil {
		return fmt.Errorf("check database: %w", err)
	}
	// SQLite adds an index beside the database even to read it, except to a file
	// that it is told nobody changes. That would leave out the log.
	query := "mode=ro&immutable=1"
	if logged > 0 {
		query = "mode=ro"
		if _, statErr := os.Lstat(path + "-shm"); errors.Is(statErr, fs.ErrNotExist) {
			defer func() { _ = os.Remove(path + "-shm") }()
		}
	}
	conn, err := openFile(fileDSN(path, query))
	if err != nil {
		return fmt.Errorf("check database: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if newer, ok := errors.AsType[*NewerSchemaError](refuseNewer(ctx, conn)); ok {
		return &OpenError{Path: path, err: newer}
	}
	return nil
}

// wayBack says what to do about a database that is too new for this Seed.
func (e *NewerSchemaError) wayBack(path string) string {
	const later = "Install the later version again: that keeps everything. "
	// The service's path can be relative to its own directory; the command below
	// is run from another.
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	copies, err := newUpgradeCopier(path).existing()
	if err != nil {
		copies = nil
	}
	copies = slices.DeleteFunc(copies, func(made upgradeCopy) bool { return made.from > e.known })
	if len(copies) > 0 {
		newest := slices.MaxFunc(copies, func(a, b upgradeCopy) int {
			return cmp.Or(cmp.Compare(a.from, b.from), byAge(a, b))
		})
		return later + "Or, to stay on this version, leave Seed stopped and run 'seed restore' with " + newest.name +
			". That copy is from before the update: it has no raw measurements, and nothing stored since."
	}
	return later + "Or, to stay on this version, leave Seed stopped and run 'seed restore' with a backup that " +
		"this version or an earlier one made. Nothing stored since that backup is in it."
}
