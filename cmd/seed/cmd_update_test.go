// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"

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
		wantMode      update.Mode
		wantScheduled bool
	}{
		{name: "install now", args: nil},
		{name: "mode off", args: []string{"--mode", "off"}, wantMode: update.ModeOff},
		{name: "mode check", args: []string{"--mode", "check"}, wantMode: update.ModeCheck},
		{name: "mode automatic", args: []string{"--mode", "automatic"}, wantMode: update.ModeAutomatic},
		{name: "scheduled", args: []string{"--scheduled"}, wantScheduled: true},
		{name: "unknown mode", args: []string{"--mode", "bogus"}, wantErr: `--mode: update mode must be`},
		{name: "empty mode", args: []string{"--mode", ""}, wantErr: `--mode: update mode must be`},
		{name: "old on/off value", args: []string{"--mode", "on"}, wantErr: `--mode: update mode must be`},
		{
			name:    "scheduled with a mode",
			args:    []string{"--scheduled", "--mode", "check"},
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
			if req.mode != tc.wantMode || req.scheduled != tc.wantScheduled || req.configures() != (tc.wantMode != "") {
				t.Fatalf("parsed %+v", req)
			}
		})
	}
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
// action is set, a request for it.
func savedUpdateRun(t *testing.T, settings update.Settings, action update.Action) *updateRun {
	t.Helper()
	u := newUpdateRun(t)
	if err := u.ensureDir(); err != nil {
		t.Fatal(err)
	}
	if err := update.SaveSettings(u.dir, settings); err != nil {
		t.Fatal(err)
	}
	if action != "" {
		if err := update.SaveRequest(
			u.dir,
			update.Request{Action: action, Trigger: update.TriggerRequest, RequestedAt: time.Now(), By: "admin"},
		); err != nil {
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
		name  string
		start update.Settings
		req   updateRequest
		want  update.Settings
	}{
		{
			name: "automatic",
			req:  updateRequest{mode: update.ModeAutomatic},
			want: update.Settings{Mode: update.ModeAutomatic},
		},
		{
			name:  "check keeps the saved source",
			start: update.Settings{Mode: update.ModeOff, Source: "/srv/seed-releases"},
			req:   updateRequest{mode: update.ModeCheck},
			want:  update.Settings{Mode: update.ModeCheck, Source: "/srv/seed-releases"},
		},
		{
			name:  "off from automatic",
			start: update.Settings{Mode: update.ModeAutomatic},
			req:   updateRequest{mode: update.ModeOff},
			want:  update.Settings{Mode: update.ModeOff},
		},
		{
			name: "mode with a new source",
			req:  updateRequest{mode: update.ModeCheck, source: "/srv/seed-releases"},
			want: update.Settings{Mode: update.ModeCheck, Source: "/srv/seed-releases"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			start := tc.start
			if start.Mode == "" {
				start.Mode = update.ModeCheck
			}
			u := savedUpdateRun(t, start, "")
			if err := u.configure(tc.req); err != nil {
				t.Fatalf("configure: %v", err)
			}
			requireSaved(t, u.dir, tc.want)
		})
	}
}

// An update.json from before update modes does not load. Reading it names the
// command that replaces it, and that command works on the file as it is.
func TestUpdateReplacesSettingsFromBeforeModes(t *testing.T) {
	t.Parallel()

	u := newUpdateRun(t)
	if err := u.ensureDir(); err != nil {
		t.Fatal(err)
	}
	legacy := []byte(`{"check":true,"automatic":false,"source":"/srv/seed-releases"}`)
	if err := os.WriteFile(filepath.Join(u.dir, update.SettingsName), legacy, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := u.settings(); err == nil || !strings.Contains(err.Error(), ifapproval.ReplaceUpdateSettings()) {
		t.Fatalf("settings() = %v, want an error naming %q", err, ifapproval.ReplaceUpdateSettings())
	}
	if err := u.configure(updateRequest{mode: update.ModeCheck}); err != nil {
		t.Fatalf("configure: %v", err)
	}
	requireSaved(t, u.dir, update.Settings{Mode: update.ModeCheck})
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
		action   update.Action
	}{
		{name: "off", settings: update.Settings{Mode: update.ModeOff}},
		{name: "check, no request", settings: update.Settings{Mode: update.ModeCheck}},
		{
			name:     "an install request left after updates were turned off",
			settings: update.Settings{Mode: update.ModeOff}, action: update.ActionInstall,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mirror, requests := countingMirror(t)
			tc.settings.Source = mirror
			u := savedUpdateRun(t, tc.settings, tc.action)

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

// An administrator's Roll back is due whatever the update mode, because it
// makes no network request; an Install is due only while updates are on.
func TestUpdateDueByRequest(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name        string
		mode        update.Mode
		action      update.Action
		wantTrigger update.Trigger
		wantDropped bool
	}{
		{name: "rollback with updates off", mode: update.ModeOff, action: update.ActionRollback, wantTrigger: update.TriggerRollback},
		{name: "rollback with check", mode: update.ModeCheck, action: update.ActionRollback, wantTrigger: update.TriggerRollback},
		{name: "install with updates off", mode: update.ModeOff, action: update.ActionInstall, wantDropped: true},
		{name: "install with check", mode: update.ModeCheck, action: update.ActionInstall, wantTrigger: update.TriggerRequest},
		{name: "automatic, no request", mode: update.ModeAutomatic, wantTrigger: update.TriggerAutomatic},
		{name: "check, no request", mode: update.ModeCheck},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			u := savedUpdateRun(t, update.Settings{Mode: tc.mode}, tc.action)
			trigger, _, dropped, err := update.Due(u.dir, u.setupComplete)
			if err != nil || trigger != tc.wantTrigger || dropped != tc.wantDropped {
				t.Fatalf("Due = %q dropped=%v (%v); want %q dropped=%v",
					trigger, dropped, err, tc.wantTrigger, tc.wantDropped)
			}
		})
	}
}

// The scheduled verb reaches the update for a Roll back request under
// ModeOff instead of exiting as "not due". The install itself needs an install
// method and a rollback point that a test host does not have, so the run
// is stopped at the updater and only the decision is checked.
func TestScheduledRollbackIsDueWithUpdatesOff(t *testing.T) {
	t.Parallel()

	u := savedUpdateRun(t, update.Settings{Mode: update.ModeOff}, update.ActionRollback)
	var logs bytes.Buffer
	u.log = slog.New(slog.NewTextHandler(&logs, nil))

	_ = u.scheduled(t.Context())

	if !strings.Contains(logs.String(), "event=update.due trigger=rollback") {
		t.Fatalf("the scheduled run did not reach the rollback:\n%s", logs.String())
	}
	if strings.Contains(logs.String(), "not_due") {
		t.Fatalf("the scheduled run exited as not due:\n%s", logs.String())
	}
}

// Run from the shell, the verb records an Install request, which also lifts a
// hold left by a Roll back.
func TestUpdateRunRequestsAnInstall(t *testing.T) {
	t.Parallel()

	u := newUpdateRun(t)
	if err := u.request(update.ActionInstall); err != nil {
		t.Fatalf("request: %v", err)
	}
	req, pending, err := update.PendingRequest(u.dir)
	if err != nil || !pending || req.Action != update.ActionInstall || req.By != "cli" {
		t.Fatalf("pending request = %+v found=%v (%v)", req, pending, err)
	}
}

// Updater.Run takes the install request under the run lock; a failure before
// Run gets there must take it too, or the request would outlive the attempt
// that answered it.
func TestUpdateSetupFailureTakesTheRequest(t *testing.T) {
	t.Parallel()

	u := savedUpdateRun(t, update.DefaultSettings(), update.ActionInstall)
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
