//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

// proofRelease offers newer as the release tag, and older as v98.0.0 to go back to.
type proofRelease struct{ tag, older, newer string }

func (p proofRelease) Latest(context.Context) (string, error) { return p.tag, nil }

func (p proofRelease) Open(context.Context, string, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

func (p proofRelease) Fetch(_ context.Context, _ release.Source, tag, asset, dir string) (string, error) {
	msi := p.newer
	if tag == "v98.0.0" {
		msi = p.older
	}
	data, err := os.ReadFile(msi)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return filepath.Join(dir, asset), root.WriteFile(asset, data, 0o600)
}

func (p proofRelease) Verify(string, string, string) error { return nil }

func proofFolder(t *testing.T, id *windows.KNOWNFOLDERID) string {
	t.Helper()
	dir, err := windows.KnownFolderPath(id, 0)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func proofRun(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(context.WithoutCancel(t.Context()), name, args...).CombinedOutput()
	if err != nil {
		t.Errorf("%s %q: %v: %s", name, args, err, out)
	}
	return string(out)
}

func proofSecure(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	proofRun(t, "icacls.exe", dir, "/inheritance:r",
		"/grant", "*S-1-5-18:(OI)(CI)F", "/grant", "*S-1-5-32-544:(OI)(CI)F")
	proofRun(t, "icacls.exe", dir, "/setowner", "*S-1-5-32-544", "/T")
}

const proofStep = "PROOF_STEP"

type proofed struct{ older, newer, exe, config, data string }

func (p proofed) marker() string { return filepath.Join(p.data, "marker.txt") }

func proofLayout(t *testing.T) layout {
	t.Helper()
	cmd := new(cobra.Command)
	addWorkDirFlag(cmd)
	l, err := resolveLayout(new(cliState), cmd)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// state says what an administrator would find.
func (p proofed) state(t *testing.T, when string) (string, bool) {
	t.Helper()
	l := proofLayout(t)
	var running string
	for end := time.Now().Add(90 * time.Second); running == "" && time.Now().Before(end); time.Sleep(time.Second) {
		if status, err := l.queryDaemon(t.Context()); err == nil && status.Running && status.Error == "" {
			running = status.Version
		}
	}
	installed := strings.TrimSpace(proofRun(t, p.exe, "version"))
	kept, _ := os.ReadFile(p.marker())
	status, _ := os.ReadFile(filepath.Join(p.data, "update-status.json"))
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(p.data), ".seed-update*"))
	unfinished := update.Unfinished(api.UpdateProduct(), p.data, securedir.Options{ExtraTrustedSIDs: proofSIDs(t)})
	t.Logf("%s: runs %q, installed %.60q, database %s, marker %q, unfinished %v\nstatus %s\nleft %q",
		when, running, installed, l.DBPath, kept, unfinished, status, left)
	return running, unfinished
}

// proofSIDs is the account that cut the update off, which the first step wrote down.
func proofSIDs(t *testing.T) []string {
	t.Helper()
	sid, err := os.ReadFile("../../dist/sid")
	if err != nil {
		t.Fatal(err)
	}
	return []string{string(sid)}
}

func (p proofed) update(t *testing.T, tag, running string, args update.Args) error {
	t.Helper()
	l := proofLayout(t)
	if !strings.EqualFold(filepath.Dir(l.DBPath), p.data) {
		t.Fatalf("the update works on %s, want %s", l.DBPath, p.data)
	}
	var out bytes.Buffer
	cli := updateCLI(l, &out, &out) // as runUpdateCommand does
	cli.Running = running
	cli.SetupComplete = func() (bool, error) { return true, nil }
	extend := (&updateAccess{layout: l, log: cli.Log}).extend
	cli.Extend = func(ctx context.Context, u *update.Updater) func() error {
		method, err := update.Detect(ctx, update.ExecRunner, api.UpdateProduct(), "windows", p.exe)
		if err != nil {
			t.Fatal(err)
		}
		u.Method = method
		if os.Getenv(proofStep) == "cut" && os.Getenv("PROOF_AT") == "running" {
			health := u.Health
			u.Health = func(ctx context.Context, want string) error {
				if healthErr := health(ctx, want); healthErr != nil {
					return healthErr
				}
				proofCutNow("the new release runs, and the update has yet to say so")
				return nil
			}
		}
		u.Source, u.Verifier = proofRelease{tag, p.older, p.newer}, proofRelease{tag, p.older, p.newer}
		return extend(ctx, u)
	}
	err := cli.Run(t.Context(), args)
	t.Logf("update %+v to %s: %v\n%s", args, tag, err, out.String())
	return err
}

// version is what the installed program says it is, which runs the command.
func (p proofed) version(t *testing.T) string {
	t.Helper()
	out := strings.Fields(proofRun(t, p.exe, "version"))
	return out[len(out)-1]
}

func (p proofed) cutOff(t *testing.T) {
	account, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile("../../dist/sid", []byte(account.User.Sid.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	proofRun(t, "msiexec.exe", "/i", p.older, "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0")
	l := proofLayout(t)
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		if status, queryErr := l.queryDaemon(t.Context()); queryErr == nil && status.Running && status.Error == "" {
			break
		}
	}
	proofService(t, "Stop-Service")
	proofSecure(t, filepath.Dir(p.data))
	proofSecure(t, p.data)
	raw, err := os.ReadFile(l.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err = json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	section, ok := cfg["database"].(map[string]any)
	if !ok {
		section = map[string]any{}
		cfg["database"] = section
	}
	section["path"] = filepath.Join(p.data, "seed.db")
	if raw, err = json.MarshalIndent(cfg, "", "  "); err != nil {
		t.Fatal(err)
	}
	// Written in place, so the file keeps its owner and rights.
	if err = os.WriteFile(l.ConfigPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p.marker(), []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	proofRun(t, "icacls.exe", filepath.Dir(p.data), "/setowner", "*S-1-5-32-544", "/T")
	proofService(t, "Start-Service")
	if running, _ := p.state(t, "before"); running != "98.0.0" {
		t.Fatal("the service does not run on its moved data")
	}
	// The package says 99.0.0, so the update waits for 99.0.1 until it is cut off.
	if os.Getenv("PROOF_AT") == "stopped" {
		go p.cutWhenStopped(t)
	}
	t.Fatalf("the update ended: %v", p.update(t, "v99.0.0", "98.0.0", update.Args{}))
}

func proofCutNow(where string) {
	_, _ = os.Stdout.WriteString("cut: " + where + "\n")
	os.Exit(0)
}

func (p proofed) cutWhenStopped(t *testing.T) {
	manager, err := mgr.Connect()
	if err != nil {
		t.Error(err)
		return
	}
	for ; ; time.Sleep(5 * time.Millisecond) {
		service, openErr := manager.OpenService(api.UpdateProduct().WindowsService)
		if openErr != nil {
			continue
		}
		status, queryErr := service.Query()
		_ = service.Close()
		if queryErr == nil && status.State == svc.Stopped {
			proofCutNow("the service has just stopped")
		}
	}
}

func proofService(t *testing.T, verb string) {
	t.Helper()
	proofRun(t, "powershell.exe", "-NoProfile", "-Command", verb+" "+api.UpdateProduct().WindowsService)
}

func TestProofCut(t *testing.T) {
	step := os.Getenv(proofStep)
	if step == "" {
		t.Skip("a step of the proof")
	}
	if err := securedir.OwnFilesAsAdministrators(); err != nil { // as main does
		t.Fatal(err)
	}
	older, olderErr := filepath.Abs("../../dist/older.msi")
	newer, newerErr := filepath.Abs("../../dist/newer.msi")
	if olderErr != nil || newerErr != nil {
		t.Fatal(olderErr, newerErr)
	}
	p := proofed{
		older: older, newer: newer,
		exe: filepath.Join(proofFolder(t, windows.FOLDERID_ProgramFiles),
			api.UpdateProduct().WindowsPackage.InstallDir, "seed.exe"),
		data: filepath.Join(proofFolder(t, windows.FOLDERID_ProgramData), "OwnPlace", "data"),
	}
	switch step {
	case "cut":
		p.cutOff(t)
	case "settle":
		_ = p.update(t, "v99.0.0", p.version(t), update.Args{Settle: true})
	case "again":
		_ = p.update(t, "v99.0.0", p.version(t), update.Args{})
	case "boot": // the service starts with Windows
		_ = exec.CommandContext(t.Context(), "sc.exe", "start", api.UpdateProduct().WindowsService).Run()
	}
	p.state(t, "after "+step)
}
