// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

const damagedDatabase = "this is not a SQLite database, but it is somebody's data\n"

// TestServeRefusesADatabaseItCannotOpen runs the real daemon on a damaged
// database (#4349). It must stop with the status the units do not restart on,
// say why, and leave the file as it was.
func TestServeRefusesADatabaseItCannotOpen(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a real daemon; -short skips it")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the built binary is seed.exe there")
	}
	bin := buildSeedBinary(t)
	runDir := t.TempDir()
	configPath := filepath.Join(runDir, "seed.json")
	writeQuietConfig(t, configPath, 19543)
	dbPath := filepath.Join(runDir, "seed.db")
	if err := os.WriteFile(dbPath, []byte(damagedDatabase), 0o600); err != nil {
		t.Fatal(err)
	}

	// The restore before it was killed.
	left := filepath.Join(runDir, restoreDirPrefix+"4711")
	if err := os.Mkdir(left, 0o700); err != nil {
		t.Fatal(err)
	}

	requireRefusedStart(t, bin, runDir,
		"seed.db", "file is not a database", "seed restore FILE", "database.open_failed",
		"restore.leftovers_removed", filepath.Base(left))
	if _, err := os.Stat(left); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the interrupted restore's folder is still there (%v)", err)
	}
	matches, err := filepath.Glob(dbPath + "*")
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 1 {
		t.Errorf("files at the database path: %v, want only seed.db", matches)
	}
	if data, readErr := os.ReadFile(dbPath); readErr != nil || string(data) != damagedDatabase {
		t.Errorf("seed.db changed (%v)", readErr)
	}
}

// TestServeRefusesACredentialKeyItCannotRead is the same for the key that
// seals stored secrets (#4384). It stops before the database is opened.
func TestServeRefusesACredentialKeyItCannotRead(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a real daemon; -short skips it")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the built binary is seed.exe there")
	}
	bin := buildSeedBinary(t)
	runDir := t.TempDir()
	writeQuietConfig(t, filepath.Join(runDir, "seed.json"), 19544)
	keyPath := filepath.Join(runDir, config.KeyringFileName)
	const damaged = `{"active":1,"mas`
	if err := os.WriteFile(keyPath, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}

	requireRefusedStart(t, bin, runDir, config.KeyringFileName, "seed restore FILE", "keyring.open_failed")
	if data, err := os.ReadFile(keyPath); err != nil || string(data) != damaged {
		t.Errorf("%s changed (%v)", config.KeyringFileName, err)
	}
	if _, err := os.Stat(filepath.Join(runDir, "seed.db")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a database was created (%v)", err)
	}
}

func TestServeRefusesAConfigItCannotRead(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a real daemon; -short skips it")
	}
	if runtime.GOOS == "windows" {
		t.Skip("the built binary is seed.exe there")
	}
	runDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(runDir, "seed.json"), []byte(`{"server":`), 0o600); err != nil {
		t.Fatal(err)
	}
	requireRefusedStart(t, buildSeedBinary(t), runDir, "Failed to load configuration")
}

// requireRefusedStart runs the daemon in runDir and fails unless it ends with
// the status the units do not restart on and prints every one of wants.
func requireRefusedStart(t *testing.T, bin, runDir string, wants ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := daemonCommand(ctx, bin, runDir)
	out, err := cmd.CombinedOutput()

	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.ExitCode() != exitNeedsOperator {
		t.Fatalf("serve ended with %v, want exit status %d\n%s", err, exitNeedsOperator, out)
	}
	for _, want := range wants {
		if !strings.Contains(string(out), want) {
			t.Errorf("output does not contain %q:\n%s", want, out)
		}
	}
}

// daemonCommand is seed serve on the config in runDir, with everything it
// writes kept inside runDir.
func daemonCommand(ctx context.Context, bin, runDir string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, "serve", "--config", filepath.Join(runDir, "seed.json"),
		"--cert-dir", filepath.Join(runDir, "certs"), "--data-dir", filepath.Join(runDir, "state"))
	cmd.Dir = runDir
	cmd.Env = append(os.Environ(), "HOME="+runDir,
		"XDG_CONFIG_HOME="+filepath.Join(runDir, "config"),
		"XDG_DATA_HOME="+filepath.Join(runDir, "data"),
		"XDG_STATE_HOME="+filepath.Join(runDir, "state"),
		"XDG_CACHE_HOME="+filepath.Join(runDir, "cache"),
	)
	return cmd
}

