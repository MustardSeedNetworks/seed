package main

import (
	"path/filepath"
	"testing"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
)

// A config still holding the old default password's hash loads into setup
// mode, persisted, and "seed" no longer logs in.
func TestRetireLegacyDefault(t *testing.T) {
	legacy, err := fndpw.Hash("seed")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := fndpw.Hash("quokka lantern orbit marmalade thistle")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name        string
		hash        string
		wantRetired bool
	}{
		{"old default is retired", legacy, true},
		{"a real password is kept", kept, false},
		{"an unclaimed install is left alone", auth.SetupModePlaceholder, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "seed.json")
			cfg := config.DefaultConfig()
			cfg.Auth.DefaultPasswordHash = tt.hash
			if saveErr := cfg.Save(path); saveErr != nil {
				t.Fatal(saveErr)
			}
			retired, retireErr := retireLegacyDefault(cfg, func() error { return cfg.Save(path) })
			if retireErr != nil || retired != tt.wantRetired {
				t.Fatalf("retired = %v, err = %v; want %v", retired, retireErr, tt.wantRetired)
			}
			assertRetiredOnDisk(t, path, tt.hash, tt.wantRetired)
		})
	}
}

func assertRetiredOnDisk(t *testing.T, path, original string, retired bool) {
	t.Helper()
	reloaded, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !retired {
		if reloaded.Auth.DefaultPasswordHash != original {
			t.Error("a hash that was not the old default changed")
		}
		return
	}
	if !auth.IsDefaultPasswordHash(reloaded.Auth.DefaultPasswordHash) {
		t.Error("retired config is not in setup mode on disk")
	}
	m := auth.NewManager("test-secret-please-change-it-now!",
		reloaded.Auth.DefaultUsername, reloaded.Auth.DefaultPasswordHash)
	t.Cleanup(m.Stop)
	if m.VerifyPasswordOnly(t.Context(), reloaded.Auth.DefaultUsername, "seed") == nil {
		t.Error(`"seed" still logs in after retirement`)
	}
}

// The service load path retires the old default and persists setup mode.
func TestServiceConfigLoadRetiresLegacyDefault(t *testing.T) {
	legacy, err := fndpw.Hash("seed")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(privateTempDir(t), "seed.json")
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultPasswordHash = legacy
	cfg.Auth.JWTSecret = auth.GenerateJWTSecret()
	if err = cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadAndConfigureConfigForService(path, testDirOptions(t))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !auth.IsDefaultPasswordHash(loaded.Auth.DefaultPasswordHash) {
		t.Error("loaded config is not in setup mode")
	}
	assertRetiredOnDisk(t, path, legacy, true)
}
