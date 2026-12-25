package database

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/redact"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	"github.com/MustardSeedNetworks/seed/internal/support"
)

// Data retention period defaults (in days).
const (
	// defaultMetricsDays is the default retention period for metric data (3 months).
	defaultMetricsDays = 90

	// defaultAlertsDays is the default retention period for alerts (1 year).
	defaultAlertsDays = 365

	// defaultInactiveDeviceDays is the default period before removing inactive devices (1 month).
	defaultInactiveDeviceDays = 30

	// defaultAuditLogDays is the default retention period for audit logs (1 year).
	defaultAuditLogDays = 365

	// defaultSpeedTestDays is the default retention period for speed test results (3 months).
	defaultSpeedTestDays = 90

	// defaultAnomalyResolvedDays is the default retention for resolved anomalies
	// (90 days). Active anomalies are kept indefinitely (ADR-0021); only resolved
	// instances age out, bounding table growth on appliances.
	defaultAnomalyResolvedDays = 90

	// defaultMicroburstDays is the default retention period for microbursts
	// (3 months, as metrics).
	defaultMicroburstDays = 90

	// defaultVoIPDays is the default retention period for VoIP stream
	// windows (3 months, as metrics).
	defaultVoIPDays = 90

	// defaultRawIngestDays is the default retention period for listener
	// events (3 months, as the metrics derived from them).
	defaultRawIngestDays = 90

	// defaultSNMPObservationDays is how long raw SNMP observations are kept;
	// observation.RetentionDays says why, and bounds every list by it.
	defaultSNMPObservationDays = observation.RetentionDays
)

// SQL query fragment constants.
const (
	sqlAndTimestampGte = " AND timestamp >= ?"
	sqlAndTimestampLte = " AND timestamp <= ?"
	sqlAndType         = " AND type = ?"
	sqlAndSeverity     = " AND severity = ?"
	sqlAndDeviceID     = " AND device_id = ?"
	sqlLimit           = " LIMIT ?"
	sqlOffset          = " OFFSET ?"
)

// Error variables for common database errors.
var errDatabaseClosed = errors.New("database is closed")

// RetentionPolicy defines how long to keep different types of data.
type RetentionPolicy struct {
	// MetricsDays is how many days to keep metric data (0 = forever)
	MetricsDays int

	// AlertsDays is how many days to keep alerts (0 = forever)
	AlertsDays int

	// InactiveDeviceDays is how many days before removing inactive devices (0 = forever)
	InactiveDeviceDays int

	// BluetoothMissedDays is after how many days with a scan that did not hear a
	// Bluetooth device it is removed (0 = never). Days without a scan do not
	// count, so a Seed that was off deletes nothing.
	BluetoothMissedDays int

	// AuditLogDays is how many days to keep audit logs (0 = forever)
	AuditLogDays int

	// SpeedTestDays is how many days to keep speed test results (0 = forever)
	SpeedTestDays int

	// AnomalyResolvedDays is how many days to keep RESOLVED anomalies (0 =
	// forever). Active anomalies are never aged out (ADR-0021).
	AnomalyResolvedDays int

	// AnomalyRollupDailyDays is how many days to keep daily anomaly census
	// rollups, and the gate for writing them (ADR-0028 §4). It reuses the probe
	// DailyDays tier horizon (Pro 730, Free/Starter 0). When > 0 the maintenance
	// pass censuses the live anomaly table (census first) and purges census rows
	// older than this window; when 0 (Free/Starter) no census is written and any
	// existing rollups are purged in full, mirroring probe_rollups_daily.
	AnomalyRollupDailyDays int

	// MicroburstDays is how many days to keep microbursts (0 = forever)
	MicroburstDays int

	// VoIPDays is how many days to keep VoIP stream windows (0 = forever)
	VoIPDays int

	// SNMPObservationDays is how many days to keep raw SNMP observations
	// (0 = forever)
	SNMPObservationDays int

	// ListenerEventDays is how many days to keep syslog, trap and other
	// listener events (0 = forever)
	ListenerEventDays int
}

