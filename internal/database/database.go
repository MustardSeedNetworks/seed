// Package database is seed's persistence layer.
//
// It handles connection pooling, schema migrations, and provides a clean
// interface for data persistence operations. Uses modernc.org/sqlite for
// pure Go SQLite implementation (no CGO required).
//
// Features:
// - Automatic schema migrations with versioning
// - Connection pooling and health checks
// - Support for profiles, metrics, devices, and alerts storage
// - Data retention policies with automatic cleanup
//
// Usage:
//
//	db, err := database.Open("/path/to/seed.db")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer db.Close()
//
//	// Use repositories for data access
//	profiles := db.Profiles()
//	metrics := db.Metrics()
package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // SQLite driver
)

// Connection pool configuration defaults.
const (
	// defaultMaxOpenConns is the maximum number of open database connections.
	defaultMaxOpenConns = 10

	// defaultMaxIdleConns is the maximum number of idle connections in the pool.
	defaultMaxIdleConns = 5

	// defaultRetentionDays is the default number of days to retain data.
	defaultRetentionDays = 90

	// defaultBusyTimeoutMs is the SQLite busy timeout in milliseconds.
	defaultBusyTimeoutMs = 5000

	// dbConnTimeoutSeconds is the timeout for database connection operations.
	dbConnTimeoutSeconds = 30

	// dbPingTimeoutSeconds is the timeout for database ping/checkpoint operations.
	dbPingTimeoutSeconds = 5
)

// DB represents the database connection and provides access to repositories.
type DB struct {
	// readConn is the pooled read handle; writeConn serialises every write on a
	// single connection (see OpenWithConfig for why). Never write through
	// readConn — scripts/check-single-writer.sh rejects it.
	readConn  *sql.DB
	writeConn *sql.DB
	path      string
	mu        sync.RWMutex
	pause     atomic.Bool // measurements are not stored; see LimitGrowth
	closed    bool

	// sessionsEnded is told every account whose token version a write moved
	// or that a write removed; see OnSessionsEnded.
	sessionsEnded func(username string)

	// Repositories - lazily initialized
	profiles          *ProfileRepository
	metrics           *MetricsRepository
	devices           *DeviceRepository
	vulnerabilities   *VulnerabilityRepository
	alerts            *AlertRepository
	settings          *SettingsRepository
	logs              *LogRepository
	clients           *ClientRepository
	probes            *ProbeRepository
	pollingTargets    *PollingTargetRepository
	deviceCredentials *DeviceCredentialRepository
	deviceConfigs     *DeviceConfigRepository
	wmi               *WMIRepository
	deviceGroups      *DeviceGroupRepository
	jobs              *JobRepository
	outbox            *OutboxRepository
	snmpObservations  *SNMPObservationsRepository
	listenerEvents    *ListenerEventsRepository
	flowRecords       *FlowRecordsRepository
	microbursts       *MicroburstsRepository
	bluetoothDevices  *BluetoothDevicesRepository
	autotestResults   *AutotestResultsRepository
	snmpEngine        *SNMPEngineRepository
	voipStreams       *VoIPStreamsRepository
	topology          *TopologyRepository
	alertRules        *AlertRulesRepository
	alertSuppressions *AlertSuppressionsRepository
	history           *HistoryRepository
	anomalies         *AnomalyRepository
}

// Config holds database configuration options.
type Config struct {
	// Path to the SQLite database file
	Path string

	// MaxOpenConns sets the maximum number of open connections
	MaxOpenConns int

	// MaxIdleConns sets the maximum number of idle connections
	MaxIdleConns int

	// ConnMaxLifetime sets the maximum lifetime of a connection
	ConnMaxLifetime time.Duration

	// RetentionDays sets how many days of data to retain (0 = forever)
	RetentionDays int

	// BusyTimeout sets the timeout for waiting on locked database (ms)
	BusyTimeout int
}

// DefaultConfig returns sensible defaults for database configuration.
func DefaultConfig(path string) Config {
	return Config{
		Path:            path,
		MaxOpenConns:    defaultMaxOpenConns,
		MaxIdleConns:    defaultMaxIdleConns,
		ConnMaxLifetime: time.Hour,
		RetentionDays:   defaultRetentionDays,
		BusyTimeout:     defaultBusyTimeoutMs,
	}
}