// The status in the units and the one the daemon exits with are one contract
// in two places.
func TestServiceUnitsStopOnNeedsOperator(t *testing.T) {
	directive := "\nRestartPreventExitStatus=" + strconv.Itoa(exitNeedsOperator) + "\n"
	for name, unit := range map[string]string{
		"package":        readRepositoryFile(t, "deploy", "deb", "seed.service"),
		"development":    readRepositoryFile(t, "deploy", "systemd", "seed-dev.service"),
		"system install": systemdServiceTemplate,
		"user install":   userServiceTemplate,
	} {
		if !strings.Contains(unit, directive) {
			t.Errorf("the %s unit does not set %s", name, strings.TrimSpace(directive))
		}
	}
	for _, path := range []string{"com.seed.plist", "install.sh"} {
		contents := readRepositoryFile(t, "deploy", "launchd", path)
		if !strings.Contains(contents, "<key>ThrottleInterval</key>\n    <integer>30</integer>") {
			t.Errorf("%s does not hold starts 30 seconds apart", path)
		}
	}
}

func TestServeStatusLeavesALaunchdJobStopped(t *testing.T) {
	plist := readRepositoryFile(t, "deploy", "launchd", "com.seed.plist")
	if !strings.Contains(plist, "<key>Label</key>\n    <string>com.seed</string>") ||
		!strings.Contains(plist, "<key>SuccessfulExit</key>\n        <false/>") {
		t.Error("com.seed.plist changed: serveStatus relies on its label and on SuccessfulExit")
	}
	for _, tc := range []struct {
		code int
		job  string
		want int
	}{
		{exitNeedsOperator, "com.seed", 0},
		{exitNeedsOperator, "", exitNeedsOperator},
		{exitNeedsOperator, "application.com.apple.Terminal.1", exitNeedsOperator},
		{exitFailure, "com.seed", exitFailure},
	} {
		if got := serveStatus(tc.code, tc.job); got != tc.want {
			t.Errorf("serveStatus(%d, %q) = %d, want %d", tc.code, tc.job, got, tc.want)
		}
	}
}

func TestResetDatabaseMovesItAside(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.writeFile(in.dbPath, damagedDatabase)
	in.writeFile(in.dbPath+"-wal", "log")

	code, stdout, stderr := in.run("reset-database", "--force")
	if code != 0 {
		t.Fatalf("exit = %d, stderr %q", code, stderr)
	}
	aside, err := filepath.Glob(in.dbPath + ".set-aside-*Z")
	if err != nil || len(aside) != 1 {
		t.Fatalf("set-aside copies = %v (%v), want one", aside, err)
	}
	if !strings.Contains(stdout, aside[0]) {
		t.Errorf("output %q does not name %s", stdout, aside[0])
	}
	for suffix, want := range map[string]string{"": damagedDatabase, "-wal": "log"} {
		if got, _ := in.read(aside[0] + suffix); got != want {
			t.Errorf("%s = %q, want %q", aside[0]+suffix, got, want)
		}
		if _, exists := in.read(in.dbPath + suffix); exists {
			t.Errorf("%s is still there", in.dbPath+suffix)
		}
	}
}

func TestResetDatabaseRefusesWhileTheDaemonRuns(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.writeFile(in.dbPath, damagedDatabase)
	in.holdLock(8443)

	code, _, stderr := in.run("reset-database", "--force")
	if code != exitRefused || !strings.Contains(stderr, "seed serve is running") {
		t.Errorf("exit = %d, stderr %q; want a refusal", code, stderr)
	}
	if got, _ := in.read(in.dbPath); got != damagedDatabase {
		t.Error("the database changed under a running daemon")
	}
}

func TestResetDatabaseAsksFirst(t *testing.T) {
	for answer, moved := range map[string]bool{"": false, "\n": false, "n\n": false, "y\n": true, "YES\n": true} {
		var out strings.Builder
		got, err := confirmResetDatabase(strings.NewReader(answer), &out, "/data/seed.db")
		if err != nil || got != moved {
			t.Errorf("answer %q: confirmed = %v (%v), want %v", answer, got, err, moved)
		}
		if !strings.Contains(out.String(), "/data/seed.db") {
			t.Errorf("the prompt %q does not name the database", out.String())
		}
	}
}

// Headless setup opens the same database and must not start over either.
func TestSetupLeavesAnUnreadableDatabaseAlone(t *testing.T) {
	path := dbtest.Path(t)
	if err := os.WriteFile(path, []byte(damagedDatabase), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := storeSetupAdmin(t.Context(), path, "admin", "hash"); err == nil {
		t.Fatal("setup accepted a file that is not a database")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != damagedDatabase {
		t.Errorf("seed.db changed (%v)", err)
	}
}

func TestCompactDatabaseCommand(t *testing.T) {
	in := newOpsInstall(t, nil)
	db, err := database.Open(in.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr := in.run("compact-database")
	if code != 0 || !strings.Contains(stdout, "Done: ") {
		t.Fatalf("exit = %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	before, _ := in.read(in.dbPath)
	in.holdLock(8443)
	code, _, stderr = in.run("compact-database")
	if code != exitRefused || !strings.Contains(stderr, "seed serve is running") {
		t.Errorf("exit = %d, stderr %q; want a refusal", code, stderr)
	}
	if after, _ := in.read(in.dbPath); after != before {
		t.Error("the database changed under a running daemon")
	}
}
