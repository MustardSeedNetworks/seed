//go:build !windows

package paths_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// The service's config is present when it exists, and also when this user
// may not read it: an operator's shell on an installed host must still be sent
// to the service's config.
func TestConfigPresent(t *testing.T) {
	dir := t.TempDir()
	present := filepath.Join(dir, "seed.json")
	if err := os.WriteFile(present, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "seed.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"absent", filepath.Join(dir, "absent.json"), false},
		{"present", present, true},
		{"unreadable to this user", filepath.Join(locked, "seed.json"), os.Getuid() != 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.name == "unreadable to this user" && os.Getuid() == 0 {
				t.Skip("root reads through permissions")
			}
			if got := paths.ExportConfigPresent(tt.path); got != tt.want {
				t.Errorf("configPresent(%s) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}

// A shell on a host with the service installed resolves the service's paths,
// whoever runs it: the seed account outside systemd, or an operator. Before,
// a non-root shell resolved its own ~/.config/seed, found no config there and
// reported an unclaimed install while the daemon had its admin (the cause of
// seed#4147, here in the config path rather than the license file).
func TestResolve_ModeAuto_FollowsTheInstall(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root always resolves the system layout")
	}
	t.Setenv("NOTIFY_SOCKET", "")
	t.Setenv("INVOCATION_ID", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}

	wantMode, wantConfig := paths.ModeUser, filepath.Join(home, ".config", "seed", "seed.json")
	if paths.ExportConfigPresent(paths.SystemConfigFile) {
		wantMode, wantConfig = paths.ModeSystem, paths.SystemConfigFile
	}
	got := paths.Resolve(paths.ModeAuto)
	if got.Mode != wantMode || got.ConfigFile != wantConfig {
		t.Errorf("mode %v config %q, want %v %q", got.Mode, got.ConfigFile, wantMode, wantConfig)
	}
}