// Open creates a new database connection with default configuration.
func Open(path string) (*DB, error) {
	return OpenWithConfig(DefaultConfig(path))
}

// OpenWithAutoRebuild opens the database, automatically recreating it if corrupted or missing.
// If the database cannot be opened due to corruption, it backs up the corrupted file
// and creates a fresh database. This provides resilience against accidental deletion
// or database corruption.
func OpenWithAutoRebuild(path string) (*DB, error) {
	return OpenWithConfigAndAutoRebuild(DefaultConfig(path))
}

// OpenWithConfigAndAutoRebuild opens the database with auto-rebuild on corruption.
// If opening fails, it attempts to:
// 1. Back up the corrupted database file (if it exists)
// 2. Remove the corrupted file and any WAL/SHM files
// 3. Create a fresh database.
func OpenWithConfigAndAutoRebuild(cfg Config) (*DB, error) {
	// First attempt: try to open normally
	db, err := OpenWithConfig(cfg)
	if err == nil {
		return db, nil
	}

	// Check if this is a recoverable error (corruption, malformed, etc.)
	if !isDatabaseCorrupted(err) {
		return nil, err
	}

	// Log the corruption and attempt recovery
	fmt.Fprintf(os.Stderr, "Database corruption detected: %v\nAttempting auto-rebuild...\n", err)

	// Back up corrupted file if it exists
	if _, statErr := os.Stat(cfg.Path); statErr == nil {
		backupPath := cfg.Path + ".corrupted." + time.Now().Format("20060102-150405")
		if renameErr := os.Rename(cfg.Path, backupPath); renameErr != nil {
			fmt.Fprintf(os.Stderr, "Warning: could not backup corrupted database: %v\n", renameErr)
			// Try to remove instead
			if removeErr := os.Remove(cfg.Path); removeErr != nil {
				return nil, fmt.Errorf("failed to remove corrupted database: %w", removeErr)
			}
		} else {
			fmt.Fprintf(os.Stderr, "Corrupted database backed up to: %s\n", backupPath)
		}
	}

	// Remove WAL and SHM files if they exist
	_ = os.Remove(cfg.Path + "-wal")
	_ = os.Remove(cfg.Path + "-shm")

	// Second attempt: create fresh database
	db, err = OpenWithConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to create fresh database after corruption: %w", err)
	}

	fmt.Fprintf(os.Stderr, "Database successfully rebuilt at: %s\n", cfg.Path)
	return db, nil
}

// isDatabaseCorrupted checks if an error indicates database corruption.
func isDatabaseCorrupted(err error) bool {
	if err == nil {
		return false
	}

	errStr := err.Error()
	corruptionIndicators := []string{
		"database disk image is malformed",
		"file is not a database",
		"file is encrypted or is not a database",
		"database or disk is full",
		"disk I/O error",
		"corrupt",
		"malformed",
		"no such table",
		"failed to run migrations",
	}

	for _, indicator := range corruptionIndicators {
		if errContainsIgnoreCase(errStr, indicator) {
			return true
		}
	}
	return false
}

// errContainsIgnoreCase checks if s contains substr (case-insensitive).
func errContainsIgnoreCase(s, substr string) bool {
	if len(substr) == 0 {
		return true
	}
	if len(s) < len(substr) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if matchIgnoreCase(s[i:i+len(substr)], substr) {
			return true
		}
	}
	return false
}

