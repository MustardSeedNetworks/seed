// SPDX-License-Identifier: BUSL-1.1

package license

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// TestNewManagerPicksTheServiceDirOnlyOnAServiceHost pins seed#4147: on a host
// with a service install the state lives in the service's directory, whoever
// runs the command, and a host with no install keeps the caller's own.
func TestNewManagerPicksTheServiceDirOnlyOnAServiceHost(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // os.UserHomeDir on Windows
	userState := filepath.Join(home, ".config", Policy().ConfigSubdir, Policy().LicenseFileName)

	tests := []struct {
		name       string
		service    bool
		wantState  func(serviceDir string) string
		wantAbsent func(serviceDir string) string
	}{
		{
			name:       "service install",
			service:    true,
			wantState:  func(dir string) string { return filepath.Join(dir, Policy().LicenseFileName) },
			wantAbsent: func(string) string { return userState },
		},
		{
			name:       "no service install",
			service:    false,
			wantState:  func(string) string { return userState },
			wantAbsent: func(dir string) string { return filepath.Join(dir, Policy().LicenseFileName) },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_ = os.RemoveAll(filepath.Dir(userState))
			serviceDir := t.TempDir()

			mgr, err := newManager(serviceDir, tc.service)
			if err != nil {
				t.Fatalf("newManager: %v", err)
			}
			if res := mgr.StartTrial(); !res.Success {
				t.Fatalf("StartTrial: %s", res.Message)
			}

			if _, statErr := os.Stat(tc.wantState(serviceDir)); statErr != nil {
				t.Errorf("state not written where expected: %v", statErr)
			}
			if _, statErr := os.Stat(tc.wantAbsent(serviceDir)); !os.IsNotExist(statErr) {
				t.Errorf("state also written to %s (stat err %v)", tc.wantAbsent(serviceDir), statErr)
			}
		})
	}
}

// TestRootUsesTheSystemDirWhateverItsHome pins D-SEED-178: root with no service
// install keeps its license in the system config directory, never under HOME,
// which sudo leaves pointing at the caller's home on macOS and with -E. A
// license store there is owned by another account, and the store refuses it.
func TestRootUsesTheSystemDirWhateverItsHome(t *testing.T) {
	callerHome := t.TempDir()
	t.Setenv("HOME", callerHome)
	t.Setenv("USERPROFILE", callerHome)
	systemDir := paths.Resolve(paths.ModeSystem).ConfigDir

	tests := []struct {
		name       string
		service    bool
		euid       int
		wantDir    string
		wantSystem bool
	}{
		{"root, no service install", false, 0, systemDir, true},
		{"root, service install", true, 0, "/srv/seed/config", true},
		{"user, service install", true, 1000, "/srv/seed/config", true},
		{"user, no service install", false, 1000, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir, system := systemLicenseDir("/srv/seed/config", tc.service, tc.euid)
			if dir != tc.wantDir || system != tc.wantSystem {
				t.Errorf("systemLicenseDir = %q, %v; want %q, %v", dir, system, tc.wantDir, tc.wantSystem)
			}
			if system && strings.HasPrefix(dir, callerHome) {
				t.Errorf("license dir %q is under the caller's HOME %q", dir, callerHome)
			}
		})
	}
}
