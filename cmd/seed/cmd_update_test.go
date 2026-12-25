// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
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

// roots tests what the verb does; Seed owns its flags, its layout and its
// words.
func TestUpdateArgs(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		args []string
		want update.Args
	}{
		{name: "install now"},
		{
			name: "mode and source",
			args: []string{"--mode", "check", "--source", "/srv/seed-releases"},
			want: update.Args{Mode: update.ModeCheck, ModeSet: true, Source: "/srv/seed-releases", SourceSet: true},
		},
		{name: "an empty mode is still given", args: []string{"--mode", ""}, want: update.Args{ModeSet: true}},
		{name: "scheduled", args: []string{"--scheduled"}, want: update.Args{Scheduled: true}},
		{name: "settle", args: []string{"--settle"}, want: update.Args{Settle: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := updateArgs(updateCommand(t, tc.args...))
			if err != nil || got != tc.want {
				t.Fatalf("updateArgs = %+v (%v), want %+v", got, err, tc.want)
			}
		})
	}
}

func TestUpdateCLIUsesTheInstallLayout(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	dir := t.TempDir()
	cli := updateCLI(layout{DBPath: filepath.Join(dir, "seed.db")}, &out, io.Discard)
	if cli.DataDir != dir {
		t.Errorf("DataDir = %q, want the database's directory %q", cli.DataDir, dir)
	}
	if want := ifapproval.ReplaceUpdateSettings(); cli.Messages.ReplaceSettings != want {
		t.Errorf("ReplaceSettings = %q, want %q", cli.Messages.ReplaceSettings, want)
	}
	got := cli.Messages.Describe(update.Settings{Mode: update.ModeCheck, Source: "/srv/seed-releases"})
	if want := "Update mode: check\nSource: /srv/seed-releases"; got != want {
		t.Errorf("Describe = %q, want %q", got, want)
	}
}

// A bad flag is refused before the privilege is checked or the install read.
func TestUpdateRefusesBadFlagsFirst(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{
		{"update", "--mode", "bogus"},
		{"update", "--scheduled", "--mode", "check"},
		{"update", "--settle", "--scheduled"},
		{"update", "--source", "http://mirror/seed"},
	} {
		var out, errOut bytes.Buffer
		if code := runCLI(args, &out, &errOut); code == 0 || strings.Contains(errOut.String(), "run this as root") {
			t.Errorf("seed %s exited %d: %s", strings.Join(args, " "), code, errOut.String())
		}
	}
}

func TestCheckDaemonBuild(t *testing.T) {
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

			err := checkDaemonBuild(tc.status, "0.300.0")
			if tc.wantErr == "" && err != nil ||
				tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("checkDaemonBuild = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

// The package scripts refuse a removal on statuses 3 and 4 alone, so nothing else
// `update` ends with may be either. `setup` has a 3 and a 4 of its own, which must
// not come out here.
func TestUpdateStatusTellsAnUnfinishedUpdate(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want int
	}{
		{fmt.Errorf("%w: finish it", update.ErrUnfinished), 3},
		{fmt.Errorf("%w: damaged", update.ErrCannotTell), 4},
		{update.ErrNotPrivileged, exitRefused},
		{errors.New("no space left"), 0},
		{setupcode.ErrAlreadySetUp, 0},
		{setupcode.ErrNoFreshCode, 0},
	} {
		if got := func() int { code, _ := codeOf(updateStatus(tc.err)); return code }(); got != tc.want {
			t.Errorf("%v ends with status %d, want %d", tc.err, got, tc.want)
		}
	}
	for _, code := range []int{exitFailure, exitStatusUnknown, exitRefused, exitNeedsOperator} {
		if code == update.ExitUnfinished || code == update.ExitCannotTell {
			t.Errorf("status %d is taken by --unfinished", code)
		}
	}
}

// The update waits for a release only if it is told that it is starting.
func TestUpdateHealthSaysThatTheServiceIsStarting(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.holdLockStarting("updating the database, step 1 of 1")
	l := layout{ConfigPath: in.configPath}
	err := l.updateHealth(t.Context(), "0.300.0")
	starting, ok := errors.AsType[*update.StartingError](err)
	if !ok || starting.Step != "updating the database, step 1 of 1" || starting.Beat == 0 {
		t.Fatalf("updateHealth = %#v, want the step and its sign of life", err)
	}
}
