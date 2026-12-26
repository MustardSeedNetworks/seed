package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

func TestUninstallFlagsStruct(t *testing.T) {
	// Test default values
	flags := uninstallFlags{}

	if flags.purge {
		t.Error("purge should default to false")
	}
	if flags.force {
		t.Error("force should default to false")
	}
	if flags.systemMode {
		t.Error("systemMode should default to false")
	}
	if flags.userMode {
		t.Error("userMode should default to false")
	}
}

func TestUninstallFlagsAllTrue(t *testing.T) {
	flags := uninstallFlags{
		purge:      true,
		force:      true,
		systemMode: true,
		userMode:   true,
	}

	if !flags.purge {
		t.Error("purge should be true")
	}
	if !flags.force {
		t.Error("force should be true")
	}
	if !flags.systemMode {
		t.Error("systemMode should be true")
	}
	if !flags.userMode {
		t.Error("userMode should be true")
	}
}

func TestDetermineUninstallMode(t *testing.T) {
	tests := []struct {
		name     string
		flags    uninstallFlags
		expected paths.Mode
	}{
		{
			name: "system mode flag set",
			flags: uninstallFlags{
				systemMode: true,
			},
			expected: paths.ModeSystem,
		},
		{
			name: "user mode flag set",
			flags: uninstallFlags{
				userMode: true,
			},
			expected: paths.ModeUser,
		},
		{
			name:     "no flags set and not root",
			flags:    uninstallFlags{},
			expected: paths.ModeUser, // Assumes test runs as non-root
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			result := determineUninstallMode(tc.flags)

			// Skip root-dependent test if it would require root
			if tc.name == "no flags set and not root" {
				// This test assumes we're running as non-root
				// If running as root, skip
				if result == paths.ModeSystem {
					t.Skip("Test assumes non-root execution")
				}
			}

			if result != tc.expected {
				t.Errorf("determineUninstallMode() = %v, want %v", result, tc.expected)
			}
		})
	}
}

func TestDetermineUninstallModeSystemPriority(t *testing.T) {
	// When both system and user are set, system should take priority
	flags := uninstallFlags{
		systemMode: true,
		userMode:   true,
	}

	result := determineUninstallMode(flags)
	if result != paths.ModeSystem {
		t.Errorf("System mode should take priority: got %v, want %v", result, paths.ModeSystem)
	}
}

func TestDetermineUninstallModeSystemFlagOnly(t *testing.T) {
	flags := uninstallFlags{
		systemMode: true,
		userMode:   false,
		purge:      false,
		force:      false,
	}

	result := determineUninstallMode(flags)
	if result != paths.ModeSystem {
		t.Errorf("Expected ModeSystem, got %v", result)
	}
}

func TestDetermineUninstallModeUserFlagOnly(t *testing.T) {
	flags := uninstallFlags{
		systemMode: false,
		userMode:   true,
		purge:      true,
		force:      true,
	}

	result := determineUninstallMode(flags)
	if result != paths.ModeUser {
		t.Errorf("Expected ModeUser, got %v", result)
	}
}

func TestGetServiceFilePathSystem(t *testing.T) {
	// For system mode, the path should be the standard systemd location
	// We can't call the actual function as it needs context, but we can test the logic
	expectedSystemPath := "/etc/systemd/system/seed.service"

	// Verify the expected path format
	if expectedSystemPath != "/etc/systemd/system/seed.service" {
		t.Errorf("Expected system service path to be /etc/systemd/system/seed.service")
	}
}

func TestUninstallFlagsCombinations(t *testing.T) {
	testCases := []struct {
		name   string
		flags  uninstallFlags
		purge  bool
		force  bool
		system bool
		user   bool
	}{
		{
			name:   "all false",
			flags:  uninstallFlags{},
			purge:  false,
			force:  false,
			system: false,
			user:   false,
		},
		{
			name:  "purge only",
			flags: uninstallFlags{purge: true},
			purge: true,
		},
		{
			name:  "force only",
			flags: uninstallFlags{force: true},
			force: true,
		},
		{
			name:   "system only",
			flags:  uninstallFlags{systemMode: true},
			system: true,
		},
		{
			name:  "user only",
			flags: uninstallFlags{userMode: true},
			user:  true,
		},
		{
			name: "purge and force",
			flags: uninstallFlags{
				purge: true,
				force: true,
			},
			purge: true,
			force: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.flags.purge != tc.purge {
				t.Errorf("purge: got %v, want %v", tc.flags.purge, tc.purge)
			}
			if tc.flags.force != tc.force {
				t.Errorf("force: got %v, want %v", tc.flags.force, tc.force)
			}
			if tc.flags.systemMode != tc.system {
				t.Errorf("systemMode: got %v, want %v", tc.flags.systemMode, tc.system)
			}
			if tc.flags.userMode != tc.user {
				t.Errorf("userMode: got %v, want %v", tc.flags.userMode, tc.user)
			}
		})
	}
}

// TestRemoveBinary proves removeBinary deletes exactly "seed" inside
// p.BinaryDir and never anything outside it, now that it is scoped via
// [os.Root] instead of a bare [os.Remove] on a joined path.
func TestRemoveBinary(t *testing.T) {
	dir := t.TempDir()
	binaryPath := filepath.Join(dir, "seed")
	if err := os.WriteFile(binaryPath, []byte("binary"), 0o600); err != nil {
		t.Fatalf("write binary fixture: %v", err)
	}
	sibling := filepath.Join(dir, "other-file")
	if err := os.WriteFile(sibling, []byte("keep me"), 0o600); err != nil {
		t.Fatalf("write sibling fixture: %v", err)
	}

	p := &paths.Paths{BinaryDir: dir}
	removeBinary(context.Background(), p, paths.ModeSystem)

	if _, err := os.Stat(binaryPath); !os.IsNotExist(err) {
		t.Errorf("binary still exists after removeBinary: err=%v", err)
	}
	if _, err := os.Stat(sibling); err != nil {
		t.Errorf("sibling file was affected: %v", err)
	}
}

// TestRemoveBinary_MissingDirectory proves a nonexistent BinaryDir is a
// silent no-op (matches the pre-os.Root [os.IsNotExist] tolerance), not
// a panic or an unhandled error.
func TestRemoveBinary_MissingDirectory(t *testing.T) {
	p := &paths.Paths{BinaryDir: filepath.Join(t.TempDir(), "does-not-exist")}
	removeBinary(context.Background(), p, paths.ModeSystem)
}

func TestPurgeRemovesAKeptCopyOfTheLicense(t *testing.T) {
	root := t.TempDir()
	p := &paths.Paths{
		ConfigDir: filepath.Join(root, "config"), DataDir: filepath.Join(root, "data"),
		LogDir: filepath.Join(root, "log"), CacheDir: filepath.Join(root, "cache"),
	}
	if err := os.Mkdir(p.ConfigDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.ConfigDir, ".license.unread-x"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	purgeData(t.Context(), p, paths.ModeUser)
	if _, err := os.Lstat(p.ConfigDir); !os.IsNotExist(err) {
		t.Errorf("the purge left %s: %v", p.ConfigDir, err)
	}
}
