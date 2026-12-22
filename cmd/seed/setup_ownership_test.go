package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"
)

// An archive install where seed serve has never run has no data directory.
// Setup creates it, private, and saves the update choice in it (seed#4389).
func TestSetupHeadlessCreatesTheDataDirectory(t *testing.T) {
	install := t.TempDir()
	// What unpacking under a 002 umask leaves behind.
	if err := os.Chmod(install, 0o775); err != nil {
		t.Fatal(err)
	}
	dataDir := filepath.Join(install, "state", "data")

	if _, err := setupHeadless(t.Context(), filepath.Join(install, "etc", "seed.json"),
		filepath.Join(dataDir, "seed.db"), "admin", false, setupcode.UpdatesOff,
		strings.NewReader(headlessPassphrase)); err != nil {
		t.Fatalf("setupHeadless: %v", err)
	}

	if got, err := update.LoadSettings(dataDir); err != nil || got.Mode != update.ModeOff {
		t.Errorf("saved %+v (%v), want updates off", got, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	for _, dir := range []string{filepath.Join(install, "etc"), filepath.Dir(dataDir), dataDir} {
		info, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != ownedDirMode {
			t.Errorf("%s is %o, want %o", dir, info.Mode().Perm(), ownedDirMode)
		}
	}
}

func TestEnsureOwnedDirLeavesAnExistingDirectoryAlone(t *testing.T) {
	dir := t.TempDir()
	before, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = ensureOwnedDir(dir); err != nil {
		t.Fatal(err)
	}
	// A config named without a directory lives in the current one.
	if err = ensureOwnedDir("."); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if after.Mode() != before.Mode() {
		t.Errorf("mode changed from %v to %v", before.Mode(), after.Mode())
	}
}
