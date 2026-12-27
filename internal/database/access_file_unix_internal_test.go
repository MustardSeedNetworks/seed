// SPDX-License-Identifier: BUSL-1.1

//go:build unix

package database

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func heldFixture(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.db")
	require.NoError(t, os.WriteFile(path, []byte("one"), 0o600))
	return path
}

// TestHoldDatabaseJudgesTheOpenedFile: a second name could be another account's
// way to a file of root's, and a pipe would never answer.
func TestHoldDatabaseJudgesTheOpenedFile(t *testing.T) {
	t.Parallel()
	path := heldFixture(t)
	require.NoError(t, os.Link(path, path+".second"))
	_, err := holdDatabase(path)
	require.ErrorIs(t, err, ErrLinkedDatabase)

	require.NoError(t, os.Remove(path+".second"))
	require.NoError(t, syscall.Mkfifo(path+"-wal", 0o600))
	_, err = holdDatabase(path)
	require.ErrorIs(t, err, ErrLinkedDatabase)
}

// TestRecheckFindsAReplacedFile: the name leads elsewhere, or a link lies where
// SQLite would write, once the file has been judged.
func TestRecheckFindsAReplacedFile(t *testing.T) {
	t.Parallel()
	path := heldFixture(t)
	held, err := holdDatabase(path)
	require.NoError(t, err)
	defer held.close()
	require.NoError(t, held.recheck())

	require.NoError(t, os.Symlink("/nowhere", path+"-wal"))
	require.ErrorIs(t, held.recheck(), ErrLinkedDatabase)
	require.NoError(t, os.Remove(path+"-wal"))

	require.NoError(t, os.Rename(path, path+".judged"))
	require.NoError(t, os.WriteFile(path, []byte("two"), 0o600))
	require.ErrorIs(t, held.recheck(), ErrLinkedDatabase)
}

// TestNothingWaitsForAPipe: SQLite would, until somebody writes to it.
func TestNothingWaitsForAPipe(t *testing.T) {
	t.Parallel()
	for name, open := range map[string]func(path string) error{
		"open":         func(path string) error { _, err := Open(path); return err },
		"open as is":   func(path string) error { _, err := OpenAsIs(path); return err },
		"refuse newer": func(path string) error { return RefuseNewer(t.Context(), path) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "seed.db")
			require.NoError(t, syscall.Mkfifo(path, 0o600))
			ended := make(chan error, 1)
			go func() { ended <- open(path) }()
			select {
			case err := <-ended:
				require.ErrorContains(t, err, "is not a regular file")
			case <-time.After(10 * time.Second):
				t.Fatal("it waits for the pipe")
			}
		})
	}
}

// TestWorkingDirIsTheCallersAlone: nobody else may be able to swap what is in it.
func TestWorkingDirIsTheCallersAlone(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, os.Chmod(dir, 0o770))
	_, err := newWorkingDir(dir)
	require.ErrorContains(t, err, "can be written by another account")
	require.Error(t, RemoveWorkingCopies(dir))

	require.NoError(t, os.Chmod(dir, 0o700))
	work, err := newWorkingDir(dir)
	require.NoError(t, err)
	info, err := os.Stat(work.path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	require.NoError(t, RemoveWorkingCopies(dir))
	require.NoDirExists(t, work.path)
	work.remove()
}
