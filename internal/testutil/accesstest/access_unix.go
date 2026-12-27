//go:build !windows

package accesstest

import (
	"io/fs"
	"os"
	"testing"
)

const (
	nobody    fs.FileMode = 0
	readOnly  fs.FileMode = 0o500
	everybody fs.FileMode = 0o777
)

func set(tb testing.TB, path string, mode fs.FileMode) func() {
	tb.Helper()
	if os.Geteuid() == 0 && mode != everybody {
		tb.Skip("root is not held by a file's mode")
	}
	info, err := os.Stat(path)
	if err != nil {
		tb.Fatal(err)
	}
	if err = os.Chmod(path, mode); err != nil {
		tb.Fatal(err)
	}
	restore := func() {
		if chmodErr := os.Chmod(path, info.Mode().Perm()); chmodErr != nil {
			tb.Errorf("give the access back: %v", chmodErr)
		}
	}
	tb.Cleanup(restore)
	return restore
}
