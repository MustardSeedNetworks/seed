package database

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestCompactMetricsKeepsHoursNotRolledUp upgrades an install stopped two
// hours after its last rollup. Those hours are in the old rows alone, which
// nothing reads after the migration. The hour in progress is left out: the retention engine
// would skip it as rolled up.
func TestCompactMetricsKeepsHoursNotRolledUp(t *testing.T) {
	const insertRaw = `INSERT INTO metrics (interface_name, metric_type, value, timestamp, target_kind, target_id) VALUES
		('sw/1', 'm', 1, '2026-12-01T09:59:00Z', 'snmp_interface', 'sw/1'),
		('sw/1', 'm', 2, '2026-12-01T10:00:00Z', 'snmp_interface', 'sw/1'),
		('sw/1', 'm', 4, '2026-12-01T10:30:00Z', 'snmp_interface', 'sw/1'),
		('sw/1', 'm', 8, '2026-12-01T11:00:00Z', 'snmp_interface', 'sw/1'),
		('sw/1', 'm', 9, strftime('%Y-%m-%dT%H:%M:%SZ', 'now'), 'snmp_interface', 'sw/1')`
	for _, tc := range []struct {
		name, rolledUp, want string
	}{
		{
			"hourly rollups kept",
			`INSERT INTO metrics_hourly (metric_type, interface_name, hour_bucket, sample_count, avg_value, min_value, max_value)
				VALUES ('m', 'sw/1', '2026-12-01T09:00:00Z', 7, 5, 5, 5)`,
			"2026-12-01T09:00:00Z 7 5.0|2026-12-01T10:00:00Z 2 3.0|2026-12-01T11:00:00Z 1 8.0",
		},
		{"no hourly rollups on this tier", "SELECT 1", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := openRaw(t, filepath.Join(t.TempDir(), "seed.db"))
			provider, err := gooseProvider(conn)
			require.NoError(t, err)
			_, err = provider.UpTo(t.Context(), 49)
			require.NoError(t, err)
			for _, stmt := range []string{insertRaw, tc.rolledUp} {
				_, err = conn.ExecContext(t.Context(), stmt)
				require.NoError(t, err)
			}
			_, err = provider.UpTo(t.Context(), 50)
			require.NoError(t, err)
			require.Equal(t, tc.want, scalar[string](t, conn, `SELECT COALESCE(group_concat(line, '|'), '') FROM (
				SELECT hour_bucket || ' ' || sample_count || ' ' || avg_value AS line FROM metrics_hourly ORDER BY hour_bucket)`))
			require.Zero(t, scalar[int](t, conn, "SELECT COUNT(*) FROM metric_samples"))
			_, err = provider.DownTo(t.Context(), 49)
			require.NoError(t, err)
			require.Equal(t, 5, scalar[int](t, conn, "SELECT COUNT(*) FROM metrics"), "still there to go back to")
		})
	}
}

// TestOldMetricsAreRetired upgrades a database with raw rows in the old table.
// The purge drops the table with its last row, and compacting drops it at once.
func TestOldMetricsAreRetired(t *testing.T) {
	upgraded := func(t *testing.T) (string, *DB) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "seed.db")
		conn := openRaw(t, path)
		provider, err := gooseProvider(conn)
		require.NoError(t, err)
		_, err = provider.UpTo(t.Context(), 49)
		require.NoError(t, err)
		_, err = conn.ExecContext(t.Context(), `INSERT INTO metrics (interface_name, metric_type, value, timestamp)
			VALUES ('eth0', 'm', 1, '2026-12-01T00:00:00Z'), ('eth0', 'm', 1, '2026-12-02T00:00:00Z')`)
		require.NoError(t, err)
		require.NoError(t, conn.Close())
		db, err := Open(path)
		require.NoError(t, err)
		return path, db
	}
	oldRows := func(t *testing.T, db *DB) int {
		t.Helper()
		var exists bool
		require.NoError(t, db.QueryRow(t.Context(), oldMetricsExist).Scan(&exists))
		if !exists {
			return -1
		}
		var n int
		require.NoError(t, db.QueryRow(t.Context(), "SELECT COUNT(*) FROM metrics").Scan(&n))
		return n
	}

	t.Run("purge", func(t *testing.T) {
		_, db := upgraded(t)
		defer func() { _ = db.Close() }()
		for i, want := range []int{2, 1, -1} {
			_, err := db.Metrics().DeleteOlderThan(t.Context(), time.Date(2026, 12, i+1, 0, 0, 0, 0, time.UTC))
			require.NoError(t, err)
			require.Equal(t, want, oldRows(t, db))
		}
	})
	t.Run("purge with no room for measurements", func(t *testing.T) {
		_, db := upgraded(t)
		defer func() { _ = db.Close() }()
		require.NoError(t, db.LimitGrowth(t.Context(), 0))
		_, err := db.Metrics().DeleteOlderThan(t.Context(), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		require.Equal(t, -1, oldRows(t, db))
	})
	t.Run("compact", func(t *testing.T) {
		path, db := upgraded(t)
		require.NoError(t, db.Close())
		_, err := Compact(t.Context(), path)
		require.NoError(t, err)
		db, err = Open(path)
		require.NoError(t, err)
		defer func() { _ = db.Close() }()
		require.Equal(t, -1, oldRows(t, db))
	})
}
