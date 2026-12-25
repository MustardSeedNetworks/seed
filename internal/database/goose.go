package database

// goose.go is the migration engine (ADR-0006, Phase 5b). It replaces the
// homegrown index+1 runner with goose over a single embedded baseline
// (migrations/0001_init.sql). The connection setup in database.go is unchanged;
// only how the schema is created/tracked moved. The baseline's faithfulness to
// the legacy schema is locked by TestGooseBaselineReproducesSchema +
// TestSchemaSnapshot.

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

//go:embed migrations/*.sql
var migrationsFS embed.FS

// gooseProvider builds a goose provider over the embedded migrations for conn.
func gooseProvider(conn *sql.DB) (*goose.Provider, error) {
	sub, err := fs.Sub(migrationsFS, "migrations")
	if err != nil {
		return nil, fmt.Errorf("migrations fs: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectSQLite3, conn, sub)
	if err != nil {
		return nil, fmt.Errorf("goose provider: %w", err)
	}
	return provider, nil
}

// migrateDSN opens the connection migrations run on.
//
// secure_delete: a value a migration removes must not survive in the file's
// freed space. wal_autocheckpoint: writing a large log back takes minutes
// without a sign of life, so that is left to writeBackLog.
func migrateDSN(base string) string {
	return base + "&_pragma=foreign_keys(0)&_pragma=secure_delete(1)&_pragma=wal_autocheckpoint(0)"
}

// migrate brings the schema up to date by applying all embedded migrations over
// a handle of its own. dsn must turn foreign_keys off: SQLite alters a
// constraint by rebuilding the table, and dropping the old one with enforcement
// on fires ON DELETE rules on every table that references it. The pragma does
// nothing inside a transaction, so a migration cannot turn it off itself and
// still commit together with its version, and one that commits first is run
// again if the process dies in between (seed#4385). It follows that no ON
// DELETE rule fires in a migration: delete dependent rows by name.
//
// An existing database is copied before the first pending migration.
func migrate(dsn string, copier upgradeCopier, progress Progress) error {
	conn, err := openHandle(dsn)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	ctx := context.Background()
	if err = refuseNewer(ctx, conn); err != nil {
		return err
	}
	provider, err := gooseProvider(conn)
	if err != nil {
		return err
	}
	copier.progress = progress
	archive, err := copyExisting(ctx, conn, provider, &copier)
	if err != nil {
		return err
	}
	if archive == "" {
		progress = nil // a new database is made at once
	}
	created, upErr := applyPending(ctx, conn, provider, progress)
	if upErr != nil {
		made, known := copier.parse(archive)
		version, versionErr := provider.GetDBVersion(ctx)
		failed := &migrationError{
			copied: archive, unchanged: known && versionErr == nil && version == made.from, err: upErr,
		}
		if known {
			failed.holds = copier.describe(ctx, archive)
		}
		return failed
	}
	if archive != "" {
		copier.keepOnly(ctx, archive)
	}
	if created {
		if err = markNew(ctx, conn); err != nil {
			return err
		}
	}
	return dropOldMetricsIfEmpty(ctx, conn)
}

// migrationError is a migration that failed. copied is the copy from before the
// first one, or "" for a new database.
type migrationError struct {
	copied string
	// holds says what is in that copy, and in an earlier one that is kept too.
	holds string
	// unchanged: none was applied since that copy, and the one that failed was
	// rolled back.
	unchanged bool
	err       error
}

func (e *migrationError) Error() string {
	said := "failed to apply migrations: " + e.err.Error()
	if e.holds != "" {
		said += " (" + e.holds + ")"
	}
	return said
}

func (e *migrationError) Unwrap() error { return e.err }

// applyPending applies the pending migrations one by one, so that progress hears
// of each, and reports whether the first of them created the schema.
func applyPending(
	ctx context.Context, conn *sql.DB, provider *goose.Provider, progress Progress,
) (bool, error) {
	status, err := provider.Status(ctx)
	if err != nil {
		return false, err
	}
	status = slices.DeleteFunc(status, func(m *goose.MigrationStatus) bool { return m.State != goose.StatePending })
	created := false
	for i, m := range status {
		text, readErr := migrationText(m.Source)
		if readErr != nil {
			return created, readErr
		}
		number := fmt.Sprintf("step %d of %d", i+1, len(status))
		beginStep(ctx, progress, "updating the database, "+number)
		stop := func() {}
		if !unreported.MatchString(upHalf(text)) {
			if stop, err = reportRows(ctx, conn, progress, func() {
				beginStep(ctx, progress, "saving the database, "+number)
			}); err != nil {
				return created, err
			}
		}
		_, upErr := provider.UpByOne(ctx)
		stop()
		if upErr != nil {
			return created, upErr
		}
		created = created || m.Source.Version == 1
	}
	return created, nil
}

// SettingKeyNewDatabase is set when a database's schema is created, and removed
// at the first license check: until then it holds no history of any edition. A
// database without it may, and one whose creation was cut short goes without.
const SettingKeyNewDatabase = "database.new"

func markNew(ctx context.Context, conn *sql.DB) error {
	if _, err := conn.ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES (?, 'true', ?)`,
		SettingKeyNewDatabase, time.Now().UTC().Format(time.RFC3339)); err != nil {
		return fmt.Errorf("mark the database as new: %w", err)
	}
	return nil
}

// copyExisting returns the copy made, or "" for a new database or one with
// nothing pending.
func copyExisting(
	ctx context.Context, conn *sql.DB, provider *goose.Provider, copier *upgradeCopier,
) (string, error) {
	var tables int
	if err := conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_schema
		WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' AND name <> 'goose_db_version'`,
	).Scan(&tables); err != nil {
		return "", fmt.Errorf("read the schema: %w", err)
	}
	if tables == 0 {
		return "", nil
	}
	pending, err := provider.HasPending(ctx)
	if err != nil {
		return "", fmt.Errorf("look for pending migrations: %w", err)
	}
	if !pending {
		return "", nil
	}
	from, to, err := provider.GetVersions(ctx)
	if err != nil {
		return "", fmt.Errorf("read the schema version: %w", err)
	}
	if copier.reached, err = lastMigration(ctx, conn); err != nil {
		return "", err
	}
	if copier.ran, err = ranSinceMigration(ctx, conn, copier.now); err != nil {
		return "", err
	}
	if *copier, err = copier.withRoom(ctx, conn, provider, from); err != nil {
		return "", err
	}
	return copier.copyBefore(ctx, from, to)
}

// lastMigration is when the database got to its schema, or zero if that cannot be
// read: no copy then counts as one from before it.
func lastMigration(ctx context.Context, conn *sql.DB) (time.Time, error) {
	var applied string
	if err := conn.QueryRowContext(ctx,
		"SELECT COALESCE(strftime('%Y-%m-%d %H:%M:%S', MAX(tstamp)), '') FROM goose_db_version",
	).Scan(&applied); err != nil {
		return time.Time{}, fmt.Errorf("read when the database was last changed: %w", err)
	}
	at, err := time.Parse(time.DateTime, applied)
	if err != nil {
		logging.GetLogger().
			WarnContext(ctx, "The time of the last migration cannot be read, so the database is copied again",
				"time", applied, "error", err)
		return time.Time{}, nil
	}
	return at, nil
}

// ranSinceMigration is when a Seed last started on the database, or zero if
// that was before its last migration. Every start writes the built-in MIB names
// again, so their time is the time of the last start. A time that cannot be read
// counts as now: a copy too many is better than one too few.
func ranSinceMigration(ctx context.Context, conn *sql.DB, now time.Time) (time.Time, error) {
	var started string
	if err := conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(created_at), '') FROM mib_oid_names
		WHERE created_at > (SELECT MAX(tstamp) FROM goose_db_version)`).Scan(&started); err != nil {
		return time.Time{}, fmt.Errorf("read when Seed last ran: %w", err)
	}
	if started == "" {
		return time.Time{}, nil
	}
	at, err := time.Parse(time.DateTime, started)
	if err != nil {
		logging.GetLogger().WarnContext(ctx, "The time Seed last ran cannot be read, so the database is copied again",
			"time", started, "error", err)
		return now, nil
	}
	return at, nil
}

// MigrationInfo represents the status of a migration.
type MigrationInfo struct {
	Version     int
	Description string
	Applied     bool
	AppliedAt   time.Time
}

// MigrationStatus returns the status of every known migration.
func (db *DB) MigrationStatus(ctx context.Context) ([]MigrationInfo, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.closed {
		return nil, errors.New("database is closed")
	}

	provider, err := gooseProvider(db.writeConn)
	if err != nil {
		return nil, err
	}
	status, err := provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get migration status: %w", err)
	}

	result := make([]MigrationInfo, 0, len(status))
	for _, s := range status {
		result = append(result, MigrationInfo{
			Version:     int(s.Source.Version),
			Description: s.Source.Path,
			Applied:     s.State == goose.StateApplied,
			AppliedAt:   s.AppliedAt,
		})
	}
	return result, nil
}

// SchemaVersion returns the current applied schema version.
func (db *DB) SchemaVersion(ctx context.Context) (int, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if db.closed {
		return 0, errors.New("database is closed")
	}

	provider, err := gooseProvider(db.writeConn)
	if err != nil {
		return 0, err
	}
	version, err := provider.GetDBVersion(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get schema version: %w", err)
	}
	return int(version), nil
}