// DefaultRetentionPolicy returns the default retention policy.
func DefaultRetentionPolicy() RetentionPolicy {
	return RetentionPolicy{
		MetricsDays:         defaultMetricsDays,
		AlertsDays:          defaultAlertsDays,
		InactiveDeviceDays:  defaultInactiveDeviceDays,
		AuditLogDays:        defaultAuditLogDays,
		SpeedTestDays:       defaultSpeedTestDays,
		AnomalyResolvedDays: defaultAnomalyResolvedDays,
		MicroburstDays:      defaultMicroburstDays,
		VoIPDays:            defaultVoIPDays,
		SNMPObservationDays: defaultSNMPObservationDays,
		ListenerEventDays:   defaultRawIngestDays,
	}
}

// CleanupResult holds the results of a cleanup operation.
type CleanupResult struct {
	MetricsDeleted           int64
	AlertsDeleted            int64
	DevicesDeleted           int64
	AuditLogsDeleted         int64
	SpeedTestsDeleted        int64
	AnomaliesResolvedDeleted int64
	AnomalyRollupsCensused   int64
	AnomalyRollupsDeleted    int64
	MicroburstsDeleted       int64
	VoIPStreamsDeleted       int64
	SNMPObservationsDeleted  int64
	ListenerEventsDeleted    int64
	BluetoothDevicesDeleted  int64
	Duration                 time.Duration
}

// cleanupFunc is a function type for cleanup operations that delete records older than a cutoff time.
type cleanupFunc func(ctx context.Context, cutoff time.Time) (int64, error)

// cleanupTask represents a single cleanup operation with its configuration.
type cleanupTask struct {
	retentionDays int
	deleteFunc    cleanupFunc
	name          string
}

// runCleanupTask executes a single cleanup task if retention days > 0.
func (db *DB) runCleanupTask(ctx context.Context, task cleanupTask, now time.Time) (int64, error) {
	if task.retentionDays <= 0 {
		return 0, nil
	}

	cutoff := now.AddDate(0, 0, -task.retentionDays)
	deleted, err := task.deleteFunc(ctx, cutoff)
	if err != nil {
		return deleted, fmt.Errorf("failed to cleanup %s: %w", task.name, err)
	}

	return deleted, nil
}

// RunCleanup executes data cleanup based on the retention policy. A failed
// task does not stop the others: the result counts what was deleted and the
// error joins every failure.
func (db *DB) RunCleanup(ctx context.Context, policy RetentionPolicy) (*CleanupResult, error) {
	start := time.Now()
	result := &CleanupResult{}
	now := time.Now().UTC()

	// Anomaly daily-rollup census (ADR-0028) runs FIRST so a resolution-day row
	// is captured before cleanupResolvedAnomalies (below) can TTL-delete its live
	// row — census first, purge second. Gated on the DailyDays horizon: Pro
	// censuses + retains; Free/Starter (0) skip the census and purge any existing
	// rollups in full.
	var errs []error
	resolvedDays := policy.AnomalyResolvedDays
	if err := db.censusAnomalies(ctx, policy, now, result); err != nil {
		errs = append(errs, err)
		// Rows the census missed must still be there for the next one.
		resolvedDays = 0
	}
	if err := db.purgeAnomalyRollups(ctx, policy, now, result); err != nil {
		errs = append(errs, err)
	}

	tasks := []cleanupTask{
		{policy.MetricsDays, db.cleanupMetrics, "metrics"},
		{policy.AlertsDays, db.cleanupAlerts, "alerts"},
		{policy.InactiveDeviceDays, db.cleanupDevices, "devices"},
		{policy.AuditLogDays, db.deleteAuditLogsOlderThan, "audit logs"},
		{policy.SpeedTestDays, db.deleteSpeedTestsOlderThan, "speed tests"},
		{resolvedDays, db.cleanupResolvedAnomalies, "resolved anomalies"},
		{policy.MicroburstDays, db.Microbursts().DeleteOlderThan, "microbursts"},
		{policy.VoIPDays, db.VoIPStreams().DeleteOlderThan, "voip streams"},
		{policy.SNMPObservationDays, db.SNMPObservations().DeleteOlderThan, "snmp observations"},
		{policy.ListenerEventDays, db.ListenerEvents().DeleteOlderThan, "listener events"},
	}

	results := make([]int64, len(tasks))
	for i, task := range tasks {
		deleted, err := db.runCleanupTask(ctx, task, now)
		if err != nil {
			errs = append(errs, err)
		}
		results[i] = deleted
	}

	result.MetricsDeleted = results[0]
	result.AlertsDeleted = results[1]
	result.DevicesDeleted = results[2]
	result.AuditLogsDeleted = results[3]
	result.SpeedTestsDeleted = results[4]
	result.AnomaliesResolvedDeleted = results[5]
	result.MicroburstsDeleted = results[6]
	result.VoIPStreamsDeleted = results[7]
	result.SNMPObservationsDeleted = results[8]
	result.ListenerEventsDeleted = results[9]
	if policy.BluetoothMissedDays > 0 {
		deleted, err := db.BluetoothDevices().DeleteMissed(ctx, policy.BluetoothMissedDays)
		if err != nil {
			errs = append(errs, fmt.Errorf("failed to cleanup bluetooth devices: %w", err))
		}
		result.BluetoothDevicesDeleted = deleted
	}
	result.Duration = time.Since(start)

	return result, errors.Join(errs...)
}