func matchIgnoreCase(a, b string) bool {
	for i := range len(a) {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 32
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 32
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// dbFileMode is the owner-only permission enforced on the database file and its
// WAL/SHM sidecars (they hold tokens, credentials, and audit data).
const dbFileMode = 0o600

// restrictDBFileMode sets owner-only permissions on the database file and, when
// present, its WAL/SHM sidecars. In-memory databases have no backing file and
// are skipped. A missing sidecar is not an error (WAL/SHM are created lazily on
// first write); only the main file is required to exist by call time.
func restrictDBFileMode(path string) error {
	if path == "" || path == ":memory:" || strings.Contains(path, ":memory:") {
		return nil
	}
	if err := os.Chmod(path, dbFileMode); err != nil {
		return err
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.Chmod(path+suffix, dbFileMode); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// openHandle opens one *[sql.DB] over dsn and sizes its pool. The pragmas are
// in the DSN, so the driver applies them to every connection it opens.
func openHandle(
	dsn string,
	maxOpen, maxIdle int,
	maxLifetime time.Duration,
) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	conn.SetMaxOpenConns(maxOpen)
	conn.SetMaxIdleConns(maxIdle)
	conn.SetConnMaxLifetime(maxLifetime)

	ctx, cancel := context.WithTimeout(context.Background(), dbConnTimeoutSeconds*time.Second)
	defer cancel()

	if pingErr := conn.PingContext(ctx); pingErr != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("failed to ping database: %w", pingErr)
	}
	return conn, nil
}

// closeHandles closes both handles, returning the first error.
func (db *DB) closeHandles() error {
	writeErr := db.writeConn.Close()
	readErr := db.readConn.Close()
	if writeErr != nil {
		return writeErr
	}
	return readErr
}

// OpenWithConfig creates a new database connection with custom configuration.
func OpenWithConfig(cfg Config) (*DB, error) {
	if cfg.Path == "" {
		return nil, errors.New("database path is required")
	}

	// The default path is data/seed.db, relative to the working directory, and
	// nothing else creates data/. SQLite will not create a missing parent, and
	// the failure surfaces as an opaque "unable to open database file (14)" from
	// the first pragma, so a first run on a clean machine looks like corruption
	// (#2380). Owner-only: this file holds credentials and history.
	if dir := filepath.Dir(cfg.Path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("create database directory %q: %w", dir, err)
		}
	}

	// The path is percent-encoded into the URI: raw, a '#' starts a fragment and
	// a '?' the query, so distinct paths opened one file (#2906). Clean folds a
	// leading "//", which would otherwise parse as a URI authority.
	uriPath := (&url.URL{Path: filepath.ToSlash(filepath.Clean(cfg.Path))}).EscapedPath()

	// Every pragma rides the DSN, not an ExecContext after Open. Pragmas are
	// connection-scoped, so a pragma executed once lands on whichever connection
	// the pool happened to hand out and every later connection — including the
	// replacement for one recycled at ConnMaxLifetime — silently reverts to the
	// SQLite default. On the write handle that matters most: it is one
	// connection, and losing synchronous=NORMAL there means an fsync per commit.
	dsn := fmt.Sprintf(
		"file:%s?_txlock=immediate"+
			"&_pragma=foreign_keys(1)"+
			"&_pragma=journal_mode(WAL)"+
			"&_pragma=synchronous(NORMAL)"+
			"&_pragma=cache_size(-64000)"+ // 64MB cache
			"&_pragma=temp_store(MEMORY)",
		uriPath,
	)
	if cfg.BusyTimeout > 0 {
		dsn += fmt.Sprintf("&_busy_timeout=%d", cfg.BusyTimeout)
	}

	// SQLite allows exactly one writer at a time. When several pooled
	// connections write concurrently the loser is rejected with SQLITE_BUSY once
	// the busy timeout is spent, and the caller loses the row — ten of 74 SNMP
	// polling targets lost observations that way on CT313 (#2453). Writes
	// therefore go through their own single-connection handle, so a competing
	// writer waits in Go's connection queue (bounded by its own context) instead
	// of racing at the SQLite level. Reads keep the multi-connection pool: WAL
	// readers never block the writer.
	readConn, err := openHandle(dsn, cfg.MaxOpenConns, cfg.MaxIdleConns, cfg.ConnMaxLifetime)
	if err != nil {
		return nil, err
	}
	writeConn, err := openHandle(dsn, 1, 1, cfg.ConnMaxLifetime)
	if err != nil {
		_ = readConn.Close()
		return nil, err
	}

	// Restrict the database file (and its WAL/SHM sidecars) to owner-only. The
	// SQLite driver creates them honouring umask, which on most systems leaves
	// them group/world-readable; the DB holds tokens, credentials, and audit
	// data, so the mode is made explicit rather than left to the environment.
	if chmodErr := restrictDBFileMode(cfg.Path); chmodErr != nil {
		_ = writeConn.Close()
		_ = readConn.Close()
		return nil, fmt.Errorf("failed to secure database file: %w", chmodErr)
	}

	db := &DB{
		readConn:  readConn,
		writeConn: writeConn,
		path:      cfg.Path,
	}

	// Run migrations
	if migrateErr := db.migrate(); migrateErr != nil {
		_ = db.closeHandles()
		return nil, fmt.Errorf("failed to run migrations: %w", migrateErr)
	}

	// Seed default profile if database is empty
	if seedErr := db.seedDefaultProfile(); seedErr != nil {
		_ = db.closeHandles()
		return nil, fmt.Errorf("failed to seed default profile: %w", seedErr)
	}

	return db, nil
}

// Close closes the database connection.
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return nil
	}

	db.closed = true

	// Checkpoint WAL before closing for clean shutdown
	ctx, cancel := context.WithTimeout(context.Background(), dbPingTimeoutSeconds*time.Second)
	defer cancel()
	if _, err := db.writeConn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		// Log but don't fail - this is a cleanup operation
		fmt.Fprintf(os.Stderr, "warning: failed to checkpoint WAL: %v\n", err)
	}

	if err := db.closeHandles(); err != nil {
		return fmt.Errorf("closing database connection: %w", err)
	}
	return nil
}

