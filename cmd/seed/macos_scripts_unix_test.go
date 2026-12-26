// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

// macHost is a folder that stands in for a Mac's file system. The scripts of
// deploy/launchd run in it as copies that name only paths below it, and every
// command that would reach the host itself is a stand-in.
type macHost struct {
	root, install, config string
}

// hostReach finds a path of the host, a PATH without the stand-ins and a command
// that is named by its path, in a script where the folder's own name is cut out.
var hostReach = regexp.MustCompile(
	`(?m)(^|[^\w.}*])/(usr/local|Library|Applications|System|Users|var|etc|opt|private|tmp)\b.*` +
		`|PATH=["']?/.*|(^|[;(]|\bdo)\s*kill\s.*|(^|[\s(])/(usr/)?s?bin/\w.*`)

func newMacHost(t *testing.T) macHost {
	t.Helper()
	root := t.TempDir()
	h := macHost{
		root: root, install: filepath.Join(root, "usr/local/seed"), config: filepath.Join(root, "etc/seed"),
	}
	for _, dir := range []string{
		"bin", "scripts", "usr/local/bin", "usr/local/seed", "etc/seed", "var/cache/seed",
		"Library/LaunchDaemons", "Applications",
	} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		"uname":     "echo Darwin",
		"launchctl": "exit 0",
		"pkgutil":   "exit 0",
		"pkill":     "exit 0",
		"sleep":     "exit 0",
		"ps":        "exit 0",
		"lsof":      "exit 0",
		"security":  "exit 0",
		// The service runs after an upgrade; no update and no installer does.
		"pgrep": `case "$*" in "-f "*/usr/local/seed/seed) echo 1 ;; *) exit 1 ;; esac`,
	} {
		h.program(t, filepath.Join("bin", name), body)
	}
	h.put(t, "Library/LaunchDaemons/com.seed.plist", "", 0o600)
	h.installSeed(t, "installed")
	return h
}

func (h macHost) put(t *testing.T, name, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(h.root, name), []byte(body), mode); err != nil {
		t.Fatal(err)
	}
}

func (h macHost) program(t *testing.T, name, body string) {
	t.Helper()
	h.put(t, name, "#!/bin/sh\n"+body+"\n", 0o700)
}

// installSeed puts a stand-in for seed in place. It fails when a script has it
// change the license.
func (h macHost) installSeed(t *testing.T, version string) {
	t.Helper()
	h.program(t, "usr/local/seed/seed",
		`case "$1" in license) echo "a script changes the license" >&2; exit 1 ;; version) echo `+version+` ;; esac`)
}

// path has the stand-ins before the host's own commands.
func (h macHost) path() string { return filepath.Join(h.root, "bin") + ":/usr/bin:/bin" }

// place copies a script into the folder, and refuses one that would reach this host.
func (h macHost) place(t *testing.T, script string) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("../../deploy/launchd", script))
	if err != nil {
		t.Fatal(err)
	}
	inRoot := strings.NewReplacer(
		"/usr/local", h.root+"/usr/local", "/Library", h.root+"/Library", "/Applications", h.root+"/Applications",
		"/etc/seed", h.root+"/etc/seed", "/var/cache", h.root+"/var/cache", "/var/db", h.root+"/var/db",
		"$EUID", "0",
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin", "PATH="+h.path(), "do kill ", "do echo kill ",
	).Replace(string(body))
	if left := hostReach.FindString(strings.ReplaceAll(inRoot, h.root+"/", "")); left != "" {
		t.Fatalf("%s would reach this host, so it was not run: %q", script, left)
	}
	h.put(t, "scripts/"+script, inRoot, 0o700)
}

func (h macHost) run(t *testing.T, script string, args ...string) {
	t.Helper()
	if out, err := h.try(t, script, args...); err != nil {
		t.Fatalf("%s %v: %v\n%s", script, args, err, out)
	}
}

