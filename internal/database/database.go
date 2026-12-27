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
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "modernc.org/sqlite" // SQLite driver

	"github.com/MustardSeedNetworks/seed/internal/logging"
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
	// reportConn is the one connection reports read on, so a report that takes
	// minutes leaves the read pool to everything else.
	reportConn *sql.DB
	path       string
	mu         sync.RWMutex
	pause      atomic.Bool // measurements are not stored; see LimitGrowth
	rule       *logRule
	writeBack  *logWriteBack // nil when the log was small
	logNeedsMB atomic.Uint64 // see LogNeedsMB
	closed     bool

	// sessionsEnded is told every account whose token version a write moved
	// or that a write removed; see OnSessionsEnded.
	sessionsEnded func(username string)

	// unsaved holds the failed sign-ins whose write failed, by username, so
	// that the lock still takes effect while the database cannot be written.
	unsaved map[string]unsavedFailures

	// Repositories - lazily initialized
	profiles             *ProfileRepository
	metrics              *MetricsRepository
	devices              *DeviceRepository
	vulnerabilities      *VulnerabilityRepository
	alerts               *AlertRepository
	settings             *SettingsRepository
	logs                 *LogRepository
	clients              *ClientRepository
	probes               *ProbeRepository
	pollingTargets       *PollingTargetRepository
	deviceCredentials    *DeviceCredentialRepository
	deviceConfigs        *DeviceConfigRepository
	wmi                  *WMIRepository
	deviceGroups         *DeviceGroupRepository
	jobs                 *JobRepository
	outbox               *OutboxRepository
	snmpObservations     *SNMPObservationsRepository
	listenerEvents       *ListenerEventsRepository
	flowRecords          *FlowRecordsRepository
	microbursts          *MicroburstsRepository
	deviceAuthorizations *DeviceAuthorizationsRepository
	bluetoothDevices     *BluetoothDevicesRepository
	autotestResults      *AutotestResultsRepository
	snmpEngine           *SNMPEngineRepository
	voipStreams          *VoIPStreamsRepository
	topology             *TopologyRepository
	alertRules           *AlertRulesRepository
	alertSuppressions    *AlertSuppressionsRepository
	history              *HistoryRepository
	anomalies            *AnomalyRepository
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

	// Progress is told how a migration gets on. It may be nil.
	Progress Progress
	// UndoRoom refuses, with an [update.NoRoomError], a migration that lets the
	// data grow by that many bytes when the update could not be undone after it. It
	// is asked more than once, with a better figure each time. It may be nil.
	UndoRoom func(grows uint64) error

	// KeepSchema refuses a database that this Seed's migrations would change,
	// instead of changing it.
	KeepSchema bool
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

// Open creates a new database connection with default configuration. Every
// failure to open an existing database is an [OpenError].
func Open(path string) (*DB, error) {
	return OpenWithConfig(DefaultConfig(path))
}

