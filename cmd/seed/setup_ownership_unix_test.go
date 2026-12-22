//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

const testServiceUID = 12345

// serviceOwnedDir is a directory of another account's, as /etc/seed and
// /var/lib/seed are the service account's on a package install.
func serviceOwnedDir(t *testing.T) string {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("needs root to own a directory as another account")
	}
	dir := t.TempDir()
	if err := os.Chown(dir, testServiceUID, testServiceUID); err != nil {
		t.Fatal(err)
	}
	return dir
}

func requireOwner(t *testing.T, path string, uid uint32) {
	t.Helper()
	st, err := ownerOf(os.Lstat(path))
	if err != nil {
		t.Fatal(err)
	}
	if st.Uid != uid {
		t.Errorf("%s belongs to uid %d, want %d", path, st.Uid, uid)
	}
}

// Everything root's setup leaves behind has to be the service account's, or
// the daemon cannot take its lock, read its config or write its database.
func TestSetupHeadlessAsRootLeavesFilesToTheServiceAccount(t *testing.T) {
	install := serviceOwnedDir(t)
	configPath := filepath.Join(install, "etc", "seed.json")
	dataDir := filepath.Join(install, "state", "data")
	if _, err := setupHeadless(t.Context(), configPath, filepath.Join(dataDir, "seed.db"), "admin", false,
		setupcode.UpdatesOn, strings.NewReader(headlessPassphrase)); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		filepath.Dir(configPath), configPath, filepath.Join(filepath.Dir(configPath), instance.LockFileName),
		filepath.Dir(dataDir), dataDir, filepath.Join(dataDir, "update.json"),
	} {
		requireOwner(t, path, testServiceUID)
	}
}

// Reset replaces the config the same way, so it owes the daemon the same owner.
func TestSaveOwnedConfigAsRootLeavesItToTheServiceAccount(t *testing.T) {
	configPath := filepath.Join(serviceOwnedDir(t), "seed.json")
	if err := saveOwnedConfig(config.DefaultConfig(), configPath); err != nil {
		t.Fatal(err)
	}
	requireOwner(t, configPath, testServiceUID)
}

func TestGiveDirOwnerLeavesLinksAlone(t *testing.T) {
	dir := serviceOwnedDir(t)
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	soft, hard := filepath.Join(dir, "soft"), filepath.Join(dir, "hard")
	if err := os.Symlink(outside, soft); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, hard); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{soft, hard} {
		if err := giveDirOwner(link); err != nil {
			t.Errorf("%s: %v", link, err)
		}
	}
	requireOwner(t, outside, 0)
}

func TestEnsureOwnedDirRefusesADanglingLink(t *testing.T) {
	install := t.TempDir()
	dir := filepath.Join(install, "data")
	if err := os.Symlink(filepath.Join(install, "elsewhere"), dir); err != nil {
		t.Fatal(err)
	}
	if err := ensureOwnedDir(dir); err == nil {
		t.Error("created a data directory through a dangling link")
	}
}