// Ping checks database connectivity.
func (db *DB) Ping(ctx context.Context) error {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return errors.New("database is closed")
	}

	if err := db.readConn.PingContext(ctx); err != nil {
		return fmt.Errorf("pinging database: %w", err)
	}
	if err := db.writeConn.PingContext(ctx); err != nil {
		return fmt.Errorf("pinging database writer: %w", err)
	}
	return nil
}

// Path returns the database file path.
func (db *DB) Path() string {
	return db.path
}

// Stats returns read-pool connection statistics. The write handle is a single
// connection by construction, so its pool has nothing to report.
func (db *DB) Stats() sql.DBStats {
	return db.readConn.Stats()
}

// WriteConn returns the serialised write handle. Its only consumer is mibdb,
// which fills its OID table at startup and reads it back on the same handle;
// anything on a hot read path must use the repositories instead.
func (db *DB) WriteConn() *sql.DB {
	return db.writeConn
}

// Exec executes a query without returning any rows.
func (db *DB) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, errors.New("database is closed")
	}

	result, err := db.writeConn.ExecContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("executing query: %w", err)
	}
	return result, nil
}

// Query executes a query that returns rows.
// Caller is responsible for closing the returned rows.
func (db *DB) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, errors.New("database is closed")
	}

	//nolint:sqlclosecheck // Caller is responsible for closing rows
	rows, err := db.readConn.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying database: %w", err)
	}
	return rows, nil
}

// QueryRow executes a query that returns at most one row.
func (db *DB) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	db.mu.RLock()
	defer db.mu.RUnlock()

	return db.readConn.QueryRowContext(ctx, query, args...)
}

// QueryRowWrite runs a write statement that returns a row (UPDATE ... RETURNING)
// on the write connection. [DB.QueryRow] must not be used for that: it would put
// the write on the read pool and reintroduce the lock contention writeConn
// exists to remove (#2453).
func (db *DB) QueryRowWrite(ctx context.Context, query string, args ...any) *sql.Row {
	db.mu.RLock()
	defer db.mu.RUnlock()

	return db.writeConn.QueryRowContext(ctx, query, args...)
}

// BeginTx starts a new transaction.
func (db *DB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, errors.New("database is closed")
	}

	tx, err := db.writeConn.BeginTx(ctx, opts)
	if err != nil {
		return nil, fmt.Errorf("beginning transaction: %w", err)
	}
	return tx, nil
}

// WithTx executes a function within a transaction.
// If the function returns an error, the transaction is rolled back.
// Otherwise, the transaction is committed.
func (db *DB) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	if fnErr := fn(tx); fnErr != nil {
		if rbErr := tx.Rollback(); rbErr != nil {
			return fmt.Errorf(
				"failed to rollback transaction: %w (original error: %w)",
				rbErr,
				fnErr,
			)
		}
		return fnErr
	}

	if commitErr := tx.Commit(); commitErr != nil {
		return fmt.Errorf("failed to commit transaction: %w", commitErr)
	}

	return nil
}