// OpenAsIs is [Open] for a command that works beside the service: only the service
// changes the schema. A database from an earlier Seed is refused.
func OpenAsIs(path string) (*DB, error) {
	cfg := DefaultConfig(path)
	cfg.KeepSchema = true
	return OpenWithConfig(cfg)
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
	for _, suffix := range []string{walSuffix, shmSuffix} {
		if err := os.Chmod(path+suffix, dbFileMode); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// openHandle opens one *[sql.DB] of one connection over dsn. The pragmas are
// in the DSN, so the driver applies them to every connection it opens.
func openHandle(dsn string) (*sql.DB, error) {
	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}
	return sizeHandle(conn, 1, 1, 0)
}

func sizeHandle(conn *sql.DB, maxOpen, maxIdle int, maxLifetime time.Duration) (*sql.DB, error) {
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

// closeHandles closes the handles, returning the first error. With a large log
// it leaves them to the end of the process: the last connection to close writes
// the whole log back, which can take longer than a stop may. Nothing committed is
// lost, but the next start has to read the whole log. So whoever replaces the
// database file does that in a process that never opened it with [Open].
func (db *DB) closeHandles() error {
	if size, err := fileSize(db.path + walSuffix); err == nil && size >= largeLog {
		logging.GetLogger().Info("The next start writes the database's log back", "megabytes", size/megabyte)
		return nil
	}
	writeErr := db.writeConn.Close()
	return cmp.Or(writeErr, db.readConn.Close(), db.reportConn.Close())
}

// OpenWithConfig creates a new database connection with custom configuration.
// It never replaces, renames or deletes a database it cannot open: whether to
// start over is the operator's decision, made with [SetAside].
func OpenWithConfig(cfg Config) (*DB, error) {
	if cfg.Path == "" {
		return nil, errors.New("database path is required")
	}
	leaveAsFound := besideDatabase(cfg.Path)
	db, err := open(cfg)
	if err != nil {
		if _, newer := errors.AsType[*NewerSchemaError](err); newer {
			leaveAsFound()
		}
		return nil, &OpenError{Path: cfg.Path, err: err}
	}
	return db, nil
}

// besideDatabase returns what removes the index and the empty log that SQLite adds beside
// the database at path even to read it, as far as they are not there yet.
func besideDatabase(path string) func() {
	_, indexErr := os.Lstat(path + shmSuffix)
	_, logErr := os.Lstat(path + walSuffix)
	return func() {
		if errors.Is(indexErr, os.ErrNotExist) {
			_ = os.Remove(path + shmSuffix)
		}
		if size, err := fileSize(path + walSuffix); errors.Is(logErr, os.ErrNotExist) && err == nil && size == 0 {
			_ = os.Remove(path + walSuffix)
		}
	}
}

func open(cfg Config) (*DB, error) {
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

	uriPath := sqliteURIPath(cfg.Path)

	logRead, err := readLargeLog(cfg.Path, uriPath, readLogStall, cfg.Progress)
	if err != nil {
		return nil, err
	}
	defer logRead()
	if err = refuseUnusable(cfg.Path, uriPath); err != nil {
		return nil, err
	}
	if cfg.KeepSchema {
		if err = refuseOlder(uriPath); err != nil {
			return nil, err
		}
	}

	// Every pragma rides the DSN, not an ExecContext after Open. Pragmas are
	// connection-scoped, so a pragma executed once lands on whichever connection
	// the pool happened to hand out and every later connection — including the
	// replacement for one recycled at ConnMaxLifetime — silently reverts to the
	// SQLite default. On the write handle that matters most: it is one
	// connection, and losing synchronous=NORMAL there means an fsync per commit.
	base := fmt.Sprintf(
		"file:%s?_txlock=immediate"+
			"&_pragma=journal_mode(WAL)"+
			"&_pragma=synchronous(NORMAL)"+
			"&_pragma=cache_size(-64000)"+ // 64MB cache
			"&_pragma=temp_store(MEMORY)"+
			"&_pragma=secure_delete(fast)", // a replaced value must not linger on its page
		uriPath,
	)
	if cfg.BusyTimeout > 0 {
		base += fmt.Sprintf("&_busy_timeout=%d", cfg.BusyTimeout)
	}
	dsn := base + "&_pragma=foreign_keys(1)"

	// SQLite allows exactly one writer at a time. When several pooled
	// connections write concurrently the loser is rejected with SQLITE_BUSY once
	// the busy timeout is spent, and the caller loses the row — ten of 74 SNMP
	// polling targets lost observations that way on CT313 (#2453). Writes
	// therefore go through their own single-connection handle, so a competing
	// writer waits in Go's connection queue (bounded by its own context) instead
	// of racing at the SQLite level. Reads keep the multi-connection pool: WAL
	// readers never block the writer.
	rule := &logRule{}
	rule.keep.Store(true) // until writeBackLog has seen the log
	readConn, err := rule.openHandle(dsn, cfg.MaxOpenConns, cfg.MaxIdleConns, cfg.ConnMaxLifetime)
	if err != nil {
		return nil, err
	}
	writeConn, err := rule.openHandle(dsn, 1, 1, cfg.ConnMaxLifetime)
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

	reportConn, err := rule.openHandle(dsn+"&_pragma=query_only(1)", 1, 1, cfg.ConnMaxLifetime)
	if err != nil {
		_ = writeConn.Close()
		_ = readConn.Close()
		return nil, err
	}

	db := &DB{
		readConn:   readConn,
		writeConn:  writeConn,
		reportConn: reportConn,
		rule:       rule,
		path:       cfg.Path,
		unsaved:    make(map[string]unsavedFailures),
	}

	if migrateErr := bringUpToDate(cfg, base); migrateErr != nil {
		_ = db.closeHandles()
		return nil, migrateErr
	}

	if logErr := db.writeBackLog(base, writeBackRetry); logErr != nil {
		_ = db.closeHandles()
		return nil, logErr
	}

	// Seed default profile if database is empty
	if seedErr := db.seedDefaultProfile(); seedErr != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to seed default profile: %w", seedErr)
	}

	return db, nil
}

// bringUpToDate runs the migrations that are still to come, unless the schema stays.
func bringUpToDate(cfg Config, base string) error {
	if cfg.KeepSchema {
		return nil
	}
	copier := newUpgradeCopier(cfg.Path)
	copier.undoRoom = cfg.UndoRoom
	if err := migrate(migrateDSN(base), copier, cfg.Progress); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}
	return nil
}

// Close empties the write-ahead log and closes the database, unless the log is
// still large: see closeHandles.
func (db *DB) Close() error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return nil
	}

	db.closed = true
	if db.stopWriteBack() {
		return db.closeHandles()
	}

	// Checkpoint WAL before closing for clean shutdown
	ctx, cancel := context.WithTimeout(context.Background(), dbPingTimeoutSeconds*time.Second)
	defer cancel()
	if err := db.checkpoint(ctx, db.writeConn, "TRUNCATE"); err != nil {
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
	return db.queryOn(ctx, db.readConn, query, args...)
}

func (db *DB) queryOn(ctx context.Context, conn *sql.DB, query string, args ...any) (*sql.Rows, error) {
	db.mu.RLock()
	defer db.mu.RUnlock()

	if db.closed {
		return nil, errors.New("database is closed")
	}

	//nolint:sqlclosecheck // Caller is responsible for closing rows
	rows, err := conn.QueryContext(ctx, query, args...)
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
	return finishTx(tx, fn)
}

// finishTx runs fn in tx, and ends tx as [DB.WithTx] says.
func finishTx(tx *sql.Tx, fn func(*sql.Tx) error) error {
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
