// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
)

// roots tests what fleet.Launch does; Seed owns the exit statuses it documents
// and the per-platform hints.
func TestOpenExit(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		want int // 0 means success
	}{
		{"opened", nil, 0},
		{"not running", fmt.Errorf("find: %w", fleet.ErrNotRunning), exitStatusDown},
		{"untrusted certificate", fleet.ErrUnverified, exitStatusUnknown},
		{"browser failed", errors.New("xdg-open: exit status 3"), exitStatusUnknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := openExit(tc.err)
			if code, _ := codeOf(err); code != tc.want || !errors.Is(err, tc.err) {
				t.Errorf("openExit(%v) = %v with status %d; want status %d", tc.err, err, code, tc.want)
			}
		})
	}
}

func TestOpenHints(t *testing.T) {
	t.Parallel()
	for goos, want := range map[string][2]string{
		"linux":   {"`sudo systemctl start seed`", "`sudo seed install-ca`"},
		"darwin":  {"`sudo launchctl kickstart system/com.seed`", "`sudo seed install-ca`"},
		"windows": {"`Start-Service SeedNetworkDiagnostics`", "`seed install-ca` in a terminal opened as administrator"},
	} {
		hints := openHints(goos)
		if !strings.Contains(hints.Start, want[0]) || !strings.Contains(hints.InstallCA, want[1]) {
			t.Errorf("%s hints = %+v; want %q and %q", goos, hints, want[0], want[1])
		}
	}
}

// The shortcuts run `seed open` with no arguments; anything more is a mistake.
func TestOpenCommandRegistration(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		ok   bool
	}{
		{"help", []string{"open", "--help"}, true},
		{"stray argument", []string{"open", "now"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := runCLI(tc.args, &out, &errOut)
			if (code == 0) != tc.ok {
				t.Fatalf(
					"seed %s exited %d (%s); want success %v",
					strings.Join(tc.args, " "),
					code,
					errOut.String(),
					tc.ok,
				)
			}
		})
	}
}
