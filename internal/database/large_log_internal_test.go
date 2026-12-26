package database

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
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
		tx, roomErr := conn.BeginTx(t.Context(), nil)
		require.NoError(t, roomErr)
		defer func() { _ = tx.Rollback() }()
		objects, roomErr := schemaObjects(t.Context(), tx, ownObjects)
		require.NoError(t, roomErr)
		sizes, roomErr := countPages(t.Context(), tx, 0, nil)
		require.NoError(t, roomErr)
		need, roomErr := roomForMigrations(provider, from, objects, sizes)
		require.NoError(t, roomErr)
		return need
	}
	fill := func(table, values string) {
		_, fillErr := conn.ExecContext(t.Context(), `WITH RECURSIVE c(i) AS
			(SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 20000) INSERT INTO `+table+` `+values)
		require.NoError(t, fillErr)
	}
	sources := provider.ListSources()
	require.Zero(t, room(sources[len(sources)-1].Version), "nothing is pending")
	before47, before53 := room(46), room(52)
	fill("metrics (interface_name, metric_type, value, timestamp)", `SELECT 'eth0', 'x', i, '2026-12-01' FROM c`)
	require.Equal(t, before53, room(52), "migration 53 only reads metrics")
	require.Greater(t, room(46), before47+megabyte, "migration 48 drops three of its indexes")
}

