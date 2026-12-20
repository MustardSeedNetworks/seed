package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/auth"
)

// The installer verbs pass their flags to roots and turn its result into the
// exit-code contract the packages key on.
func TestSetupInstallerVerbsExitCodes(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		code int
	}{
		{"link help", []string{"setup", "link", "-h"}, setupcode.ExitOK},
		{"link stray argument", []string{"setup", "link", "now"}, setupcode.ExitUsage},
		{"link unknown flag", []string{"setup", "link", "--config", "x"}, setupcode.ExitUsage},
		{"reset help", []string{"setup", "reset", "--help"}, setupcode.ExitOK},
		{"reset stray argument", []string{"setup", "reset", "now"}, setupcode.ExitUsage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			if code := runCLI(tc.args, &out, &errOut); code != tc.code {
				t.Fatalf("exit %d (%s); want %d", code, errOut.String(), tc.code)
			}
		})
	}
}

func TestSetupCompleteReadsTheClaimFromTheConfig(t *testing.T) {
	// Anything but the placeholder is a claim; the hash is never verified here.
	const hash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdA$aGFzaA"
	for _, tc := range []struct {
		name    string
		config  string // "" writes no file
		claimed bool
	}{
		{"no config yet", "", false},
		{"no admin hash", `{"version": 1}`, false},
		{"setup pending", `{"version": 1, "auth": {"default_password_hash": "` + auth.SetupModePlaceholder + `"}}`, false},
		{"claimed", `{"version": 1, "auth": {"default_password_hash": "` + hash + `"}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "seed.json")
			if tc.config != "" {
				if err := os.WriteFile(path, []byte(tc.config), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			claimed, err := setupComplete(path)()
			if err != nil {
				t.Fatal(err)
			}
			if claimed != tc.claimed {
				t.Fatalf("claimed = %v; want %v", claimed, tc.claimed)
			}
		})
	}
}

func TestSetupCompleteFailsOnAnUnreadableConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := setupComplete(path)(); err == nil {
		t.Fatal("a config that does not parse read as a setup state")
	}
}
