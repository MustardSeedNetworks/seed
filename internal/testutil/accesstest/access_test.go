package accesstest_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/testutil/accesstest"
)

func TestAccessGoesAndComesBack(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	write := func(path string) error { return os.WriteFile(path, []byte("x"), 0o600) }
	if err := write(file); err != nil {
		t.Fatal(err)
	}

	restore := accesstest.Nobody(t, file)
	if _, err := os.ReadFile(file); !os.IsPermission(err) {
		t.Errorf("read a file that nobody may open: %v", err)
	}
	restore()
	if _, err := os.ReadFile(file); err != nil {
		t.Errorf("read it afterwards: %v", err)
	}

	restore = accesstest.ReadOnly(t, dir)
	if err := write(filepath.Join(dir, "new")); !os.IsPermission(err) {
		t.Errorf("new file in a read-only directory: %v", err)
	}
	if _, err := os.ReadFile(file); err != nil {
		t.Errorf("read in a read-only directory: %v", err)
	}
	restore()
	if err := write(filepath.Join(dir, "new")); err != nil {
		t.Errorf("new file afterwards: %v", err)
	}
}
