package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestResetFlagsStruct(t *testing.T) {
	// Test default values
	flags := resetFlags{}

	if flags.preserveAuth {
		t.Error("preserveAuth should default to false")
	}
	if flags.backup {
		t.Error("backup should default to false")
	}
	if flags.force {
		t.Error("force should default to false")
	}
}

func TestResetFlagsAllTrue(t *testing.T) {
	flags := resetFlags{
		preserveAuth: true,
		backup:       true,
		force:        true,
	}

	if !flags.preserveAuth {
		t.Error("preserveAuth should be true")
	}
	if !flags.backup {
		t.Error("backup should be true")
	}
	if !flags.force {
		t.Error("force should be true")
	}
}

func TestPreserveExistingCredentials(t *testing.T) {
	existing := &config.Config{Auth: config.AuthConfig{
		DefaultUsername:     "admin",
		DefaultPasswordHash: "existing-hash",
	}}
	fresh := config.AuthConfig{DefaultUsername: "new-user", DefaultPasswordHash: "new-hash"}
	tests := []struct {
		name     string
		existing *config.Config
		flags    resetFlags
		want     config.AuthConfig
	}{
		{"preserve auth", existing, resetFlags{preserveAuth: true}, existing.Auth},
		{"do not preserve auth", existing, resetFlags{}, fresh},
		{"nil existing config", nil, resetFlags{preserveAuth: true}, fresh},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			newCfg := &config.Config{Auth: fresh}
			preserveExistingCredentials(newCfg, tc.existing, tc.flags)
			if newCfg.Auth.DefaultUsername != tc.want.DefaultUsername ||
				newCfg.Auth.DefaultPasswordHash != tc.want.DefaultPasswordHash {
				t.Errorf("auth = %q/%q, want %q/%q",
					newCfg.Auth.DefaultUsername, newCfg.Auth.DefaultPasswordHash,
					tc.want.DefaultUsername, tc.want.DefaultPasswordHash)
			}
		})
	}
}

func TestResetFlagsCombinations(t *testing.T) {
	testCases := []struct {
		name         string
		preserveAuth bool
		backup       bool
		force        bool
	}{
		{"all false", false, false, false},
		{"auth only", true, false, false},
		{"backup only", false, true, false},
		{"force only", false, false, true},
		{"backup and force", false, true, true},
		{"all true", true, true, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			flags := resetFlags{
				preserveAuth: tc.preserveAuth,
				backup:       tc.backup,
				force:        tc.force,
			}

			if flags.preserveAuth != tc.preserveAuth {
				t.Errorf("preserveAuth: got %v, want %v", flags.preserveAuth, tc.preserveAuth)
			}
			if flags.backup != tc.backup {
				t.Errorf("backup: got %v, want %v", flags.backup, tc.backup)
			}
			if flags.force != tc.force {
				t.Errorf("force: got %v, want %v", flags.force, tc.force)
			}
		})
	}
}

func TestResetOnlyGivesUpTheAccountWhenItMay(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.json")
	if cfg, unusable, err := configToReset(path, true); cfg != nil || unusable || err != nil {
		t.Errorf("without a file: %v, unusable %v, %v", cfg, unusable, err)
	}
	if err := os.WriteFile(path, []byte(`{"version": 99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, unusable, err := configToReset(path, false); !unusable || err != nil {
		t.Errorf("a later file: unusable %v, %v", unusable, err)
	}
	if _, _, err := configToReset(path, true); !config.Unusable(err) {
		t.Errorf("a later file whose account is to be kept: %v, want the refusal", err)
	}
	if err := os.WriteFile(path, []byte(`{"version": 2, "server": {"port": 9443}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, unusable, err := configToReset(path, true); err != nil || unusable || cfg.Server.Port != 9443 {
		t.Errorf("a good file: unusable %v, %v", unusable, err)
	}
}
