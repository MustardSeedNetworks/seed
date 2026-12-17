package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

func TestEnsureConfigDirCreatesNestedDirectories(t *testing.T) {
	tmpDir := t.TempDir()
	nestedPath := filepath.Join(tmpDir, "a", "b", "c", "config.json")

	err := ensureConfigDir(nestedPath)
	if err != nil {
		t.Fatalf("ensureConfigDir failed: %v", err)
	}

	// Verify parent directory was created
	parentDir := filepath.Dir(nestedPath)
	if _, statErr := os.Stat(parentDir); statErr != nil {
		t.Errorf("Parent directory should be created: %v", statErr)
	}
}

func TestEnsureConfigDirWithExistingParent(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.json")

	// Should not error for existing directory
	err := ensureConfigDir(configPath)
	if err != nil {
		t.Errorf("ensureConfigDir should not error for existing directory: %v", err)
	}
}

func TestEnsureConfigDirCurrentDirectory(t *testing.T) {
	// Test with just a filename (current directory)
	err := ensureConfigDir("config.json")
	if err != nil {
		t.Errorf("ensureConfigDir should not error for current directory: %v", err)
	}
}

func TestEnsureConfigDirDotPath(t *testing.T) {
	err := ensureConfigDir("./config.json")
	if err != nil {
		t.Errorf("ensureConfigDir should not error for dot path: %v", err)
	}
}

func TestCheckConfigWarningsAllMissing(t *testing.T) {
	cfg := &config.Config{
		Interface: config.InterfaceConfig{
			Default: "",
		},
	}

	warnings := checkConfigWarnings(cfg)

	if len(warnings) != 1 {
		t.Errorf("Expected 1 warning, got %d: %v", len(warnings), warnings)
	}
}

func TestCheckConfigWarningsNoneMissing(t *testing.T) {
	cfg := &config.Config{
		Interface: config.InterfaceConfig{
			Default: "eth0",
		},
	}

	warnings := checkConfigWarnings(cfg)

	// Should have 0 warnings
	if len(warnings) != 0 {
		t.Errorf("Expected 0 warnings, got %d: %v", len(warnings), warnings)
	}
}

func TestRedactSecretsComprehensive(t *testing.T) {
	cfg := &config.Config{
		Version: 1,
		Server: config.ServerConfig{
			Port: 8443,
		},
		Auth: config.AuthConfig{
			DefaultUsername:     "admin",
			DefaultPasswordHash: "secret-hash",
		},
		Security: config.SecurityConfig{
			VulnerabilityScanning: config.VulnerabilityScanConfig{
				NVDAPIKey: "api-key-12345",
			},
		},
	}

	redacted := redactSecrets(cfg)

	// Check auth secrets are redacted
	if redacted.Auth.DefaultPasswordHash != GetRedactedValue() {
		t.Errorf("Password hash should be redacted: got %q", redacted.Auth.DefaultPasswordHash)
	}

	// Check security secrets are redacted
	if redacted.Security.VulnerabilityScanning.NVDAPIKey != GetRedactedValue() {
		t.Errorf("NVD API key should be redacted: got %q", redacted.Security.VulnerabilityScanning.NVDAPIKey)
	}

	// Check non-sensitive fields are preserved
	if redacted.Version != 1 {
		t.Errorf("Version should be preserved: got %d", redacted.Version)
	}
	if redacted.Server.Port != 8443 {
		t.Errorf("Port should be preserved: got %d", redacted.Server.Port)
	}
	if redacted.Auth.DefaultUsername != "admin" {
		t.Errorf("Username should be preserved: got %q", redacted.Auth.DefaultUsername)
	}

	// Check original is not modified
	if cfg.Auth.DefaultPasswordHash == GetRedactedValue() {
		t.Error("Original config should not be modified")
	}
}

func TestDistroParsingEdgeCases(t *testing.T) {
	tests := []struct {
		name       string
		content    string
		wantID     string
		wantFamily string
	}{
		{
			name:       "empty content",
			content:    "",
			wantID:     "",
			wantFamily: "",
		},
		{
			name:       "only whitespace",
			content:    "   \n\t\n  ",
			wantID:     "",
			wantFamily: "",
		},
		{
			name:       "no ID_LIKE uses ID for family",
			content:    "ID=customdistro\nNAME=\"Custom Distro\"",
			wantID:     "customdistro",
			wantFamily: "customdistro",
		},
		{
			name:       "has ID_LIKE",
			content:    "ID=mint\nID_LIKE=ubuntu\nNAME=\"Linux Mint\"",
			wantID:     "mint",
			wantFamily: "ubuntu",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			distro := parseOSRelease(tc.content)

			if distro.ID != tc.wantID {
				t.Errorf("ID: got %q, want %q", distro.ID, tc.wantID)
			}
			if distro.Family != tc.wantFamily {
				t.Errorf("Family: got %q, want %q", distro.Family, tc.wantFamily)
			}
		})
	}
}

func TestModeStringAllValues(t *testing.T) {
	// paths.Mode constant values:
	// ModeAuto = 0, ModeUser = 1, ModeSystem = 2
	tests := []struct {
		name     string
		input    paths.Mode
		expected string
	}{
		{"auto", paths.ModeAuto, "auto"},
		{"user", paths.ModeUser, "user"},
		{"system", paths.ModeSystem, "system"},
		{"unknown", paths.Mode(999), "unknown"},
		{"negative", paths.Mode(-1), "unknown"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := modeString(tc.input)

			if result != tc.expected {
				t.Errorf("modeString(%d): got %q, want %q", tc.input, result, tc.expected)
			}
		})
	}
}
