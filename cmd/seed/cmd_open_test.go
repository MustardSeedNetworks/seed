// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/MustardSeedNetworks/roots/pkg/openurl"
)

type openCase struct {
	name     string
	goos     string
	menu     bool // launched from a menu: stdout is not a terminal
	inst     fleet.Instance
	findErr  error
	openErr  error
	wantURL  string // "" means the browser must not be asked
	wantCode int    // 0 means runOpen returns nil
	wantOut  string
	wantErr  string
}

func TestRunOpen(t *testing.T) {
	errProbe := errors.New("probe failed")
	errBrowser := errors.New("xdg-open: exit status 3")
	for _, tc := range []openCase{
		{
			name:    "canonical port",
			goos:    "linux",
			inst:    fleet.Instance{Product: fleet.Seed, Port: 8443},
			wantURL: "https://localhost:8443/",
			wantOut: "Opened Seed at https://localhost:8443/",
		},
		{
			name:    "fallback port",
			goos:    "darwin",
			inst:    fleet.Instance{Product: fleet.Seed, Port: 8447},
			wantURL: "https://localhost:8447/",
			wantOut: "Opened Seed at https://localhost:8447/",
		},
		{
			name:     "not running on linux",
			goos:     "linux",
			findErr:  fleet.ErrNotRunning,
			wantCode: exitStatusDown,
			wantOut:  "Seed is not running. Start the service (`sudo systemctl start seed`)",
		},
		{
			name:     "not running on macos",
			goos:     "darwin",
			findErr:  fleet.ErrNotRunning,
			wantCode: exitStatusDown,
			wantOut:  "`sudo launchctl kickstart system/com.seed`",
		},
		{
			name:     "not running on windows",
			goos:     "windows",
			findErr:  fleet.ErrNotRunning,
			wantCode: exitStatusDown,
			wantOut:  "`Start-Service SeedNetworkDiagnostics`",
		},
		{
			name:     "untrusted certificate",
			goos:     "linux",
			findErr:  fleet.ErrUnverified,
			wantCode: exitStatusUnknown,
			wantErr:  "`sudo seed install-ca`",
		},
		{
			name:     "untrusted certificate on windows",
			goos:     "windows",
			findErr:  fleet.ErrUnverified,
			wantCode: exitStatusUnknown,
			wantErr:  "`seed install-ca` in an elevated prompt",
		},
		{
			name:     "probe error",
			goos:     "linux",
			findErr:  errProbe,
			wantCode: exitStatusUnknown,
			wantErr:  errProbe.Error(),
		},
		{
			name:    "no browser for root",
			goos:    "linux",
			inst:    fleet.Instance{Product: fleet.Seed, Port: 8443},
			openErr: openurl.ErrUnsupported,
			wantURL: "https://localhost:8443/",
			wantOut: "Seed is running at https://localhost:8443/",
		},
		{
			name:    "nobody at the console",
			goos:    "darwin",
			inst:    fleet.Instance{Product: fleet.Seed, Port: 8443},
			openErr: openurl.ErrNoConsoleUser,
			wantURL: "https://localhost:8443/",
			wantOut: "Seed is running at https://localhost:8443/",
		},
		{
			name:    "menu launch, running on a fallback port",
			goos:    "linux",
			menu:    true,
			inst:    fleet.Instance{Product: fleet.Seed, Port: 8447},
			wantURL: "https://localhost:8447/",
		},
		{
			name:    "menu launch, not running: the browser shows it cannot connect",
			goos:    "darwin",
			menu:    true,
			findErr: fleet.ErrNotRunning,
			wantURL: "https://localhost:8443/",
		},
		{
			name:    "menu launch, untrusted certificate: the browser warns",
			goos:    "windows",
			menu:    true,
			findErr: fleet.ErrUnverified,
			wantURL: "https://localhost:8443/",
		},
		{
			name:    "menu launch, probe error",
			goos:    "linux",
			menu:    true,
			findErr: errProbe,
			wantURL: "https://localhost:8443/",
		},
		{
			name:     "browser fails",
			goos:     "linux",
			inst:     fleet.Instance{Product: fleet.Seed, Port: 8443},
			openErr:  errBrowser,
			wantURL:  "https://localhost:8443/",
			wantCode: exitFailure,
			wantErr:  errBrowser.Error(),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			find := func(_ context.Context, product, host string) (fleet.Instance, error) {
				if product != fleet.Seed || host != "localhost" {
					t.Fatalf("find(%q, %q); want (%q, %q)", product, host, fleet.Seed, "localhost")
				}
				return tc.inst, tc.findErr
			}
			var opened []string
			open := func(_ context.Context, rawURL string) error {
				if err := openurl.Validate(rawURL); err != nil {
					t.Fatalf("opened %q, which openurl.Open refuses: %v", rawURL, err)
				}
				opened = append(opened, rawURL)
				return tc.openErr
			}

			var out bytes.Buffer
			err := runOpen(t.Context(), &out, find, open, tc.goos, !tc.menu)

			checkOpen(t, tc, err, out.String(), opened)
		})
	}
}

func checkOpen(t *testing.T, tc openCase, err error, out string, opened []string) {
	t.Helper()
	code, _ := codeOf(err)
	if (err == nil) != (tc.wantCode == 0) || code != tc.wantCode {
		t.Fatalf("err = %v (exit %d); want exit %d", err, code, tc.wantCode)
	}
	if tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr) {
		t.Errorf("error %q does not name %q", err, tc.wantErr)
	}
	if !strings.Contains(out, tc.wantOut) {
		t.Errorf("output %q does not contain %q", out, tc.wantOut)
	}
	switch {
	case tc.wantURL == "" && len(opened) != 0:
		t.Errorf("opened %v; want no browser", opened)
	case tc.wantURL != "" && (len(opened) != 1 || opened[0] != tc.wantURL):
		t.Errorf("opened %v; want [%s]", opened, tc.wantURL)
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
