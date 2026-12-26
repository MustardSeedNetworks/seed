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
	"time"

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
	conn, err := openHandle("file:" + sqliteURIPath(path) + "?_pragma=foreign_keys(0)")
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

	err := migrate("file:"+sqliteURIPath(path)+"?_pragma=foreign_keys(0)", copier, nil)
	var noRoom *copySpaceError
	require.ErrorAs(t, err, &noRoom)
	require.Greater(t, noRoom.need, uint64(diskReserve))
	require.ErrorContains(t, &OpenError{Path: path, err: err},
		"Your data is untouched, and the previous version still opens it")
	require.Empty(t, copies(t, path))
	require.Equal(t, previousSchema, scalar[int](t, openRaw(t, path), "SELECT MAX(version_id) FROM goose_db_version"))

	copier.free = func(string) (uint64, error) { return noRoom.need, nil }
	require.NoError(t, migrate("file:"+sqliteURIPath(path)+"?_pragma=foreign_keys(0)", copier, nil),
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

// The earlier copy stays until the new one is complete, so the name is taken.
func TestASecondCopyInTheSameSecondHasANameOfItsOwn(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	renamed := path + ".before-upgrade-40-to-46-20261101T000000Z-2-old.tar.gz"
	require.NoError(t, os.WriteFile(renamed, nil, 0o600))
	copier := newUpgradeCopier(path)
	first, err := copier.copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	second, err := copier.copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	require.Equal(t, strings.TrimSuffix(first, upgradeCopySuffix)+"-2"+upgradeCopySuffix, second)
	require.Equal(t, []string{renamed, second}, copies(t, path), "the newest, and the one a person renamed")
}

// A failed upgrade can leave the previous version running on a database that is
// part way. What it writes there has to be in the copy the next upgrade makes.
func TestUpgradeAfterGoingBackCopiesWhatWasWrittenSince(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	run := func(statements ...string) {
		t.Helper()
		conn := openRaw(t, path)
		for _, stmt := range statements {
			_, err := conn.ExecContext(t.Context(), stmt)
			require.NoError(t, err, stmt)
		}
		require.NoError(t, conn.Close())
	}
	// Every start of Seed writes the MIB names again.
	began := time.Now().UTC().Add(-time.Hour)
	after := func(minutes int) time.Time { return began.Add(time.Duration(minutes) * time.Minute) }
	runs := func(at time.Time) {
		t.Helper()
		run(`INSERT OR REPLACE INTO mib_oid_names (name, oid, created_at)
			 VALUES ('sysDescr', '1.3.6.1.2.1.1.1', '` + at.Format(time.DateTime) + `')`)
	}
	runsAndAdds := func(user string, at time.Time) {
		t.Helper()
		runs(at)
		run(`INSERT INTO users (username, password_hash, role, created_at, updated_at)
			 VALUES ('` + user + `', 'hash', 'admin', '2026-12-02T00:00:00Z', '2026-12-02T00:00:00Z')`)
	}
	users := func(archive string) string {
		t.Helper()
		conn := openRaw(t, restoreCopy(t, archive))
		defer func() { _ = conn.Close() }()
		return scalar[string](t, conn, "SELECT group_concat(username, ' ' ORDER BY id) FROM users")
	}
	copier := newUpgradeCopier(path)
	fails := func(at time.Time) string {
		t.Helper()
		copier.now = at
		err := migrate("file:"+sqliteURIPath(path)+"?_pragma=foreign_keys(0)", copier, nil)
		require.ErrorContains(t, err, "refused")
		return err.Error()
	}

	copier.now = began
	first, err := copier.copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	conn := openRaw(t, path)
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), previousSchema+1)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	run(`UPDATE goose_db_version SET tstamp = '`+began.Format(time.DateTime)+`'`,
		`CREATE TRIGGER refuse BEFORE INSERT ON goose_db_version BEGIN SELECT RAISE(ABORT, 'refused'); END`)

	require.Contains(t, fails(after(1)), first+" holds the database from before this upgrade")
	require.Equal(t, []string{first}, copies(t, path), "nothing has run since the first copy")

	runsAndAdds("second", after(2))
	full := copier
	full.free = func(string) (uint64, error) { return 0, nil }
	var noRoom *copySpaceError
	require.ErrorAs(t, migrate("file:"+sqliteURIPath(path)+"?_pragma=foreign_keys(0)", full, nil), &noRoom)
	require.Empty(t, noRoom.copied, "room is needed for a second copy, not only to finish")
	said := fails(after(3))
	second := copies(t, path)
	require.Len(t, second, 2)
	require.Contains(t, second, first, "the upgrade has not succeeded yet")
	require.Equal(t, "keeper", users(second[0]))
	require.Equal(t, "keeper second", users(second[1]))
	require.Contains(t, said, first+" holds the database from before this upgrade began")
	require.Contains(t, said, second[1]+" also holds what Seed wrote after that")

	fails(after(4))
	require.Equal(t, second, copies(t, path), "nothing has run since the second copy")

	runsAndAdds("third", after(5))
	fails(after(6))
	third := copies(t, path)
	require.Len(t, third, 2, "the first copy and the newest")
	require.Contains(t, third, first)
	require.NotContains(t, third, second[1])

	runs(after(7))
	fails(after(8))
	fourth := copies(t, path)
	require.Len(t, fourth, 2, "a start that added nothing makes no third copy")
	require.Contains(t, fourth, first)
	require.Equal(t, "keeper second third", users(fourth[1]))

	run("DROP TRIGGER refuse")
	db, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	last := copies(t, path)
	require.Len(t, last, 1)
	require.NotEqual(t, first, last[0])
	require.Equal(t, "keeper second third", users(last[0]))
}

