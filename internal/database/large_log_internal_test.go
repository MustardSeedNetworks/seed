package database

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRoomIsForWhatTheMigrationsChange(t *testing.T) {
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
	require.Greater(t, room(46), before47+1<<20, "migration 48 drops three of its indexes")
}

func TestAnInterruptedUpgradeNeedsRoomToo(t *testing.T) {
	t.Parallel()
	copier := newUpgradeCopier(previousDatabase(t))
	kept, err := copier.copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	copier.room = 1000
	copier.free = func(string) (uint64, error) { return diskReserve + 999, nil }
	name, err := copier.copyBefore(t.Context(), previousSchema+1, 48)
	require.Equal(t, kept, name)
	var noRoom *copySpaceError
	require.ErrorAs(t, err, &noRoom)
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
	require.NotNil(t, db.stopWriteBack)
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
	time.Sleep(300 * time.Millisecond)
	require.Zero(t, scalar[int](t, writer, "PRAGMA wal_autocheckpoint"), "still trying")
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
	ended := make(chan struct{})
	go func() {
		db.stopWriteBack()
		close(ended)
	}()
	select {
	case <-ended:
	case <-time.After(10 * time.Second):
		t.Fatal("the attempts go on after closing")
	}
}
