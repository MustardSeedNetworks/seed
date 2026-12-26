package database

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/timeseries/telemetry"
)

// sqliteFullError is the driver's own error for a file that cannot grow.
func sqliteFullError(t *testing.T) error {
	t.Helper()
	db, err := Open(filepath.Join(t.TempDir(), "full.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(t.Context(), `PRAGMA max_page_count = 1`)
	require.NoError(t, err)
	_, err = db.Exec(t.Context(), `CREATE TABLE filler AS SELECT randomblob(1000000) AS b`)
	require.True(t, isDiskFull(err), "got %v", err)
	require.ErrorContains(t, err, "database or disk is full", "internal/logging throttles on this text")
	return err
}

// TestPurgeInBatchesOnAFullDisk pins #4315: a purge whose batch does not fit
// in the space left restarts the WAL and retries smaller, instead of failing
// and freeing nothing.
func TestPurgeInBatchesOnAFullDisk(t *testing.T) {
	t.Parallel()
	full := sqliteFullError(t)

	tests := []struct {
		name        string
		fits        int64 // the largest batch the disk has room for
		wantDeleted int64
		wantErr     bool
	}{
		{name: "room for a full batch", fits: purgeBatch, wantDeleted: 120_000},
		{name: "room for a small batch", fits: 2_000, wantDeleted: 120_000},
		{name: "no room at all", fits: 0, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			left, restarts, tries := int64(120_000), 0, 0
			deleted, err := purgeInBatches(purgeBatch, func(limit int64) (int64, error) {
				tries++
				if limit > tt.fits {
					return 0, full
				}
				n := min(limit, left)
				left -= n
				return n, nil
			}, func() error { restarts++; return nil })
			if tt.wantErr {
				require.ErrorIs(t, err, full)
				require.Less(t, tries, 20)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.wantDeleted, deleted)
			require.Equal(t, tt.fits < purgeBatch, restarts > 0)
		})
	}
}

// TestPurgeInBatchesStopsOnOtherErrors keeps the retry to a full disk.
func TestPurgeInBatchesStopsOnOtherErrors(t *testing.T) {
	t.Parallel()
	broken := errors.New("no such table")
	tries := 0
	_, err := purgeInBatches(purgeBatch, func(int64) (int64, error) { tries++; return 0, broken },
		func() error { return nil })
	require.ErrorIs(t, err, broken)
	require.Equal(t, 1, tries)
}

// TestMetricsPurgeCrossesBatches purges a raw, hourly and daily backlog larger
// than one batch and keeps the rows inside the window.
func TestMetricsPurgeCrossesBatches(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	const backlog = purgeBatch + 10
	_, err = db.Exec(ctx, `INSERT INTO metric_series (id, client_id, target_kind, target_id, metric_type, unit)
		VALUES (1, 'default', 'interface', 'gone', 'm', ''), (2, 'default', 'interface', 'eth0', 'm', '')`)
	require.NoError(t, err)
	const series = `WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < ?) `
	for _, stmt := range []string{
		`INSERT INTO metric_samples (series_id, ts, value) ` + series + `SELECT 1, unixepoch('2026-01-01') + i, 0 FROM n`,
		`INSERT INTO metrics_hourly (metric_type, interface_name, hour_bucket, sample_count, avg_value, min_value, max_value, target_id) ` +
			series + `SELECT 'm', 'eth' || i, '2026-01-01T00:00:00Z', 1, 0, 0, 0, 'eth' || i FROM n`,
		`INSERT INTO metrics_daily (metric_type, interface_name, day_bucket, sample_count, avg_value, min_value, max_value, target_id) ` +
			series + `SELECT 'm', 'eth' || i, '2026-01-01', 1, 0, 0, 0, 'eth' || i FROM n`,
	} {
		_, err = db.Exec(ctx, stmt, backlog)
		require.NoError(t, err)
	}
	for _, stmt := range []string{
		`INSERT INTO metric_samples (series_id, ts, value) VALUES (2, unixepoch('2026-02-02'), 0)`,
		`INSERT INTO metrics_hourly (metric_type, interface_name, hour_bucket, sample_count, avg_value, min_value, max_value)
			VALUES ('m', 'eth0', '2026-02-02T00:00:00Z', 1, 0, 0, 0)`,
		`INSERT INTO metrics_daily (metric_type, interface_name, day_bucket, sample_count, avg_value, min_value, max_value)
			VALUES ('m', 'eth0', '2026-02-02', 1, 0, 0, 0)`,
	} {
		_, err = db.Exec(ctx, stmt)
		require.NoError(t, err)
	}

	src := NewMetricsRollupSource(db)
	cutoff := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	for table, purge := range map[string]func(context.Context, time.Time) (int64, error){
		"metric_samples": src.PurgeRaw, "metrics_hourly": src.PurgeHourly, "metrics_daily": src.PurgeDaily,
	} {
		deleted, purgeErr := purge(ctx, cutoff)
		require.NoError(t, purgeErr, table)
		require.Equal(t, int64(backlog), deleted, table)
		var left int
		require.NoError(t, db.QueryRow(ctx, `SELECT COUNT(*) FROM `+table).Scan(&left))
		require.Equal(t, 1, left, table)
	}
	var kept string
	require.NoError(t, db.QueryRow(ctx, `SELECT group_concat(target_id) FROM metric_series`).Scan(&kept))
	require.Equal(t, "eth0", kept, "a series with no samples left goes too")
}

// TestLimitGrowthLeavesPurgesRoom pins the order things stop in as the disk
// fills: measurements, then growth. Purges run throughout, and both come back
// once there is room.
func TestLimitGrowthLeavesPurgesRoom(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	measure := func() error {
		return db.Metrics().RecordTelemetry(ctx, telemetry.Sample{
			Interface: "eth0", At: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			Points: []telemetry.Point{{Type: telemetry.LinkCarrier, Value: 1, Unit: telemetry.UnitBool}},
		})
	}
	audit := func() error {
		_, execErr := db.Exec(ctx, `INSERT INTO audit_log (action, resource_id, timestamp)
			VALUES ('login', hex(randomblob(4000)), '2020-01-01T00:00:00Z')`)
		return execErr
	}

	const room = 40 * 4096
	require.NoError(t, db.LimitGrowth(ctx, diskReserve+measurementReserve))
	require.NoError(t, measure())

	require.NoError(t, db.LimitGrowth(ctx, diskReserve+room))
	require.ErrorIs(t, measure(), errMeasurementsPaused)
	require.NoError(t, audit(), "sign-in and audit records keep the last of the room")
	stored := int64(1)
	for ; stored < 100; stored++ {
		if err = audit(); err != nil {
			break
		}
	}
	require.True(t, isDiskFull(err), "got %v after %d rows", err, stored)

	require.NoError(t, db.LimitGrowth(ctx, 0), "no free space caps it where it is")
	deleted, err := db.Metrics().DeleteOlderThan(ctx, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.Equal(t, int64(1), deleted)
	_, err = db.Exec(ctx, `DELETE FROM audit_log`)
	require.NoError(t, err)
	require.NoError(t, audit(), "freed pages are reused")
	require.ErrorIs(t, measure(), errMeasurementsPaused, "until there is room for both")

	require.NoError(t, db.LimitGrowth(ctx, 1<<62), "a huge disk is no cap")
	require.NoError(t, measure(), "measurements resume by themselves")
}

// TestRunCleanupContinuesPastFailures pins #4315: one failed task used to skip
// every later purge, so nothing freed space.
func TestRunCleanupContinuesPastFailures(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	for _, stmt := range []string{
		`INSERT INTO speedtest_results (interface_name, timestamp) VALUES ('eth0', '2026-01-01T00:00:00Z')`,
		`INSERT INTO audit_log (action, timestamp) VALUES ('login', '2020-01-01T00:00:00Z')`,
		`INSERT INTO metric_series (id, client_id, target_kind, target_id, metric_type, unit)
			VALUES (1, 'default', 'interface', 'eth0', 'm', '')`,
		`INSERT INTO metric_samples (series_id, ts, value) VALUES (1, unixepoch('2020-01-01'), 0)`,
		`INSERT INTO listener_events (kind, source_addr, observed_at, payload_json, ingested_at)
			VALUES ('syslog', '192.0.2.1', '2020-01-01T00:00:00Z', '{}', '2020-01-01T00:00:00Z')`,
		`CREATE TRIGGER keep_metrics BEFORE DELETE ON metric_samples BEGIN SELECT RAISE(ABORT, 'metrics stuck'); END`,
		`CREATE TRIGGER keep_audit BEFORE DELETE ON audit_log BEGIN SELECT RAISE(ABORT, 'audit stuck'); END`,
		`DROP TABLE anomaly_rollups_daily`,
	} {
		_, err = db.Exec(ctx, stmt)
		require.NoError(t, err, stmt)
	}
	_, err = db.Exec(ctx, `INSERT INTO anomalies (id, def_key, source, category, severity, subject_kind, subject_id,
			title, description, recommendation, count, first_seen, last_seen, resolved_at, is_resolved)
		VALUES ('a', 'd', 'wired', 'c', 'info', 'k', 's', '', '', '', 1,
			'2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z', 1)`)
	require.NoError(t, err)

	policy := DefaultRetentionPolicy()
	policy.AnomalyRollupDailyDays = 730
	result, err := db.RunCleanup(ctx, policy)
	require.ErrorContains(t, err, "anomaly rollup census")
	require.ErrorContains(t, err, "metrics stuck")
	require.ErrorContains(t, err, "audit stuck")
	require.Equal(t, int64(1), result.SpeedTestsDeleted)
	require.Equal(t, int64(1), result.ListenerEventsDeleted)
	require.Zero(t, result.AnomaliesResolvedDeleted, "a row the census missed must wait for the next census")
}