// censusAnomalies writes the daily anomaly census (ADR-0028). RunCleanup calls
// it first so it reads resolved rows before they are TTL-purged. When
// AnomalyRollupDailyDays is 0 (Free/Starter) no census is written.
func (db *DB) censusAnomalies(
	ctx context.Context, policy RetentionPolicy, now time.Time, result *CleanupResult,
) error {
	if policy.AnomalyRollupDailyDays <= 0 {
		return nil
	}
	censused, err := db.Anomalies().CensusThrough(ctx, now)
	if err != nil {
		return fmt.Errorf("anomaly rollup census: %w", err)
	}
	result.AnomalyRollupsCensused = censused
	return nil
}

// purgeAnomalyRollups drops census rows past the horizon. At 0 (Free/Starter)
// the cutoff is now, so every rollup goes, mirroring probe_rollups_daily on
// those tiers.
func (db *DB) purgeAnomalyRollups(
	ctx context.Context, policy RetentionPolicy, now time.Time, result *CleanupResult,
) error {
	cutoff := now.AddDate(0, 0, -policy.AnomalyRollupDailyDays)
	deleted, err := db.Anomalies().PurgeRollupsDailyOlderThan(ctx, cutoff)
	if err != nil {
		return fmt.Errorf("anomaly rollup purge: %w", err)
	}
	result.AnomalyRollupsDeleted = deleted
	return nil
}

// cleanupMetrics wraps the Metrics().DeleteOlderThan call to match cleanupFunc signature.
func (db *DB) cleanupMetrics(ctx context.Context, cutoff time.Time) (int64, error) {
	return db.Metrics().DeleteOlderThan(ctx, cutoff)
}

// cleanupAlerts wraps the Alerts().DeleteOlderThan call to match cleanupFunc signature.
func (db *DB) cleanupAlerts(ctx context.Context, cutoff time.Time) (int64, error) {
	return db.Alerts().DeleteOlderThan(ctx, cutoff)
}

// cleanupDevices wraps the Devices().DeleteInactive call to match cleanupFunc signature.
func (db *DB) cleanupDevices(ctx context.Context, cutoff time.Time) (int64, error) {
	return db.Devices().DeleteInactive(ctx, cutoff)
}

// Vacuum optimizes the database file by reclaiming unused space.
func (db *DB) Vacuum(ctx context.Context) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errDatabaseClosed
	}

	_, err := db.writeConn.ExecContext(ctx, "VACUUM")
	if err != nil {
		return fmt.Errorf("failed to vacuum database: %w", err)
	}

	return nil
}

// Analyze updates database statistics for query optimization.
func (db *DB) Analyze(ctx context.Context) error {
	db.mu.Lock()
	defer db.mu.Unlock()

	if db.closed {
		return errDatabaseClosed
	}

	_, err := db.writeConn.ExecContext(ctx, "ANALYZE")
	if err != nil {
		return fmt.Errorf("failed to analyze database: %w", err)
	}

	return nil
}

