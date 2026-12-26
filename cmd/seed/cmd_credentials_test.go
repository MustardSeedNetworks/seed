package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestInitCredentialsCmd(t *testing.T) {
	state := newCLIState()
	initCredentialsCmd(state)

	// Find the credentials command
	var credentialsCmd *cobra.Command
	for _, cmd := range state.rootCmd.Commands() {
		if cmd.Use == "credentials" {
			credentialsCmd = cmd
			break
		}
	}

	if credentialsCmd == nil {
		t.Fatal("credentials command not found")
	}

	// Verify command properties
	if credentialsCmd.Short == "" {
		t.Error("credentials command should have a Short description")
	}
	if credentialsCmd.Long == "" {
		t.Error("credentials command should have a Long description")
	}
}

func TestCredentialsCmdHasJSONFlag(t *testing.T) {
	state := newCLIState()
	initCredentialsCmd(state)

	// Find the credentials command
	var credentialsCmd *cobra.Command
	for _, cmd := range state.rootCmd.Commands() {
		if cmd.Use == "credentials" {
			credentialsCmd = cmd
			break
		}
	}

	if credentialsCmd == nil {
		t.Fatal("credentials command not found")
	}

	// Check for --json flag
	jsonFlag := credentialsCmd.Flags().Lookup("json")
	if jsonFlag == nil {
		t.Error("credentials command should have --json flag")
	}
	if jsonFlag != nil && jsonFlag.DefValue != "false" {
		t.Error("--json flag should default to false")
	}
}

func TestCredentialsCmdHasRunFunction(t *testing.T) {
	state := newCLIState()
	initCredentialsCmd(state)

	// Find the credentials command
	var credentialsCmd *cobra.Command
	for _, cmd := range state.rootCmd.Commands() {
		if cmd.Use == "credentials" {
			credentialsCmd = cmd
			break
		}
	}

	if credentialsCmd == nil {
		t.Fatal("credentials command not found")
	}

	if credentialsCmd.Run == nil {
		t.Error("credentials command should have a Run function")
	}
}

func TestCredentialsCommandLongDescriptionContent(t *testing.T) {
	state := newCLIState()
	initCredentialsCmd(state)

	// Find the credentials command
	var credentialsCmd *cobra.Command
	for _, cmd := range state.rootCmd.Commands() {
		if cmd.Use == "credentials" {
			credentialsCmd = cmd
			break
		}
	}

	if credentialsCmd == nil {
		t.Fatal("credentials command not found")
	}

	// Check that long description mentions key features
	expectedContent := []string{
		"setup",
		"password",
		"JSON",
	}

	for _, content := range expectedContent {
		if !containsSubstring(credentialsCmd.Long, content) {
			t.Errorf("credentials Long description should mention %q", content)
		}
	}
}

// The status names the config it read and never writes: a missing config is
// an unclaimed install, reported without creating its directory.
func TestReadCredentialsStatus(t *testing.T) {
	dir := t.TempDir()
	claimed := filepath.Join(dir, "claimed", "seed.json")
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultUsername = "netops"
	cfg.Auth.DefaultPasswordHash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA"
	if err := os.MkdirAll(filepath.Dir(claimed), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := cfg.Save(claimed); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "absent", "seed.json")

	tests := []struct {
		name       string
		path       string
		needsSetup bool
		username   string
		trigger    string
	}{
		{"claimed", claimed, false, "netops", filepath.FromSlash("/var/lib/seed/recovery/recover")},
		{"no config", missing, true, "admin", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := readCredentialsStatus(tt.path, "/var/lib/seed")
			if err != nil {
				t.Fatal(err)
			}
			if got.NeedsSetup != tt.needsSetup || got.Username != tt.username || got.Config != tt.path ||
				got.RecoveryTrigger != tt.trigger {
				t.Errorf("status = %+v, want needsSetup %v username %q config %q trigger %q",
					got, tt.needsSetup, tt.username, tt.path, tt.trigger)
			}
		})
	}
	if _, err := os.Stat(filepath.Dir(missing)); !os.IsNotExist(err) {
		t.Errorf("credentials created %s: %v", filepath.Dir(missing), err)
	}
}

func TestCredentialsCmdFlagTypes(t *testing.T) {
	state := newCLIState()
	initCredentialsCmd(state)

	// Find the credentials command
	var credentialsCmd *cobra.Command
	for _, cmd := range state.rootCmd.Commands() {
		if cmd.Use == "credentials" {
			credentialsCmd = cmd
			break
		}
	}

	if credentialsCmd == nil {
		t.Fatal("credentials command not found")
	}

	// Test that the json flag is a boolean
	jsonFlag := credentialsCmd.Flags().Lookup("json")
	if jsonFlag == nil {
		t.Fatal("--json flag not found")
	}

	// Verify it's a bool flag by checking the type
	if jsonFlag.Value.Type() != "bool" {
		t.Errorf("--json flag should be bool type, got %s", jsonFlag.Value.Type())
	}
}