func TestNamesWritten(t *testing.T) {
	t.Parallel()
	names := namesWritten(`-- a comment names users
-- reads: probes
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
	writes := regexp.MustCompile(`(?m)^-- writes: (.+)$`)
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		require.NoError(t, readErr)
		up := upHalf(string(data))
		var stated []string
		for _, line := range onlyReads.FindAllStringSubmatch(up, -1) {
			for _, table := range sqlWord.FindAllString(line[1], -1) {
				require.False(t, changes(up, table), "%s changes %s and states that it only reads it", file, table)
				stated = append(stated, table)
			}
		}
		for _, line := range writes.FindAllStringSubmatch(up, -1) {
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

// changes reports whether sql writes to table, alters, indexes or drops it, or
// drops an index named after it.
func changes(sql, table string) bool {
	return regexp.MustCompile(`(?is)\b(?:(?:INSERT(?:\s+OR\s+\w+)?|REPLACE)\s+INTO|UPDATE(?:\s+OR\s+\w+)?|` +
		`DELETE\s+FROM|(?:ALTER|DROP)\s+TABLE(?:\s+IF\s+EXISTS)?|(?:INDEX|TRIGGER)\s[^;]*?\sON|RENAME\s+TO)` +
		`\s+["\x60[]?` + table + `\b|\bDROP\s+INDEX\s[^;]*\bidx_` + table + `(?:_|\b)`).
		MatchString(sqlComment.ReplaceAllString(sql, ""))
}

func TestChanges(t *testing.T) {
	t.Parallel()
	for sql, want := range map[string]bool{
		"INSERT INTO logs (a) VALUES (1)":                     true,
		"insert or ignore\ninto logs SELECT 1":                true,
		"UPDATE logs SET a = 1":                               true,
		"DELETE FROM \"logs\"":                                true,
		"ALTER TABLE logs ADD COLUMN a":                       true,
		"DROP TABLE IF EXISTS logs":                           true,
		"CREATE UNIQUE INDEX i ON logs(a)":                    true,
		"DROP INDEX idx_logs_time":                            true,
		"CREATE TRIGGER t AFTER INSERT ON logs BEGIN":         true,
		"INSERT INTO logs_hourly SELECT a FROM logs":          false,
		"UPDATE kept SET a = (SELECT max(a) FROM logs)":       false,
		"-- DROP TABLE logs\nSELECT 1":                        false,
		"DELETE FROM kept WHERE a IN (SELECT a FROM logs)":    false,
		"INSERT INTO kept SELECT 1 FROM a JOIN logs ON 1 = 1": false,
	} {
		require.Equal(t, want, changes(sql, "logs"), sql)
	}
}

func TestAnInterruptedUpgradeNeedsRoomToo(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	copier := newUpgradeCopier(path)
	kept, err := copier.copyBefore(t.Context(), previousSchema, 48)
	require.NoError(t, err)
	copier.reached = copier.now
	copier.room = 1000
	free := uint64(diskReserve + 999)
	copier.free = func(string) (uint64, error) { return free, nil }
	_, err = copier.copyBefore(t.Context(), previousSchema+1, 48)
	var noRoom *copySpaceError
	require.ErrorAs(t, err, &noRoom)
	said := (&OpenError{Path: path, err: err}).Error()
	require.Contains(t, said, "free at least")
	require.Contains(t, said, kept+" holds the database from before it")
	require.NotContains(t, said, "previous version still opens it")

	// The log of the first attempt is on the disk already.
	require.NoError(t, os.WriteFile(path+walSuffix, make([]byte, 1), 0o600))
	name, err := copier.copyBefore(t.Context(), previousSchema+1, 48)
	require.NoError(t, err)
	require.Equal(t, kept, name)
}

// closeFully closes the handles that Close may leave to the end of the process.
func closeFully(t *testing.T, db *DB) {
	t.Helper()
	t.Cleanup(func() {
		_ = db.Close()
		if db.writeBack != nil {
			<-db.writeBack.done
		}
		_, _, _ = db.writeConn.Close(), db.readConn.Close(), db.reportConn.Close()
	})
}

// crashedWithLargeLog is a database whose write-ahead log was not written back.
func crashedWithLargeLog(t *testing.T) string {
	t.Helper()
	return crashedWithLargeLogIn(t, t.TempDir())
}

func crashedWithLargeLogIn(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.db")
	db, err := Open(path)
	require.NoError(t, err)
	closeFully(t, db)
	for _, sql := range []string{
		"PRAGMA wal_autocheckpoint(0)", `CREATE TABLE big (b BLOB)`,
		`WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 70)
		 INSERT INTO big SELECT zeroblob(1048576) FROM c`,
	} {
		_, err = db.Exec(t.Context(), sql)
		require.NoError(t, err)
	}
	crashed := filepath.Join(dir, "seed.db")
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
	closeFully(t, db)
	require.NotNil(t, db.writeBack)
	_, err = db.Exec(t.Context(), `INSERT INTO settings (key, value, updated_at) VALUES ('a', 'b', '')`)
	require.NoError(t, err, "writes go on meanwhile")
	requireLogWrittenBack(t, db)
}

// The page shows this number, so it must be the one the log names.
func TestTheSpaceTheLogNeedsIsKnownUntilItIsWrittenBack(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	db := &DB{rule: &logRule{}, path: path, writeConn: openRaw(t, path)}
	var free atomic.Uint64
	room := func(string) (uint64, error) { return free.Load(), nil }
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(func() { cancel(); <-done })
	free.Store(10 * megabyte)
	require.NoError(t, db.keepLog(ctx, true))
	require.Zero(t, db.LogNeedsMB())
	go func() {
		defer close(done)
		db.keepWritingBack(ctx, "file:"+sqliteURIPath(path), 20*time.Millisecond, room)
	}()
	requireNeeds := func() {
		t.Helper()
		require.Eventually(t, func() bool {
			said := roomForLog(ctx, db.writeConn, path, room)
			return said != nil && strings.HasSuffix(said.Error(),
				fmt.Sprintf(": free at least %d MB more", db.LogNeedsMB()))
		}, time.Minute, 10*time.Millisecond)
	}
	requireNeeds()
	first := db.LogNeedsMB()

	_, err := db.writeConn.ExecContext(ctx, "INSERT INTO big SELECT zeroblob(20000000)")
	require.NoError(t, err)
	requireNeeds()
	require.Greater(t, db.LogNeedsMB(), first, "the database grew in the log")

	free.Store(1 << 40)
	require.Eventually(t, func() bool { return db.LogNeedsMB() == 0 }, time.Minute, 10*time.Millisecond)
	<-done
	size, err := fileSize(path + walSuffix)
	require.NoError(t, err)
	require.Zero(t, size)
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
	db := &DB{rule: &logRule{}, path: path, writeConn: writer}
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
	conn, err := openHandle(migrateDSN("file:" + sqliteURIPath(path) + "?_pragma=journal_mode(WAL)"))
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
	db := &DB{rule: &logRule{}, path: path, writeConn: openRaw(t, path)}
	require.NoError(t, db.writeBackLog("file:/nowhere/seed.db", time.Hour))
	began := time.Now()
	require.True(t, db.stopWriteBack(), "it was not done")
	require.Less(t, time.Since(began), writeBackStop)
	<-db.writeBack.done
}

// Ordinary writes take over when only a part can be written back.
func TestOrdinaryWritesTakeOverFromARepeatedlyBusyLog(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	held, err := openRaw(t, path).BeginTx(t.Context(), nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = held.Rollback() })
	var n int
	require.NoError(t, held.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM big").Scan(&n))

	db := &DB{rule: &logRule{}, path: path, writeConn: openRaw(t, path)}
	_, err = db.writeConn.ExecContext(t.Context(), "INSERT INTO big SELECT zeroblob(100000)")
	require.NoError(t, err)
	pages, err := db.writeBackOnce(t.Context(), openRaw(t, path), freeSpace)
	require.ErrorContains(t, err, "the rest is in use")
	require.Positive(t, pages)
	require.NoError(t, db.writeBackLog("file:"+sqliteURIPath(path), 10*time.Millisecond))
	t.Cleanup(func() { db.stopWriteBack(); <-db.writeBack.done })
	require.Eventually(t, func() bool {
		return scalar[int](t, db.writeConn, "PRAGMA wal_autocheckpoint") == 1000
	}, time.Minute, 10*time.Millisecond)
}

// Without a page written back, each ordinary write would try all of it.
func TestOrdinaryWritesDoNotTakeOverWhenNothingCouldBeWritten(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	db := &DB{rule: &logRule{}, path: path, writeConn: openRaw(t, path)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	require.NoError(t, db.keepLog(ctx, true))
	go func() {
		defer close(done)
		db.keepWritingBack(ctx, "file:/nowhere/seed.db", 20*time.Millisecond, freeSpace)
	}()
	time.Sleep(time.Second)
	cancel()
	<-done
	require.Zero(t, scalar[int](t, db.writeConn, "PRAGMA wal_autocheckpoint"))
}

// Closing does not write a large log back, which can outlast a stop.
func TestClosingLeavesALargeLogForTheNextStart(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	uri := "file:" + sqliteURIPath(path)
	db := &DB{
		rule: &logRule{}, path: path,
		readConn: openRaw(t, path), writeConn: openRaw(t, path), reportConn: openRaw(t, path),
	}
	require.NoError(t, db.writeBackLog("file:/nowhere/seed.db", time.Hour))
	require.NoError(t, db.Close())
	size, err := fileSize(path + walSuffix)
	require.NoError(t, err)
	require.Greater(t, size, int64(largeLog))

	next := openRaw(t, path)
	again := &DB{rule: &logRule{}, path: path, writeConn: next}
	require.NoError(t, again.writeBackLog(uri, 50*time.Millisecond))
	defer again.stopWriteBack()
	requireLogWrittenBack(t, again)
}

func TestReadingALogGoesOnWhileItGetsOn(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "seed.db-shm")
	synctest.Test(t, func(t *testing.T) {
		read := make(chan error, 1)
		result := make(chan error, 1)
		go func() { result <- followLogRead(read, index, 1<<30, readLogStall, nil) }()
		for part := 1; part <= 10; part++ {
			require.NoError(t, os.WriteFile(index, make([]byte, part*32768), 0o600))
			time.Sleep(readLogStall - time.Minute)
			require.Empty(t, result, "a slow read is not given up")
		}
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		require.Len(t, result, 1, "it stands still")
		require.ErrorIs(t, <-result, errStalledLog)

		go func() { result <- followLogRead(read, index, 1<<30, readLogStall, nil) }()
		read <- nil
		require.NoError(t, <-result)
	})
}

func TestAStalledReadNamesTheLog(t *testing.T) {
	t.Parallel()
	path := crashedWithLargeLog(t)
	end, err := readLargeLog(path, sqliteURIPath(path), time.Microsecond, nil)
	t.Cleanup(end)
	require.ErrorIs(t, err, errStalledLog)
	require.ErrorContains(t, err, path+walSuffix)
	require.ErrorContains(t, err, "no progress for 1")
	require.Contains(t, (&OpenError{Path: path, err: err}).Error(), "Do not delete or move the -wal file")
}

func TestOldAddressesWaitForTheLog(t *testing.T) {
	t.Parallel()
	db, err := Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	require.NoError(t, db.CleanStoredAddresses(t.Context()), "there is no log to wait for")
	_, err = db.Exec(t.Context(), `INSERT INTO logs (timestamp, level, layer, message)
		VALUES ('', 'error', 'app', 'post alert https://example.com/secret: x')`)
	require.NoError(t, err)
	stored := func() string { return scalar[string](t, db.writeConn, "SELECT message FROM logs") }

	db.writeBack = &logWriteBack{cancel: func() {}, done: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, db.CleanStoredAddresses(ctx), context.DeadlineExceeded)
	require.Contains(t, stored(), "secret")

	close(db.writeBack.done)
	require.NoError(t, db.CleanStoredAddresses(t.Context()))
	require.NotContains(t, stored(), "secret")
}
