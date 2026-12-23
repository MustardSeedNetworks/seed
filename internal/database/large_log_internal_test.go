package database

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRoomIsForWhatTheMigrationsWrite(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn := openRaw(t, path)
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	room := func(from int64) uint64 {
		need, roomErr := roomForMigrations(t.Context(), conn, provider, from)
		require.NoError(t, roomErr)
		return need
	}
	fill := func(table, values string) {
		_, fillErr := conn.ExecContext(t.Context(), `WITH RECURSIVE c(i) AS
			(SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 20000) INSERT INTO `+table+` `+values)
		require.NoError(t, fillErr)
	}
	require.Zero(t, room(54), "nothing is pending")
	before47, before53 := room(46), room(52)
	fill("metrics (interface_name, metric_type, value, timestamp)", `SELECT 'eth0', 'x', i, '2026-12-01' FROM c`)
	require.Equal(t, before53, room(52), "migration 53 only reads metrics")
	require.Greater(t, room(46), before47+megabyte, "migration 48 drops three of its indexes")
}

func TestNamesWritten(t *testing.T) {
	t.Parallel()
	names := namesWritten(`-- a comment names users
-- +goose Up
-- reads: metrics, logs
INSERT INTO metrics_hourly SELECT id FROM metrics; -- and jobs
DELETE FROM probes WHERE id IN (SELECT id FROM logs);
-- +goose Down
DROP TABLE clients;`)
	for name, want := range map[string]bool{
		"metrics_hourly": true, "probes": true,
		"metrics": false, "logs": false, "users": false, "jobs": false, "clients": false,
	} {
		require.Equal(t, want, names[name], name)
	}
}

// Room is asked for every table that a migration names, once per migration. A
// migration says of each table that can hold gigabytes whether it writes to it.
func TestMigrationsStateWhatTheyDoWithLargeTables(t *testing.T) {
	t.Parallel()
	large := append(tablesWithoutRowsInUpgradeCopy(),
		"audit_log", "flow_applications_hourly", "flow_conversations_hourly", "logs", "metrics_daily",
		"metrics_hourly", "probe_rollups_hourly")
	states := regexp.MustCompile(`(?m)^-- (?:reads|writes): (.+)$`)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		require.NoError(t, readErr)
		up, _, _ := strings.Cut(string(data), "-- +goose Down")
		var stated []string
		for _, line := range states.FindAllStringSubmatch(up, -1) {
			stated = append(stated, sqlWord.FindAllString(line[1], -1)...)
		}
		words := sqlWord.FindAllString(sqlComment.ReplaceAllString(up, ""), -1)
		for _, table := range large {
			at := slices.Index(words, table)
			// A table it makes itself is empty.
			if at < 0 || at >= 2 && words[at-2] == "CREATE" && words[at-1] == "TABLE" {
				continue
			}
			require.Contains(t, stated, table, "%s: add a line '-- reads: %s' if it writes nothing to it, "+
				"or '-- writes: %s', below '-- +goose Up'", file, table, table)
		}
	}
}

func TestAnInterruptedUpgradeNeedsRoomToo(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	copier := newUpgradeCopier(path)
	kept, err := copier.copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	copier.room = 1000
	free := uint64(diskReserve + 999)
	copier.free = func(string) (uint64, error) { return free, nil }
	_, err = copier.copyBefore(t.Context(), previousSchema+1, 48)
	var noRoom *copySpaceError
	require.ErrorAs(t, err, &noRoom)
	said := (&OpenError{Path: path, err: err}).Error()
	require.Contains(t, said, "free at least 1 MB more")
	require.Contains(t, said, kept+" holds the database from before it")
	require.NotContains(t, said, "previous version still opens it")

	// The log of the first attempt is on the disk already.
	require.NoError(t, os.WriteFile(path+walSuffix, make([]byte, 1), 0o600))
	name, err := copier.copyBefore(t.Context(), previousSchema+1, 48)
	require.NoError(t, err)
	require.Equal(t, kept, name)
}

// crashedWithLargeLog is a database whose write-ahead log was not written back.
func crashedWithLargeLog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.db")
	db, err := Open(path)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	for _, sql := range []string{
		keepLog, `CREATE TABLE big (b BLOB)`,
		`WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 70)
		 INSERT INTO big SELECT zeroblob(1048576) FROM c`,
	} {
		_, err = db.Exec(t.Context(), sql)
		require.NoError(t, err)
	}
	crashed := filepath.Join(t.TempDir(), "seed.db")
	for _, suffix := range []string{"", walSuffix} {
		data, readErr := os.ReadFile(path + suffix)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(crashed+suffix, data, 0o600))
	}
	return crashed
}

func requireLogWrittenBack(t *testing.T, db *DB) {
	t.Helper()
	require.Eventually(t, func() bool {
		size, err := fileSize(db.path + walSuffix)
		return err == nil && size < megabyte && scalar[int](t, db.writeConn, "PRAGMA wal_autocheckpoint") == 1000
	}, time.Minute, 20*time.Millisecond)
	require.Equal(t, 70, scalar[int](t, db.writeConn, "SELECT COUNT(*) FROM big"))
}

