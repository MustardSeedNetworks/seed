// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/truststore"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// A command of an administrator who names no configuration file works on the one that
// the service's own settings name.
func TestCommandsReadTheConfigTheServiceDoes(t *testing.T) {
	moved := filepath.Join(filepath.Dir(paths.Resolve(paths.ModeSystem).Root), "seed-test-"+filepath.Base(t.TempDir()))
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	for _, dir := range []string{moved, filepath.Join(moved, "data")} {
		if err := securedir.Ensure(dir, securedir.Options{}); err != nil {
			t.Skipf("needs an administrator: %v", err)
		}
	}
	cfg := config.DefaultConfig()
	cfg.Database.Path = filepath.Join(moved, "data", "seed.db")
	content, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(moved, "seed.json")
	if err = securedir.WriteFile(configPath, content, securedir.Options{}); err != nil {
		t.Fatal(err)
	}
	// Setup leaves the first database to the service, and adds the account to one that
	// is there.
	db, err := database.Open(cfg.Database.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	cert, fingerprint := writeFixtureCert(t)
	moveService(t, configPathEnv+"="+configPath, certFileEnv+"="+cert, keyFileEnv+"="+filepath.Join(moved, "site.key"))
	for _, name := range []string{configPathEnv, httpsPortEnv, certFileEnv, keyFileEnv} {
		t.Setenv(name, "")
	}
	var printed bytes.Buffer
	show := truststore.Flags{PrintFingerprint: true}
	err = installCA(t.Context(), &printed, newCLIState(), show, winservice.InstalledEnvironment)
	if err != nil || strings.TrimSpace(printed.String()) != fingerprint {
		t.Errorf("install-ca printed %q (%v), want the served certificate's %s", &printed, err, fingerprint)
	}
	for _, name := range []string{configPathEnv, certFileEnv, keyFileEnv} {
		t.Setenv(name, "") // setup finds them on its own, as another process would
	}

	var out, errOut bytes.Buffer
	if code := runCLI([]string{"setup", "--generate-password", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("setup ended with %d: %s", code, &errOut)
	}
	if db, err = database.Open(cfg.Database.Path); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if _, err = db.GetUser(t.Context(), config.DefaultAdminUsername); err != nil {
		t.Errorf("the service's database %s has no account: %v", cfg.Database.Path, err)
		logDatabases(t, moved, paths.Resolve(paths.ModeSystem).Root, paths.Resolve(paths.ModeUser).DataDir)
	}
	if claimed, claimErr := installerSetupCLI().Claimed(); claimErr != nil || !claimed {
		t.Errorf("setup link reads the service as claimed: %v, %v; want true", claimed, claimErr)
	}
}

// logDatabases shows where databases are in the folders of a Seed.
func logDatabases(t *testing.T, folders ...string) {
	t.Helper()
	for _, folder := range folders {
		err := filepath.WalkDir(folder, func(path string, _ fs.DirEntry, err error) error {
			if err == nil && filepath.Base(path) == filepath.Base(paths.DefaultDatabaseFile) {
				t.Logf("a database: %s", path)
			}
			return err
		})
		t.Logf("looked in %s: %v", folder, err)
	}
}

// moveService registers a service whose own settings are env.
func moveService(t *testing.T, env ...string) {
	t.Helper()
	path := `SYSTEM\CurrentControlSet\Services\` + paths.WindowsServiceName
	key, existed, err := registry.CreateKey(registry.LOCAL_MACHINE, path, registry.SET_VALUE)
	if err != nil {
		t.Skipf("needs an administrator: %v", err)
	}
	if existed {
		_ = key.Close()
		t.Skip("Seed is installed here")
	}
	t.Cleanup(func() {
		if deleteErr := registry.DeleteKey(registry.LOCAL_MACHINE, path); deleteErr != nil {
			t.Error(deleteErr)
		}
	})
	err = errors.Join(key.SetStringsValue("Environment", env), key.Close())
	if err != nil {
		t.Fatal(err)
	}
}
