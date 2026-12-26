package database

import (
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/stretchr/testify/require"
)

type recorder struct {
	steps    []string
	advances atomic.Int64
}

func (r *recorder) SetStarting(step string) error {
	r.steps = append(r.steps, step)
	return nil
}

func (r *recorder) Advance() { r.advances.Add(1) }

func openWithProgress(t *testing.T, path string) (*DB, *recorder) {
	t.Helper()
	told := &recorder{}
	cfg := DefaultConfig(path)
	cfg.Progress = told
	db, err := OpenWithConfig(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db, told
}

func TestAnUpgradeSaysWhatItIsDoing(t *testing.T) {
	t.Parallel()
	path := previousDatabase(t)
	db, told := openWithProgress(t, path)
	require.Greater(t, len(told.steps), 8)
	require.Equal(t, []string{
		"measuring the database before updating it",
		"copying the database before updating it",
		"checking the copy of the database",
		"saving the copy of the database",
		"packing the copy of the database",
		"saving the packed copy of the database",
	}, told.steps[:6])
	pending := (len(told.steps) - 6) / 2
	for n := range pending {
		require.Equal(t, []string{
			fmt.Sprintf("updating the database, step %d of %d", n+1, pending),
			fmt.Sprintf("saving the database, step %d of %d", n+1, pending),
		}, told.steps[6+2*n:8+2*n])
	}

	// Normal service pays nothing for it.
	after := told.advances.Load()
	require.Positive(t, after)
	_, err := db.Exec(t.Context(), `INSERT INTO settings (key, value, updated_at) VALUES ('a', 'b', '')`)
	require.NoError(t, err)
	require.Equal(t, after, told.advances.Load(), "a normal connection reports its rows")

	require.NoError(t, db.Close())
	_, told = openWithProgress(t, path)
	require.Empty(t, told.steps, "nothing was pending")
}

func TestANewDatabaseNamesNoStep(t *testing.T) {
	t.Parallel()
	_, told := openWithProgress(t, filepath.Join(t.TempDir(), "seed.db"))
	require.Empty(t, told.steps)
}

// Progress is rows: a statement that is busy and writes none makes none.
func TestOnlyWrittenRowsAreProgress(t *testing.T) {
	t.Parallel()
	conn := openRaw(t, filepath.Join(t.TempDir(), "seed.db"))
	told := &recorder{}
	stop, err := reportRows(t.Context(), conn, told, func() {})
	require.NoError(t, err)
	const numbers = `WITH RECURSIVE c(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM c WHERE i < 1000) SELECT `
	for _, tc := range []struct {
		sql  string
		want int64
	}{
		{`CREATE TABLE a (i INTEGER) STRICT`, 0},
		{`INSERT INTO a ` + numbers + `i FROM c`, 1000},
		{`INSERT INTO a ` + numbers + `COUNT(*) FROM c`, 1},
		{`UPDATE a SET i = i + 1`, 1001},
		{`UPDATE a SET i = 0 WHERE i < 0`, 0},
		{`CREATE INDEX a_i ON a(i)`, 0},
		{`DELETE FROM a`, 1001},
	} {
		before := told.advances.Load()
		_, err = conn.ExecContext(t.Context(), tc.sql)
		require.NoError(t, err)
		require.Equal(t, tc.want, told.advances.Load()-before, tc.sql)
	}
	stop()
	before := told.advances.Load()
	_, err = conn.ExecContext(t.Context(), `INSERT INTO a VALUES (1)`)
	require.NoError(t, err)
	require.Equal(t, before, told.advances.Load(), "the hook outlived the migration")
}

// An index that stays as it is, is a read that hangs.
func TestOnlyAGrowingLogIndexIsProgress(t *testing.T) {
	t.Parallel()
	index := filepath.Join(t.TempDir(), "seed.db-shm")
	synctest.Test(t, func(t *testing.T) {
		told := &recorder{}
		read := make(chan error, 1)
		defer func() { read <- nil }()
		go func() { _ = followLogRead(read, index, 1<<30, time.Hour, told) }()
		for _, tc := range []struct{ size, want int }{{0, 0}, {32768, 1}, {32768, 1}, {65536, 2}, {3, 2}, {32768, 3}} {
			require.NoError(t, os.WriteFile(index, make([]byte, tc.size), 0o600))
			time.Sleep(10 * time.Second)
			synctest.Wait()
			require.EqualValues(t, tc.want, told.advances.Load(), "at %d bytes", tc.size)
		}
	})
}

func TestReadingALargeLogIsAStep(t *testing.T) {
	t.Parallel()
	db, told := openWithProgress(t, crashedWithLargeLog(t))
	closeFully(t, db)
	require.Equal(t, []string{"reading the database's log after an unclean stop"}, told.steps)
}

// Progress ends where the reading does: the sign of life that an update looks
// at stands still, and the step is undone like any other that hangs.
func TestAReadThatStallsHalfwayShowsNoLife(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	index := filepath.Join(dir, "seed.db-shm")
	synctest.Test(t, func(t *testing.T) {
		lock, err := instance.Acquire(dir)
		require.NoError(t, err)
		defer func() { _ = lock.Release() }()
		require.NoError(t, lock.SetStarting("reading"))
		read := make(chan error, 1)
		defer func() { read <- nil }()
		go func() { _ = followLogRead(read, index, 1<<30, time.Hour, lock) }()
		beat := func() int64 {
			time.Sleep(time.Minute)
			synctest.Wait()
			info, _, probeErr := instance.Probe(dir)
			require.NoError(t, probeErr)
			return info.Starting.Beat
		}
		last := beat()
		for half := 1; half <= 5; half++ {
			require.NoError(t, os.WriteFile(index, make([]byte, half*32768), 0o600))
			now := beat()
			require.Greater(t, now, last, "it reads")
			last = now
		}
		require.Equal(t, last, beat(), "it has stalled")
	})
}

func TestOnlyALineWithAReasonStopsTheReports(t *testing.T) {
	t.Parallel()
	for text, want := range map[string]bool{
		"-- +goose Up\n-- unreported: 2 s with 30 million rows\nDELETE FROM a;": true,
		"-- +goose Up\n-- unreported: \nDELETE FROM a;":                         false,
		"-- +goose Up\nDELETE FROM a;":                                          false,
		"-- +goose Up\nDELETE FROM a;\n-- +goose Down\n-- unreported: 2 s":      false,
	} {
		require.Equal(t, want, unreported.MatchString(upHalf(text)), text)
	}
}

type syncedFile struct {
	unsynced, most, syncs int
}

func (f *syncedFile) Write(b []byte) (int, error) {
	f.unsynced += len(b)
	f.most = max(f.most, f.unsynced)
	return len(b), nil
}

func (f *syncedFile) Sync() error {
	f.unsynced = 0
	f.syncs++
	return nil
}

func TestALargeFileReachesTheDiskAPartAtATime(t *testing.T) {
	t.Parallel()
	file, told := &syncedFile{}, &recorder{}
	w := &reportWrites{file: file, p: told}
	const writes = 200
	for range writes {
		_, err := w.Write(make([]byte, megabyte))
		require.NoError(t, err)
	}
	require.Equal(t, syncedAtOnce, file.most)
	require.Equal(t, writes*megabyte/syncedAtOnce, file.syncs)
	require.Equal(t, int64(writes+file.syncs), told.advances.Load())
}
