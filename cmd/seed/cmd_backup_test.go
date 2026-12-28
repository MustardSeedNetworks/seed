package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/instance"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/support"
	"github.com/MustardSeedNetworks/seed/internal/testutil/accesstest"
)

type fixture map[string]string

func (in *opsInstall) fixtureFiles() fixture {
	return fixture{
		in.keyringPath(): "keyring-v1",
		in.certFile:      "cert-v1",
		in.keyFile:       "key-v1",
	}
}

// plantDatabase gives the install a database whose one account, an
// administrator, is named marker.
func (in *opsInstall) plantDatabase(marker string) {
	in.t.Helper()
	path := dbtest.Path(in.t)
	db, err := database.Open(path)
	if err != nil {
		in.t.Fatal(err)
	}
	if _, err = db.CreateUser(in.t.Context(), marker, "hash-"+marker, roles.Admin); err != nil {
		in.t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		in.t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		in.t.Fatal(err)
	}
	in.writeFile(in.dbPath, string(raw))
}

// accounts lists the install's accounts as "name:hash:active", by name.
func (in *opsInstall) accounts() string {
	in.t.Helper()
	db, err := database.Open(in.dbPath)
	if err != nil {
		in.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	users, err := db.ListUsers(in.t.Context())
	if err != nil {
		in.t.Fatal(err)
	}
	var list []string
	for _, u := range users {
		list = append(list, fmt.Sprintf("%s:%s:%v", u.Username, u.PasswordHash, u.IsActive))
	}
	return strings.Join(list, " ")
}

// auditActions lists what the install's audit log records, in order.
func (in *opsInstall) auditActions() []string {
	in.t.Helper()
	db, err := database.Open(in.dbPath)
	if err != nil {
		in.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	entries, err := db.GetAuditLogs(in.t.Context(), database.AuditLogOptions{})
	if err != nil {
		in.t.Fatal(err)
	}
	actions := make([]string, len(entries))
	for i, entry := range entries { // newest first
		actions[len(entries)-1-i] = entry.Action
	}
	return actions
}

func (in *opsInstall) plant(f fixture) {
	in.t.Helper()
	for path, content := range f {
		in.writeFile(path, content)
	}
}

func (in *opsInstall) assert(f fixture) {
	in.t.Helper()
	for path, want := range f {
		if got, ok := in.read(path); !ok || got != want {
			in.t.Errorf("%s = %q (present %v), want %q", path, got, ok, want)
		}
	}
}

func TestBackupRestoreRoundTripWithPreRestoreCopy(t *testing.T) {
	in := newOpsInstall(t, nil)
	original := in.fixtureFiles()
	in.plant(original)
	in.plantDatabase("ann")
	in.plantUndoneLog()
	configV1, _ := in.read(in.configPath)

	archive := filepath.Join(t.TempDir(), "seed-backup.tar.gz")
	code, stdout, stderr := in.run("backup", "-o", archive)
	if code != 0 {
		t.Fatalf("backup exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	files := readTarGz(t, archive)
	for _, entry := range []string{
		support.ManifestEntry, support.EntryConfig, support.EntryKeyring,
		support.EntryDatabase, support.EntryCertificate, support.EntryKey,
	} {
		if _, ok := files[entry]; !ok {
			t.Errorf("backup lacks %s; has %v", entry, keys(files))
		}
	}
	if strings.Contains(files.all(), secretUndoneLog) {
		t.Error("the backup carries the log lines of an undone release")
	}
	if _, ok := files[support.EntryDatabaseSHM]; ok {
		t.Error("backup invented a shared-memory file")
	}

	// The install drifts after the backup was taken and grows a shared-memory
	// file the archive never had, which the restored database must not inherit.
	in.plant(fixture{
		in.keyringPath():   "keyring-v2",
		in.dbPath + "-shm": "shm-v2",
		in.certFile:        "cert-v2",
		in.keyFile:         "key-v2",
	})
	in.plantDatabase("ben")
	replaced, _ := in.read(in.dbPath)
	in.writeFile(in.configPath, `{"version":2,"server":{"port":9999}}`)

	code, stdout, stderr = in.run("restore", "--yes", archive)
	if code != 0 {
		t.Fatalf("restore exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	in.assert(original)
	if got, _ := in.read(in.configPath); got != configV1 {
		t.Errorf("config not restored: %q", got)
	}
	if _, ok := in.read(in.dbPath + "-shm"); ok {
		t.Error("a stale shared-memory file survived the restore")
	}

	preRestore, err := filepath.Glob(
		filepath.Join(restoreWorkDir(layout{DBPath: in.dbPath}, archive), "seed-backup.pre-restore-*.tar.gz"),
	)
	if err != nil || len(preRestore) != 1 {
		t.Fatalf("pre-restore copies = %v (err %v), want exactly one", preRestore, err)
	}
	if !strings.Contains(stdout, preRestore[0]) {
		t.Errorf("restore did not say where the pre-restore copy is:\n%s", stdout)
	}
	kept := readTarGz(t, preRestore[0])
	if kept[support.EntryDatabase] != replaced || kept[support.EntryConfig] != `{"version":2,"server":{"port":9999}}` {
		t.Errorf("the pre-restore copy does not hold the state that was replaced: %v", keys(kept))
	}

	// Restoring the pre-restore copy undoes the restore.
	if code, _, stderr = in.run("restore", "--yes", preRestore[0]); code != 0 {
		t.Fatalf("undo restore exit = %d (stderr %q)", code, stderr)
	}
	if got := in.accounts(); got != "ben:hash-ben:true" {
		t.Errorf("accounts after undo = %q", got)
	}
}

// A restore that was cut off can leave an unfinished file, and the next one must say so.
func TestRestoreNamesTheSettingsFilesItLeavesOut(t *testing.T) {
	in := newOpsInstall(t, nil)
	aside := in.configPath + ".unread-20270101T000000Z"
	in.writeFile(aside, "a later version's")
	archive := filepath.Join(t.TempDir(), "seed-backup.tar.gz")
	if code, _, stderr := in.run("backup", "-o", archive); code != 0 {
		t.Fatalf("backup exit = %d (stderr %q)", code, stderr)
	}
	in.writeFile(aside, "a later")
	code, stdout, stderr := in.run("restore", "--yes", archive)
	if code != 0 || !strings.Contains(stdout, "files with these names already: "+aside+".") {
		t.Fatalf("restore exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if got, _ := in.read(aside); got != "a later" {
		t.Errorf("the file that was there is now %q", got)
	}
	if err := os.Remove(aside); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = in.run("restore", "--yes", archive)
	if code != 0 || strings.Contains(stdout, "Not restored") {
		t.Fatalf("restore exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if got, _ := in.read(aside); got != "a later version's" {
		t.Errorf("the restored file holds %q", got)
	}
}

func TestBackupAndRestoreRefuseWhileTheDaemonRuns(t *testing.T) {
	in := newOpsInstall(t, nil)
	original := in.fixtureFiles()
	in.plant(original)

	archive := filepath.Join(t.TempDir(), "seed-backup.tar.gz")
	if code, _, stderr := in.run("backup", "-o", archive); code != 0 {
		t.Fatalf("backup exit = %d (stderr %q)", code, stderr)
	}
	in.plant(fixture{in.dbPath: "db-live"})
	in.holdLock(8443)

	tests := []struct {
		name string
		args []string
	}{
		{"backup", []string{"backup", "-o", filepath.Join(t.TempDir(), "live.tar.gz")}},
		{"restore", []string{"restore", archive}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, stderr := in.run(tc.args...)
			if code != exitRefused {
				t.Fatalf("exit = %d, want %d (stderr %q)", code, exitRefused, stderr)
			}
			if !strings.Contains(stderr, "seed serve is running") || !strings.Contains(stderr, "Stop seed serve") {
				t.Errorf("refusal does not say what is running or what to do:\n%s", stderr)
			}
		})
	}
	if got, _ := in.read(in.dbPath); got != "db-live" {
		t.Errorf("a refused restore changed the database: %q", got)
	}
}

func TestBackupAndRestoreFailClosedWhenTheLockCannotBeRead(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.plant(in.fixtureFiles())
	archive := filepath.Join(t.TempDir(), "seed-backup.tar.gz")
	if code, _, stderr := in.run("backup", "-o", archive); code != 0 {
		t.Fatalf("backup exit = %d (stderr %q)", code, stderr)
	}
	in.plant(fixture{in.dbPath: "db-live"})

	in.holdLock(0)
	accesstest.Nobody(t, filepath.Join(filepath.Dir(in.configPath), instance.LockFileName))

	for _, args := range [][]string{
		{"backup", "-o", filepath.Join(t.TempDir(), "x.tar.gz")},
		{"restore", archive},
	} {
		code, _, stderr := in.run(args...)
		if code != 1 || !strings.Contains(stderr, "check whether seed serve is running") {
			t.Errorf("%s: exit %d, stderr %q; want a refusal to proceed on an unreadable lock", args[0], code, stderr)
		}
	}
	if got, _ := in.read(in.dbPath); got != "db-live" {
		t.Errorf("restore touched the database despite an unreadable lock: %q", got)
	}
}

func TestBackupErrors(t *testing.T) {
	t.Run("nothing to back up", func(t *testing.T) {
		in := newOpsInstall(t, nil)
		if err := os.Remove(in.configPath); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "x.tar.gz")
		code, _, stderr := in.run("backup", "-o", out)
		if code != 1 || !strings.Contains(stderr, "nothing to back up") {
			t.Errorf("exit %d, stderr %q", code, stderr)
		}
		if _, err := os.Stat(out); err == nil {
			t.Error("an empty backup left an archive behind")
		}
	})
	t.Run("existing output is never overwritten", func(t *testing.T) {
		in := newOpsInstall(t, nil)
		out := filepath.Join(t.TempDir(), "x.tar.gz")
		in.writeFile(out, "do not clobber")
		code, _, _ := in.run("backup", "-o", out)
		if code != 1 {
			t.Errorf("exit = %d, want 1", code)
		}
		if got, _ := in.read(out); got != "do not clobber" {
			t.Errorf("backup overwrote the existing file: %q", got)
		}
	})
}

// TestRestoreRefusesTraversalThroughTheCommand drives a hostile archive through
// the real command: exit 1, nothing changed, no pre-restore copy made for an
// archive that was never accepted.
func TestRestoreRefusesTraversalThroughTheCommand(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.plant(in.fixtureFiles())
	in.plant(fixture{in.dbPath: "db-v1"})
	outside := filepath.Join(filepath.Dir(in.workDir), "escaped.txt")

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range []struct{ name, body string }{
		{support.ManifestEntry, `{"version":1}`},
		{"../escaped.txt", "pwned"},
		{"../../escaped.txt", "pwned"},
		{support.EntryDatabase, "attacker-db"},
	} {
		header := &tar.Header{Name: e.name, Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(e.body))}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "hostile.tar.gz")
	if err := os.WriteFile(archive, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := in.run("restore", archive)
	if code != 1 || !strings.Contains(stderr, "nothing was changed") {
		t.Fatalf("exit %d, stderr %q; want exit 1 and nothing changed", code, stderr)
	}
	if got, _ := in.read(in.dbPath); got != "db-v1" {
		t.Errorf("database = %q: a hostile archive changed the install", got)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Error("the archive wrote outside the install")
	}
	left, err := filepath.Glob(filepath.Join(filepath.Dir(in.dbPath), "*restore*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("a refused archive produced a pre-restore copy: %v", left)
	}
}

func TestRestoreOnAFreshHostKeepsNoPreRestoreCopy(t *testing.T) {
	src := newOpsInstall(t, nil)
	src.plant(src.fixtureFiles())
	src.plantDatabase("ann")
	archive := filepath.Join(t.TempDir(), "seed-backup.tar.gz")
	if code, _, stderr := src.run("backup", "-o", archive); code != 0 {
		t.Fatalf("backup exit = %d (stderr %q)", code, stderr)
	}

	// The backup's config names where its files go; the new machine has none there.
	dst := newOpsInstall(t, nil)
	dst.dbPath = src.dbPath
	for _, path := range []string{dst.configPath, src.dbPath, src.certFile, src.keyFile} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	code, stdout, stderr := dst.run("restore", archive)
	if code != 0 {
		t.Fatalf("exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	if strings.Contains(stdout, "pre-restore") {
		t.Errorf("restore claimed to keep a copy of nothing:\n%s", stdout)
	}
	if got := dst.accounts(); got != "ann:hash-ann:true" {
		t.Errorf("accounts on a fresh host = %q", got)
	}
}
