// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"
)

func updateCommand(t *testing.T, args ...string) *cobra.Command {
	t.Helper()
	state := newCLIState()
	initCommands(state)
	cmd, _, err := state.rootCmd.Find([]string{"update"})
	if err != nil {
		t.Fatalf("find update: %v", err)
	}
	if err = cmd.ParseFlags(args); err != nil {
		t.Fatalf("parse %v: %v", args, err)
	}
	return cmd
}

func TestParseUpdateFlags(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name          string
		args          []string
		wantErr       string
		wantCheck     *bool
		wantAutomatic *bool
		wantScheduled bool
	}{
		{name: "install now", args: nil},
		{name: "check on", args: []string{"--check", "on"}, wantCheck: new(true)},
		{
			name:          "both off",
			args:          []string{"--check", "off", "--automatic", "off"},
			wantCheck:     new(false),
			wantAutomatic: new(false),
		},
		{name: "scheduled", args: []string{"--scheduled"}, wantScheduled: true},
		{name: "not on or off", args: []string{"--check", "yes"}, wantErr: `--check takes "on" or "off"`},
		{
			name:    "scheduled with an opt-in",
			args:    []string{"--scheduled", "--automatic", "on"},
			wantErr: "--scheduled takes no other update flag",
		},
		{
			name:    "scheduled with a source",
			args:    []string{"--scheduled", "--source", "github"},
			wantErr: "--scheduled takes no other update flag",
		},
		{name: "relative directory", args: []string{"--source", "releases"}, wantErr: "is not"},
		{name: "plain http mirror", args: []string{"--source", "http://mirror/seed"}, wantErr: "is not"},
		{name: "air-gapped directory", args: []string{"--source", "/srv/seed-releases"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			req, err := parseUpdateFlags(updateCommand(t, tc.args...))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseUpdateFlags: %v", err)
			}
			if !sameFlag(req.check, tc.wantCheck) || !sameFlag(req.automatic, tc.wantAutomatic) ||
				req.scheduled != tc.wantScheduled {
				t.Fatalf("parsed %+v", req)
			}
		})
	}
}

func sameFlag(got, want *bool) bool {
	if got == nil || want == nil {
		return got == want
	}
	return *got == *want
}

func newUpdateRun(t *testing.T) *updateRun {
	t.Helper()
	return &updateRun{
		dir:           filepath.Join(t.TempDir(), "data"),
		out:           io.Discard,
		log:           slog.New(slog.DiscardHandler),
		setupComplete: func() (bool, error) { return true, nil },
	}
}

// savedUpdateRun is an updateRun whose data directory holds settings and, when
// request is set, an install request.
func savedUpdateRun(t *testing.T, settings update.Settings, request bool) *updateRun {
	t.Helper()
	u := newUpdateRun(t)
	if err := u.ensureDir(); err != nil {
		t.Fatal(err)
	}
	if err := update.SaveSettings(u.dir, settings); err != nil {
		t.Fatal(err)
	}
	if request {
		if err := update.SaveRequest(u.dir, update.Request{RequestedAt: time.Now(), By: "admin"}); err != nil {
			t.Fatal(err)
		}
	}
	return u
}

func requireSaved(t *testing.T, dir string, want update.Settings) {
	t.Helper()
	got, err := update.LoadSettings(dir)
	if err != nil || got != want {
		t.Fatalf("saved %+v (%v), want %+v", got, err, want)
	}
}

