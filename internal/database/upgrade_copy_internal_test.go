package database

import (
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/support"
)

// previousSchema is a schema version an earlier release shipped.
const previousSchema = 46

// previousDatabase is a database an earlier release left behind: its schema,
// an account, and a sample with its rollup.
func previousDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.db")
	conn := openRaw(t, path)
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), previousSchema)
	require.NoError(t, err)
	for _, stmt := range []string{
		"PRAGMA journal_mode = WAL",
		`INSERT INTO users (username, password_hash, role, created_at, updated_at)
		 VALUES ('keeper', 'hash', 'admin', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z')`,
		`INSERT INTO metrics (interface_name, metric_type, value, timestamp)
		 VALUES ('eth0', 'throughput', 1, '2026-12-01T00:00:00Z')`,
		`INSERT INTO metrics_hourly (interface_name, metric_type, hour_bucket, sample_count)
		 VALUES ('eth0', 'throughput', '2026-12-01T00:00:00Z', 1)`,
	} {
		_, err = conn.ExecContext(t.Context(), stmt)
		require.NoError(t, err, stmt)
	}
	require.NoError(t, conn.Close())
	return path
}

func openRaw(t *testing.T, path string) *sql.DB {
	t.Helper()
	conn, err := openHandle("file:"+sqliteURIPath(path)+"?_pragma=foreign_keys(0)", 1, 1, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func scalar[T any](t *testing.T, conn *sql.DB, query string) T {
	t.Helper()
	var value T
	require.NoError(t, conn.QueryRowContext(t.Context(), query).Scan(&value), query)
	return value
}

const schemaText = `SELECT group_concat(type || name || COALESCE(sql, ''), char(10)) FROM
	(SELECT type, name, sql FROM sqlite_schema WHERE name NOT LIKE 'sqlite_%' ORDER BY type, name)`

func copies(t *testing.T, path string) []string {
	t.Helper()
	found, err := filepath.Glob(path + ".before-upgrade-*")
	require.NoError(t, err)
	return found
}

func restoreCopy(t *testing.T, archive string) string {
	t.Helper()
	file, err := os.Open(archive)
	require.NoError(t, err)
	defer func() { _ = file.Close() }()
	path := filepath.Join(t.TempDir(), "seed.db")
	restored, err := support.Restore(
		file, []support.Target{{Entry: support.EntryDatabase, Path: path}}, securedir.Options{}, nil,
	)
	require.NoError(t, err)
	require.Equal(t, []string{support.EntryDatabase}, restored)
	return path
}

func TestUpgradeKeepsACopyThePreviousVersionCanUse(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	before := openRaw(t, path)
	wantSchema := scalar[string](t, before, schemaText)
	wantSequence := scalar[string](t, before, "SELECT group_concat(name || seq) FROM sqlite_sequence")
	require.NoError(t, before.Close())

	db, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	made := copies(t, path)
	require.Len(t, made, 1, "one copy, and nothing unfinished")
	info, err := os.Stat(made[0])
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Equal(t, fs.FileMode(0o600), info.Mode().Perm())
	}

	file, err := os.Open(made[0])
	require.NoError(t, err)
	extracted, err := support.Extract(file, t.TempDir())
	require.NoError(t, errors.Join(err, file.Close()))
	require.True(t, extracted.BeforeUpgrade, "the copy is not marked as one from before an update")

	restored := restoreCopy(t, made[0])
	conn := openRaw(t, restored)
	require.Equal(t, "ok", scalar[string](t, conn, "PRAGMA integrity_check"))
	require.Equal(t, wantSchema, scalar[string](t, conn, schemaText), "the previous version's schema, unchanged")
	require.Equal(t, wantSequence, scalar[string](t, conn, "SELECT group_concat(name || seq) FROM sqlite_sequence"))
	require.Equal(t, previousSchema, scalar[int](t, conn, "SELECT MAX(version_id) FROM goose_db_version"))
	require.Equal(t, "keeper", scalar[string](t, conn, "SELECT username FROM users"))
	require.Equal(t, 1, scalar[int](t, conn, "SELECT COUNT(*) FROM metrics_hourly"))
	require.Zero(t, scalar[int](t, conn, "SELECT COUNT(*) FROM metrics"))
	require.NoError(t, conn.Close())

	upgraded := openRaw(t, path)
	require.Equal(t, "keeper", scalar[string](t, upgraded, "SELECT username FROM users"))
	require.NoError(t, upgraded.Close())

	// Going back and upgrading again works, and starts from a new copy.
	again, err := Open(restored)
	require.NoError(t, err)
	require.NoError(t, again.Close())
	require.Len(t, copies(t, restored), 1)
}

func TestNoCopyWhenNothingIsPending(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seed.db")
	for range 2 { // a new database, then a current one
		db, err := Open(path)
		require.NoError(t, err)
		require.NoError(t, db.Close())
		require.Empty(t, copies(t, path))
	}
}

func TestUpgradeRefusesWithoutRoomForTheCopy(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	copier := newUpgradeCopier(path)
	copier.free = func(string) (uint64, error) { return diskReserve, nil }

	err := migrate("file:"+sqliteURIPath(path)+"?_pragma=foreign_keys(0)", copier)
	var noRoom *copySpaceError
	require.ErrorAs(t, err, &noRoom)
	require.Greater(t, noRoom.need, uint64(diskReserve))
	require.ErrorContains(t, &OpenError{Path: path, err: err},
		"Your data is untouched, and the previous version still opens it")
	require.Empty(t, copies(t, path))
	require.Equal(t, previousSchema, scalar[int](t, openRaw(t, path), "SELECT MAX(version_id) FROM goose_db_version"))

	copier.free = func(string) (uint64, error) { return noRoom.need, nil }
	require.NoError(t, migrate("file:"+sqliteURIPath(path)+"?_pragma=foreign_keys(0)", copier),
		"the space the refusal names is enough")
}

// Only a copy from before the upgrade began is any use to the previous version.
func TestInterruptedUpgradeKeepsItsFirstCopy(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	stale := path + ".before-upgrade-40-to-46-20261101T000000Z.tar.gz"
	require.NoError(t, os.WriteFile(stale, nil, 0o600))
	unfinished := path + copyRowsMark
	require.NoError(t, os.WriteFile(unfinished, []byte("left by a crash"), 0o600))

	first, err := newUpgradeCopier(path).copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	require.Equal(t, []string{first}, copies(t, path), "the newest copy only")

	conn := openRaw(t, path)
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), previousSchema+1)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	db, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	require.Equal(t, []string{first}, copies(t, path))
}

