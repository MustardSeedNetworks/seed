package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// crashedIn is a database in dir as a killed Seed leaves it: the user late is
// only in its log.
func crashedIn(t *testing.T, dir string) string {
	t.Helper()
	live := filepath.Join(t.TempDir(), "seed.db")
	db, err := Open(live)
	require.NoError(t, err)
	_, err = db.Exec(t.Context(), `INSERT INTO users (username, password_hash, role, created_at, updated_at)
		VALUES ('late', 'hash', 'admin', 't0', 't0')`)
	require.NoError(t, err)
	path := filepath.Join(dir, "seed.db")
	for _, suffix := range []string{"", "-wal"} {
		data, readErr := os.ReadFile(live + suffix)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(path+suffix, data, 0o600))
	}
	require.NoError(t, db.Close())
	return path
}

// Writing a log back can need as much room again as the database has, which an
// undo that has just filled the disk with copies cannot count on.
func TestAccessChangesKeepALogThatWasThere(t *testing.T) {
	t.Parallel()
	path := crashedIn(t, t.TempDir())
	stored, err := os.ReadFile(path)
	require.NoError(t, err)
	logged, err := os.ReadFile(path + "-wal")
	require.NoError(t, err)

	current := crashedIn(t, t.TempDir())
	run := openRaw(t, current)
	_, err = run.ExecContext(t.Context(),
		`INSERT INTO audit_log (action, user, timestamp) VALUES ('later', 'late', 't9')`)
	require.NoError(t, err)
	require.NoError(t, run.Close())
	added, err := CarryAuditLog(t.Context(), path, current, t.TempDir())
	require.NoError(t, err)
	require.Positive(t, added)
	_, err = KeepAccess(t.Context(), path, nil, KeepAccessOptions{Actor: "test"})
	require.NoError(t, err)

	after, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, stored, after, "the log was written back")
	changed, err := os.ReadFile(path + "-wal")
	require.NoError(t, err)
	require.NotEqual(t, logged, changed)
	require.NoFileExists(t, path+"-shm")

	conn := openRaw(t, path)
	require.Equal(t, 1, scalar[int](t, conn, "SELECT count(*) FROM users WHERE username = 'late'"))
	require.Equal(t, 1, scalar[int](t, conn, "SELECT count(*) FROM audit_log WHERE action = 'later'"))
	require.Equal(t, 1, scalar[int](t, conn, "SELECT count(*) FROM audit_log WHERE action = 'access.current_kept'"))
}

// Without one the change is in the main file, which a caller may move alone.
func TestAccessChangesLeaveNoLogOfTheirOwn(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seed.db")
	db, err := Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())
	_, err = KeepAccess(t.Context(), path, nil, KeepAccessOptions{Actor: "test"})
	require.NoError(t, err)
	require.Equal(t, []string{"seed.db"}, names(t, filepath.Dir(path)))
}

// The updater's own folder needs no second copy of the database it replaced; a
// database that others can change does.
func TestADatabaseInTheWorkDirIsReadInPlace(t *testing.T) {
	t.Parallel()
	workDir := t.TempDir()
	require.NoError(t, os.Chmod(workDir, 0o700))
	replaced := filepath.Join(workDir, "replaced")
	require.NoError(t, os.Mkdir(replaced, 0o700))
	for name, tc := range map[string]struct {
		path    string
		inPlace bool
	}{
		"replaced": {crashedIn(t, replaced), true},
		"live":     {crashedIn(t, t.TempDir()), false},
	} {
		source, err := readableDatabase(tc.path, workDir)
		require.NoError(t, err, name)
		require.Equal(t, tc.inPlace, source.path == tc.path, "%s is read at %s", name, source.path)
		conn, err := sql.Open("sqlite", source.dsn)
		require.NoError(t, err)
		require.Equal(t, 1, scalar[int](t, conn, "SELECT count(*) FROM users WHERE username = 'late'"), name)
		require.NoError(t, conn.Close())
		source.close()
		source.cleanup()
		require.Equal(t, []string{"seed.db", "seed.db-wal"}, names(t, filepath.Dir(tc.path)), name)
	}
	require.Equal(t, []string{"replaced"}, names(t, workDir))
}

func TestNoRoomErrorSaysHowMuchToFree(t *testing.T) {
	t.Parallel()
	err := &NoRoomError{Dir: "/data", need: 100*megabyte + 1, free: 40*megabyte + 5}
	require.EqualError(t, err, "a copy of the database to read needs 101 MB free in /data, "+
		"and 40 MB is free: free at least 61 MB more")
}

func names(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var list []string
	for _, entry := range entries {
		list = append(list, entry.Name())
	}
	return list
}
