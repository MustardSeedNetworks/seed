// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

func TestStatusNamesTheLogOfAStoppedService(t *testing.T) {
	service := paths.Resolve(paths.ModeSystem).ConfigFile
	for config, want := range map[string]bool{service: true, t.TempDir() + "/seed.json": false} {
		var out bytes.Buffer
		if err := printStatus(&out, daemonStatus{}, layout{ConfigPath: config}); err != nil {
			t.Fatal(err)
		}
		if got := strings.HasSuffix(out.String(), "`\n"); got != want {
			t.Errorf("with %s: %q, want the log command: %v", config, out.String(), want)
		}
	}
}

func TestTheLogCommandShowsWhereTheServiceWrites(t *testing.T) {
	plist, err := os.ReadFile("../../deploy/launchd/com.seed.plist")
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(plist), "<key>StandardErrorPath</key>")
	_, after, _ = strings.Cut(after, "<string>")
	file, _, _ := strings.Cut(after, "</string>")
	if file == "" || !strings.Contains(logCommand("darwin"), " "+file+"`") {
		t.Errorf("on macOS %q, but launchd writes %q", logCommand("darwin"), file)
	}
	if got := logCommand("linux"); !strings.Contains(got, "`sudo journalctl -u seed -n 20 --no-pager`") {
		t.Errorf("on Linux %q", got)
	}
}
