package database

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

// bloatedDatabase is a database most of whose pages are free, with rows that
// are still in its write-ahead log.
func bloatedDatabase(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.db")
	db, err := Open(path)
	require.NoError(t, err)
	for _, stmt := range []string{
		`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i+1 FROM n WHERE i < 500)
			INSERT INTO audit_log (action, resource_id, timestamp)
			SELECT 'login', hex(randomblob(4000)), '2026-01-01T00:00:00Z' FROM n`,
		`DELETE FROM audit_log WHERE id > 3`,
	} {
		_, err = db.Exec(t.Context(), stmt)
		require.NoError(t, err)
	}
	require.NoError(t, db.Close())
	return path
}

func TestCompactGivesFreePagesBack(t *testing.T) {
	t.Parallel()
	path := bloatedDatabase(t)
	require.NoError(t, os.WriteFile(path+compactMark, []byte("left by an interrupted run"), dbFileMode))

	got, err := Compact(t.Context(), path)
	require.NoError(t, err)
	require.Less(t, got.After, got.Before/2)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, got.After, info.Size())
	if runtime.GOOS != "windows" {
		require.Equal(t, fs.FileMode(dbFileMode), info.Mode().Perm())
	}
	require.NoFileExists(t, path+compactMark)

	db, err := Open(path)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var rows int
	require.NoError(t, db.QueryRow(t.Context(), `SELECT COUNT(*) FROM audit_log`).Scan(&rows))
	require.Equal(t, 3, rows)
}

func TestCompactLeavesTheDatabaseAloneWhenItCannotFinish(t *testing.T) {
	t.Parallel()
	path := bloatedDatabase(t)
	before, err := os.ReadFile(path)
	require.NoError(t, err)

	_, err = compactWith(t.Context(), path, func(string) (uint64, error) { return diskReserve, nil })
	var space *CompactSpaceError
	require.ErrorAs(t, err, &space)
	require.Greater(t, space.Need, space.Free)

	unreadable := errors.New("no such device")
	_, err = compactWith(t.Context(), path, func(string) (uint64, error) { return 0, unreadable })
	require.ErrorIs(t, err, unreadable)

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, before, after)
	require.NoFileExists(t, path+compactMark)
}

func TestCompactNeedsADatabase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seed.db")
	_, err := Compact(t.Context(), path)
	require.ErrorIs(t, err, ErrNoDatabase)
	require.NoFileExists(t, path)
}
