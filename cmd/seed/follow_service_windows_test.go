// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// A command of an administrator who names no configuration file works on the one that
// the service's own settings name.
func TestCommandsReadTheConfigTheServiceDoes(t *testing.T) {
	moved := filepath.Join(filepath.Dir(paths.Resolve(paths.ModeSystem).Root), "seed-test-"+filepath.Base(t.TempDir()))
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	if err := securedir.Ensure(moved, securedir.Options{}); err != nil {
		t.Skipf("needs an administrator: %v", err)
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
	moveService(t, configPath)
	t.Setenv(configPathEnv, "")

	var out, errOut bytes.Buffer
	if code := runCLI([]string{"setup", "--generate-password", "--json"}, &out, &errOut); code != 0 {
		t.Fatalf("setup ended with %d: %s", code, &errOut)
	}
	if _, err = os.Stat(cfg.Database.Path); err != nil {
		t.Errorf("no database where the service has it: %v", err)
	}
	if claimed, claimErr := installerSetupCLI().Claimed(); claimErr != nil || !claimed {
		t.Errorf("setup link reads the service as claimed: %v, %v; want true", claimed, claimErr)
	}
}

// moveService registers a service whose own settings name configPath.
func moveService(t *testing.T, configPath string) {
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
	err = errors.Join(key.SetStringsValue("Environment", []string{configPathEnv + "=" + configPath}), key.Close())
	if err != nil {
		t.Fatal(err)
	}
}