func TestUpdateConfigure(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		start   update.Settings
		req     updateRequest
		want    update.Settings
		wantErr string
	}{
		{
			name: "both on",
			req:  updateRequest{check: new(true), automatic: new(true)},
			want: update.Settings{Check: true, Automatic: true},
		},
		{
			name: "check keeps the saved source",
			start: update.Settings{
				Check: false, Source: "/srv/seed-releases",
			},
			req:  updateRequest{check: new(true)},
			want: update.Settings{Check: true, Source: "/srv/seed-releases"},
		},
		{
			name:    "automatic without checking",
			req:     updateRequest{automatic: new(true)},
			wantErr: "needs checking on",
		},
		{
			name:    "checking off under automatic",
			start:   update.Settings{Check: true, Automatic: true},
			req:     updateRequest{check: new(false)},
			wantErr: "needs checking on",
		},
		{
			name:  "both off",
			start: update.Settings{Check: true, Automatic: true},
			req:   updateRequest{check: new(false), automatic: new(false)},
			want:  update.Settings{},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := savedUpdateRun(t, tc.start, false)
			err := u.configure(tc.req)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("configure: %v", err)
				}
				requireSaved(t, u.dir, tc.want)
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("configure error = %v, want %q", err, tc.wantErr)
			}
			requireSaved(t, u.dir, tc.start)
		})
	}
}

// countingMirror is a release mirror that counts every request it gets.
func countingMirror(t *testing.T) (string, *atomic.Int64) {
	t.Helper()
	var requests atomic.Int64
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte("v99.0.0\n"))
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &requests
}

// The scheduled run decides from the data directory alone: with nothing due
// it returns before resolving a source, so no request leaves the host.
func TestScheduledUpdateWithNothingDueMakesNoRequest(t *testing.T) {
	t.Parallel()

	t.Run("no data directory yet", func(t *testing.T) {
		t.Parallel()
		if err := newUpdateRun(t).scheduled(t.Context()); err != nil {
			t.Fatalf("scheduled: %v", err)
		}
	})

	for _, tc := range []struct {
		name     string
		settings update.Settings
		request  bool
	}{
		{name: "both off"},
		{name: "checking on, no request", settings: update.Settings{Check: true}},
		{name: "a request left after checking was turned off", request: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mirror, requests := countingMirror(t)
			tc.settings.Source = mirror
			u := savedUpdateRun(t, tc.settings, tc.request)

			if err := u.scheduled(t.Context()); err != nil {
				t.Fatalf("scheduled: %v", err)
			}
			if n := requests.Load(); n != 0 {
				t.Fatalf("the scheduled run made %d request(s) with nothing due", n)
			}
			// A request that is not honoured is dropped.
			if _, pending, err := update.PendingRequest(u.dir); err != nil || pending {
				t.Fatalf("a request is still pending (%v)", err)
			}
			if _, found, err := update.LoadStatus(u.dir); found || err != nil {
				t.Fatalf("a run that did nothing recorded an attempt (%v)", err)
			}
		})
	}
}

// Updater.Run takes the install request under the run lock; a failure before
// Run gets there must take it too, or the request would outlive the attempt
// that answered it.
func TestUpdateSetupFailureTakesTheRequest(t *testing.T) {
	t.Parallel()

	u := savedUpdateRun(t, update.Settings{Check: true}, true)
	if _, err := u.update(t.Context(), "not a source"); err == nil {
		t.Fatal("update with an unusable source succeeded")
	}
	if _, pending, err := update.PendingRequest(u.dir); err != nil || pending {
		t.Fatalf("request pending = %v (%v); want it taken", pending, err)
	}
}

func TestCheckBuild(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		status  daemonStatus
		wantErr string
	}{
		{name: "healthy", status: daemonStatus{Running: true, Version: "v0.300.0", UIBuildHash: "abc"}},
		{name: "stopped", status: daemonStatus{}, wantErr: "not running"},
		{name: "not answering", status: daemonStatus{Running: true, Error: "refused"}, wantErr: "refused"},
		{
			name:    "old version",
			status:  daemonStatus{Running: true, Version: "0.299.0", UIBuildHash: "abc"},
			wantErr: "reports version",
		},
		{
			name:    "no web UI",
			status:  daemonStatus{Running: true, Version: "0.300.0"},
			wantErr: "uiBuildHash",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := checkBuild(tc.status, "0.300.0")
			if tc.wantErr == "" && err != nil ||
				tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("checkBuild = %v, want %q", err, tc.wantErr)
			}
		})
	}
}