func TestFailedUpgradeNamesItsCopy(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	_, err := conn.ExecContext(t.Context(), `CREATE TRIGGER refuse BEFORE INSERT ON goose_db_version
		BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	_, err = Open(path)
	require.Error(t, err)
	made := copies(t, path)
	require.Len(t, made, 1)
	require.ErrorContains(t, err, made[0])
}

// A new table is copied unless it is listed as left out, so adding one fails
// here until somebody has decided. Raw measurements are left out; anything an
// operator would miss is copied.
func TestEveryTableIsDecidedForTheUpgradeCopy(t *testing.T) {
	t.Parallel()
	copied := strings.Fields(`
		alert_deliveries alert_rules alert_suppressions alerts anomalies anomaly_rollups_daily
		api_tokens audit_log autotest_results bluetooth_devices clients device_authorizations
		device_config_backups
		device_config_push_plans device_config_targets device_credentials device_group_members
		device_groups device_image_stagings device_images device_vulnerabilities devices
		flow_applications_daily flow_applications_hourly flow_conversations_daily
		flow_conversations_hourly goose_db_version job_idempotency jobs logs metric_series
		metrics_daily metrics_hourly mib_oid_names microburst_events outbox polling_targets probe_rollups_daily
		probe_rollups_hourly probes profiles reports scheduled_reports settings snmp_engine
		speedtest_results topology_arp_bindings topology_interfaces topology_links topology_nodes
		topology_target_nodes user_dashboards users voip_streams vulnerability_status_history
		webauthn_credentials wmi_inventories wmi_targets`)
	path := filepath.Join(t.TempDir(), "seed.db")
	conn := openRaw(t, path)
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	_, err = provider.Up(t.Context())
	require.NoError(t, err)

	decided := slices.Concat(copied, tablesWithoutRowsInUpgradeCopy())
	slices.Sort(decided)
	tables := strings.Fields(scalar[string](t, conn, `SELECT group_concat(name, ' ') FROM
		(SELECT name FROM sqlite_schema WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name)`))
	require.Equal(t, decided, tables)
}