// try is run for a script that may fail.
func (h macHost) try(t *testing.T, script string, args ...string) (string, error) {
	t.Helper()
	h.place(t, "launchd-jobs.sh")
	h.place(t, script)
	args = append([]string{filepath.Join(h.root, "scripts", script)}, args...)
	cmd := exec.CommandContext(t.Context(), "bash", args...)
	cmd.Env = []string{"PATH=" + h.path()}
	out, err := cmd.CombinedOutput()
	if strings.Contains(string(out), "changes the license") {
		t.Fatalf("%v changes the license:\n%s", args, out)
	}
	return string(out), err
}

func (h macHost) requireGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("%s is still there: %v", path, err)
	}
}

func licenseIn(t *testing.T, dir string) *license.Manager {
	t.Helper()
	mgr, err := license.NewManagerWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return mgr
}

// On macOS a removed trial stays used through an update and an uninstall, and
// only --purge deletes the record.
func TestMacOSScriptsKeepTheRecordOfARemovedTrial(t *testing.T) {
	h := newMacHost(t)
	mgr := licenseIn(t, h.config)
	if res := mgr.StartTrial(); !res.Success {
		t.Fatal(res.Message)
	}
	if err := mgr.Deactivate(); err != nil {
		t.Fatal(err)
	}
	requireUsed := func(when string) {
		t.Helper()
		if licenseIn(t, h.config).TrialAvailable() {
			t.Fatalf("%s: a trial is offered again", when)
		}
	}

	h.program(t, "newer", "echo newer")
	h.run(t, "upgrade.sh", filepath.Join(h.root, "newer"))
	got, err := os.ReadFile(filepath.Join(h.install, "seed"))
	if err != nil || !strings.Contains(string(got), "newer") {
		t.Fatalf("the program was not updated: %q, %v", got, err)
	}
	requireUsed("updated")

	h.run(t, "uninstall.sh")
	h.requireGone(t, filepath.Join(h.install, "seed"))
	requireUsed("uninstalled")

	h.installSeed(t, "installed-again")
	// What roots keeps when a key is entered over a license a newer version saved.
	if err = os.WriteFile(licensetest.Path(h.config)+".unread-x", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h.run(t, "uninstall.sh", "--purge")
	h.requireGone(t, h.config)
	h.requireGone(t, h.install)
}

// A license that cannot be removed holds up neither an uninstall nor a purge.
func TestMacOSUninstallGoesOnWithALicenseThatCannotBeRemoved(t *testing.T) {
	h := newMacHost(t)
	if err := os.Mkdir(licensetest.Path(h.config), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := licenseIn(t, h.config).Deactivate(); err == nil {
		t.Fatal("the license could be removed, so this proves nothing")
	}

	h.run(t, "uninstall.sh")
	h.requireGone(t, filepath.Join(h.install, "seed"))
	if _, err := os.Stat(licensetest.Path(h.config)); err != nil {
		t.Errorf("the uninstall touched the license: %v", err)
	}
	h.installSeed(t, "installed-again")
	h.run(t, "uninstall.sh", "--purge")
	h.requireGone(t, h.config)
}

// When macOS does not say which certificates it has, the uninstall removes Seed, and
// fails with what is left to do.
func TestMacOSUninstallSaysWhenTheCertificateMayStillBeTrusted(t *testing.T) {
	for _, args := range [][]string{nil, {"--purge"}} {
		h := newMacHost(t)
		h.program(t, "bin/security", "exit 1")
		out, err := h.try(t, "uninstall.sh", args...)
		exit, failed := errors.AsType[*exec.ExitError](err)
		if !failed || exit.ExitCode() != 1 || !strings.Contains(out, "may still trust its certificate") ||
			!strings.Contains(out, "open Keychain Access") {
			t.Errorf("uninstall.sh %v = %v, want exit status 1 and what to do:\n%s", args, err, out)
		}
		h.requireGone(t, filepath.Join(h.install, "seed"))
	}
}
