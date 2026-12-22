// SPDX-License-Identifier: BUSL-1.1

package license

import (
	"os"
	"path/filepath"
	"testing"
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