// Optimize runs both vacuum and analyze for database maintenance.
func (db *DB) Optimize(ctx context.Context) error {
	if err := db.Vacuum(ctx); err != nil {
		return fmt.Errorf("optimize vacuum: %w", err)
	}
	if err := db.Analyze(ctx); err != nil {
		return fmt.Errorf("optimize analyze: %w", err)
	}
	return nil
}

// Helper functions for cleanup

func (db *DB) deleteAuditLogsOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := db.Exec(ctx, `
		DELETE FROM audit_log WHERE timestamp < ?
	`, cutoff.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("delete audit logs exec: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete audit logs rows affected: %w", err)
	}
	return rowsAffected, nil
}

func (db *DB) deleteSpeedTestsOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	result, err := db.Exec(ctx, `
		DELETE FROM speedtest_results WHERE timestamp < ?
	`, cutoff.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("delete speed tests exec: %w", err)
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("delete speed tests rows affected: %w", err)
	}
	return rowsAffected, nil
}

// cleanupResolvedAnomalies wraps Anomalies().DeleteResolvedOlderThan (ADR-0021).
func (db *DB) cleanupResolvedAnomalies(ctx context.Context, cutoff time.Time) (int64, error) {
	return db.Anomalies().DeleteResolvedOlderThan(ctx, cutoff)
}

// RecordAuditLog records an audit log entry.
func (db *DB) RecordAuditLog(ctx context.Context, entry *AuditLogEntry) error {
	return recordAuditLog(ctx, db.Exec, entry)
}