func TestALargeLogIsWrittenBackBesideTheService(t *testing.T) {
	t.Parallel()
	db, err := Open(crashedWithLargeLog(t))
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	require.NotNil(t, db.writeBack)
	_, err = db.Exec(t.Context(), `INSERT INTO settings (key, value, updated_at) VALUES ('a', 'b', '')`)
	require.NoError(t, err, "writes go on meanwhile")
	requireLogWrittenBack(t, db)
}

func TestALargeLogWithoutItsDatabaseIsKept(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	require.NoError(t, os.Truncate(path, 0))
	_, err := Open(path)
	require.ErrorIs(t, err, errOrphanedWAL)
	size, err := fileSize(path + walSuffix)
	require.NoError(t, err)
	require.Greater(t, size, int64(largeLog))
}

func TestWritingTheLogBackIsTriedAgain(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	reader := openRaw(t, path) // before Seed, so its snapshot stays in use
	held, err := reader.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	var n int
	require.NoError(t, held.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM big").Scan(&n))

	writer := openRaw(t, path)
	db := &DB{path: path, writeConn: writer}
	require.NoError(t, db.writeBackLog("file:"+sqliteURIPath(path), 50*time.Millisecond))
	defer db.stopWriteBack()
	require.Eventually(t, func() bool {
		return scalar[int](t, writer, "PRAGMA wal_autocheckpoint") == 1000
	}, time.Minute, 20*time.Millisecond, "ordinary writes keep the log small although it could not be emptied")
	size, err := fileSize(path + walSuffix)
	require.NoError(t, err)
	require.Greater(t, size, int64(largeLog))
	require.NoError(t, held.Rollback())
	requireLogWrittenBack(t, db)
}

// The commit of a large migration would otherwise write the log back, silently.
func TestAMigrationLeavesTheLogForLater(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	conn, err := openHandle(migrateDSN("file:"+sqliteURIPath(path)+"?_pragma=journal_mode(WAL)"), 1, 1, 0)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	stored, err := fileSize(path)
	require.NoError(t, err)
	_, err = conn.ExecContext(t.Context(), `CREATE TABLE big AS SELECT zeroblob(20000000) AS b`)
	require.NoError(t, err)
	after, err := fileSize(path)
	require.NoError(t, err)
	require.Equal(t, stored, after, "the log was written back at the commit")
	logged, err := fileSize(path + walSuffix)
	require.NoError(t, err)
	require.Greater(t, logged, int64(20000000))
}

func TestClosingEndsTheAttempts(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	db := &DB{path: path, writeConn: openRaw(t, path)}
	require.NoError(t, db.writeBackLog("file:/nowhere/seed.db", time.Hour))
	began := time.Now()
	require.True(t, db.stopWriteBack(), "it was not done")
	require.Less(t, time.Since(began), writeBackStop)
	<-db.writeBack.done
}

// Ordinary writes take over when the work keeps failing.
func TestOrdinaryWritesTakeOverAfterRepeatedFailures(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	db := &DB{path: path, writeConn: openRaw(t, path)}
	require.NoError(t, db.writeBackLog("file:/nowhere/seed.db", 10*time.Millisecond))
	defer db.stopWriteBack()
	require.Eventually(t, func() bool {
		return scalar[int](t, db.writeConn, "PRAGMA wal_autocheckpoint") == 1000
	}, time.Minute, 10*time.Millisecond)
}

// Closing does not write a large log back, which can outlast a stop.
func TestClosingLeavesALargeLogForTheNextStart(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	uri := "file:" + sqliteURIPath(path)
	db := &DB{path: path, readConn: openRaw(t, path), writeConn: openRaw(t, path), reportConn: openRaw(t, path)}
	require.NoError(t, db.writeBackLog("file:/nowhere/seed.db", time.Hour))
	require.NoError(t, db.Close())
	size, err := fileSize(path + walSuffix)
	require.NoError(t, err)
	require.Greater(t, size, int64(largeLog))

	next := openRaw(t, path)
	again := &DB{path: path, writeConn: next}
	require.NoError(t, again.writeBackLog(uri, 50*time.Millisecond))
	defer again.stopWriteBack()
	requireLogWrittenBack(t, again)
}

func TestReadingALogHasALimit(t *testing.T) {
	t.Parallel()
	require.Equal(t, dbConnTimeoutSeconds*time.Second+100*time.Second, readLogLimit(1000*megabyte))
	require.Equal(t, maxReadLog, readLogLimit(1<<40))

	path := crashedWithLargeLog(t)
	began := time.Now()
	_, err := readLargeLog(path, sqliteURIPath(path), func(int64) time.Duration { return time.Millisecond })
	require.ErrorIs(t, err, errSlowLog)
	require.ErrorContains(t, err, path+walSuffix)
	require.ErrorContains(t, err, "within 1ms")
	require.Less(t, time.Since(began), time.Second, "the limit does not wait for SQLite")
}