// A time nobody can read does not stop Seed: it copies once more.
func TestUpgradeWithAnUnreadableStartTimeMakesACopy(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	defer func() { _ = conn.Close() }()
	_, err := conn.ExecContext(t.Context(), `INSERT INTO mib_oid_names (name, oid, created_at)
		VALUES ('odd', '1.2.3', 'next Tuesday')`)
	require.NoError(t, err)

	now := time.Now().UTC()
	ran, err := ranSinceMigration(t.Context(), conn, now)
	require.NoError(t, err)
	require.Equal(t, now, ran)

	db, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	require.Len(t, copies(t, path), 1)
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
	require.ErrorContains(t, err, made[0]+" holds the database from before this upgrade)")
}

// A new table is copied unless it is listed as left out, so adding one fails
// here until somebody has decided. Raw measurements are left out; anything an
// operator would miss is copied.
func TestEveryTableIsDecidedForTheUpgradeCopy(t *testing.T) {
	t.Parallel()
	copied := strings.Fields(`
		alert_deliveries alert_rules alert_suppressions alerts anomalies anomaly_rollups_daily
		api_tokens audit_log autotest_results bluetooth_devices bluetooth_scan_days clients
		device_authorizations device_config_backups
		device_config_push_plans device_config_targets device_credentials device_group_members
		device_groups device_image_stagings device_images device_ipv6_addresses device_networks
		device_scan_days device_vulnerabilities devices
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

func TestTheCopyHasExactlyTheRowsOfTheDatabase(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	for _, sql := range []string{
		"CREATE TABLE a (id INTEGER PRIMARY KEY, x TEXT) STRICT",
		"CREATE UNIQUE INDEX a_x ON a(x)",
		"CREATE TABLE kept (x TEXT PRIMARY KEY) STRICT, WITHOUT ROWID",
		"CREATE TRIGGER a_kept AFTER INSERT ON a BEGIN INSERT INTO kept VALUES (NEW.x); END",
		`WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 100001)
			INSERT INTO a SELECT i - 50, i FROM c`, // several portions, and row numbers below 0
		"DELETE FROM kept WHERE x > '5'",
	} {
		_, err := conn.ExecContext(t.Context(), sql)
		require.NoError(t, err, sql)
	}
	archive, err := newUpgradeCopier(path).copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	copied := openRaw(t, restoreCopy(t, archive))
	for _, sql := range []string{
		"SELECT count(*) || ' ' || sum(id) || ' ' || sum(x) FROM a", "SELECT count(*) || ' ' || max(x) FROM kept",
	} {
		require.Equal(t, scalar[string](t, conn, sql), scalar[string](t, copied, sql), sql)
	}

	_, err = conn.ExecContext(t.Context(), "ATTACH DATABASE ? AS src", path)
	require.NoError(t, err)
	inTx(t, conn, func(tx *sql.Tx) {
		count, countErr := countRows(t.Context(), tx, "main", "a", nil)
		require.NoError(t, countErr)
		require.Equal(t, int64(100001), count)
		objects, readErr := schemaObjects(t.Context(), tx, srcObjects)
		require.NoError(t, readErr)
		require.NoError(t, checkCopy(t.Context(), tx, objects, nil))
		_, deleteErr := tx.ExecContext(t.Context(), "DELETE FROM main.a WHERE id = 7")
		require.NoError(t, deleteErr)
		require.EqualError(t, checkCopy(t.Context(), tx, objects, nil), "a has 100001 rows and its copy has 100000")
	})
}

func TestTheCopyLeavesMemoryToASmallMachine(t *testing.T) {
	t.Parallel()
	require.Equal(t, uint64(leastCopyMemory), copyMemory(0), "the system does not say")
	require.Equal(t, uint64(64*megabyte), copyMemory(512*megabyte))
	require.Equal(t, uint64(mostCopyMemory), copyMemory(64<<30))
	require.NotZero(t, availableMemory(t.Context()))
}