// recordAuditLog writes entry, without what [cleanAuditValue] takes out, through exec, so a caller can record it inside
// the transaction of the change it audits.
func recordAuditLog(
	ctx context.Context,
	exec func(context.Context, string, ...any) (sql.Result, error),
	entry *AuditLogEntry,
) error {
	if entry.Timestamp.IsZero() {
		entry.Timestamp = time.Now().UTC()
	}

	result, err := exec(ctx, `
		INSERT INTO audit_log
		(action, user, resource_type, resource_id, old_value_json, new_value_json,
		 ip_address, user_agent, timestamp)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, entry.Action, entry.User, entry.ResourceType, entry.ResourceID,
		cleanAuditValue(entry.OldValueJSON), cleanAuditValue(entry.NewValueJSON),
		entry.IPAddress, entry.UserAgent,
		entry.Timestamp.Format(time.RFC3339))
	if err != nil {
		return fmt.Errorf("failed to record audit log: %w", err)
	}

	id, err := result.LastInsertId()
	if err == nil {
		entry.ID = id
	}

	return nil
}

// NewestRecord is the date of the newest metric sample or audit entry, whichever
// is later: the zero time when there is neither.
func (db *DB) NewestRecord(ctx context.Context) (time.Time, error) {
	var sample sql.NullInt64
	var entry sql.NullString
	if err := db.QueryRow(ctx, `
		SELECT (SELECT MAX((SELECT MAX(ts) FROM metric_samples WHERE series_id = s.id)) FROM metric_series s),
		       (SELECT MAX(timestamp) FROM audit_log)`).Scan(&sample, &entry); err != nil {
		return time.Time{}, fmt.Errorf("read the newest record: %w", err)
	}
	var newest time.Time
	if entry.Valid {
		var err error
		if newest, err = time.Parse(time.RFC3339, entry.String); err != nil {
			return time.Time{}, fmt.Errorf("read the newest audit entry: %w", err)
		}
	}
	if at := time.Unix(sample.Int64, 0); sample.Valid && at.After(newest) {
		newest = at
	}
	return newest, nil
}

// maskAuditValue hides the credentials in a recorded value, which stays JSON.
// The row itself is kept as it was written.
func maskAuditValue(value string) string {
	if value == "" {
		return ""
	}
	value = cleanAuditValue(value)
	decoder := json.NewDecoder(strings.NewReader(value))
	decoder.UseNumber()
	var recorded any
	if err := decoder.Decode(&recorded); err != nil {
		return strconv.Quote(redact.Placeholder)
	}
	document := []any{recorded}
	config.MaskAddresses(document, redact.Placeholder)
	prepared, err := json.Marshal(document[0])
	if err != nil {
		return strconv.Quote(redact.Placeholder)
	}
	var counts []string
	if onlyNumbersUnder(revokedCount, document[0]) {
		counts = []string{revokedCount}
	}
	masked, _, err := support.RedactJSONExcept(prepared, counts...)
	if err != nil {
		return strconv.Quote(redact.Placeholder)
	}
	var out bytes.Buffer
	if err = json.Compact(&out, masked); err != nil {
		return strconv.Quote(redact.Placeholder)
	}
	return out.String()
}

// GetAuditLogs retrieves audit log entries matching opts, newest first. The
// order is by ID, since entries written in the same second share a timestamp.
// Releases 0.306 and 0.307 left columns of some entries NULL.
func (db *DB) GetAuditLogs(ctx context.Context, opts AuditLogOptions) ([]*AuditLogEntry, error) {
	query := `
		SELECT id, action, COALESCE(user, ''), COALESCE(resource_type, ''), COALESCE(resource_id, ''),
		       COALESCE(old_value_json, ''), COALESCE(new_value_json, ''),
		       COALESCE(ip_address, ''), COALESCE(user_agent, ''), timestamp
		FROM audit_log
		WHERE 1=1
	`
	var args []any

	if opts.Action != "" {
		query += " AND action = ?"
		args = append(args, opts.Action)
	}

	if opts.User != "" {
		query += " AND user = ?"
		args = append(args, opts.User)
	}

	if opts.ResourceType != "" {
		query += " AND resource_type = ?"
		args = append(args, opts.ResourceType)
	}

	if opts.ResourceID != "" {
		query += " AND resource_id = ?"
		args = append(args, opts.ResourceID)
	}

	if !opts.Since.IsZero() {
		query += sqlAndTimestampGte
		args = append(args, opts.Since.UTC().Format(time.RFC3339))
	}

	if opts.BeforeID > 0 {
		query += " AND id < ?"
		args = append(args, opts.BeforeID)
	}

	query += " ORDER BY id DESC"

	if opts.Limit > 0 {
		query += sqlLimit
		args = append(args, opts.Limit)
	}

	rows, err := db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query audit logs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var entries []*AuditLogEntry
	for rows.Next() {
		var e AuditLogEntry
		var timestamp string
		var user, resType, resID, oldVal, newVal, ip, ua string

		scanErr := rows.Scan(&e.ID, &e.Action, &user, &resType, &resID, &oldVal, &newVal,
			&ip, &ua, &timestamp)
		if scanErr != nil {
			return nil, fmt.Errorf("failed to scan audit log: %w", scanErr)
		}

		e.User = user
		e.ResourceType = resType
		e.ResourceID = resID
		e.OldValueJSON = maskAuditValue(oldVal)
		e.NewValueJSON = maskAuditValue(newVal)
		e.IPAddress = ip
		e.UserAgent = ua
		if t, parseErr := time.Parse(time.RFC3339, timestamp); parseErr == nil {
			e.Timestamp = t
		}

		entries = append(entries, &e)
	}

	if rowsErr := rows.Err(); rowsErr != nil {
		return nil, fmt.Errorf("audit logs rows iteration: %w", rowsErr)
	}
	return entries, nil
}

// AuditLogOptions specifies criteria for querying audit logs.
type AuditLogOptions struct {
	Action       string
	User         string
	ResourceType string
	ResourceID   string
	Since        time.Time
	// BeforeID keeps entries older than the one it names, to page back.
	BeforeID int64
	Limit    int
}

// Common audit log actions.
const (
	AuditActionCreate   = "create"
	AuditActionUpdate   = "update"
	AuditActionDelete   = "delete"
	AuditActionLogin    = "login"
	AuditActionLogout   = "logout"
	AuditActionScan     = "scan"
	AuditActionExport   = "export"
	AuditActionSettings = "settings"
)
