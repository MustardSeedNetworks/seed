//go:build windows

package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"io/fs"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/instance"
	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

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

// proofCertificate writes c.pem and k.pem into dir.
func proofCertificate(t *testing.T, dir string) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "own"}, DNSNames: []string{"own.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, private.Public(), private)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]*pem.Block{
		"c.pem": {Type: "CERTIFICATE", Bytes: der}, "k.pem": {Type: "PRIVATE KEY", Bytes: keyDER},
	} {
		if err = os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// proofTree names every file below dir, with its content's size and time.
func proofTree(t *testing.T, dir string) []string {
	t.Helper()
	var all []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		all = append(all, path+" "+info.ModTime().Format(time.RFC3339Nano))
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	return all
}

// A real update, with the certificate and the data directory set for the service
// alone: dist/older.msi is this build as 98.0.0 and dist/newer.msi as 99.0.0.
func TestProofServiceSettings(t *testing.T) {
	older, olderErr := filepath.Abs("../../dist/older.msi")
	newer, newerErr := filepath.Abs("../../dist/newer.msi")
	if olderErr != nil || newerErr != nil {
		t.Fatal(olderErr, newerErr)
	}
	if _, err := os.Stat(newer); err != nil {
		t.Skip("no packages")
	}
	if err := securedir.OwnFilesAsAdministrators(); err != nil { // as main does
		t.Fatal(err)
	}
	p := proofProduct(t)
	p.older, p.newer = older, newer
	p.exe = filepath.Join(
		proofFolder(t, windows.FOLDERID_ProgramFiles), p.product.WindowsPackage.InstallDir, p.product.Name+".exe",
	)
	proofRun(t, "msiexec.exe", "/i", older, "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0")
	p.waitForFirstStart(t)
	p.control(t, "Stop-Service")
	p.giveItsOwnPlace(t)
	p.control(t, "Start-Service")
	p.runs(t, "before", "98.0.0")
	packaged := proofTree(t, p.packaged)

	// The package says 99.0.0, so an update that wants 99.0.1 is undone.
	if err := p.install(t, "v99.0.1"); !errors.Is(err, update.ErrRolledBack) {
		t.Errorf("an update that has to be undone = %v", err)
	}
	p.runs(t, "undone, service was running", "98.0.0")

	p.control(t, "Stop-Service")
	if err := p.install(t, "v99.0.1"); !errors.Is(err, update.ErrRolledBack) {
		t.Errorf("an update that has to be undone, with the service stopped = %v", err)
	}
	p.control(t, "Start-Service")
	p.runs(t, "undone, service was stopped", "98.0.0")

	p.control(t, "Stop-Service")
	if err := p.install(t, "v99.0.0"); err != nil {
		t.Errorf("the update with the service stopped: %v", err)
	}
	p.control(t, "Start-Service")
	p.runs(t, "updated, service was stopped", "99.0.0")
	// The package registers the service anew and starts it, before the update gives it
	// its settings back.
	t.Logf("the package's own directory:\nbefore %q\nafter  %q", packaged, proofTree(t, p.packaged))
}

// proofCut is set by the steps of the job that cuts an update off.
const proofCut = "PROOF_CUT"

func proofReady(t *testing.T, step string) *proofed {
	t.Helper()
	if os.Getenv(proofCut) != step {
		t.Skip("another step of the proof")
	}
	if err := securedir.OwnFilesAsAdministrators(); err != nil {
		t.Fatal(err)
	}
	older, olderErr := filepath.Abs("../../dist/older.msi")
	newer, newerErr := filepath.Abs("../../dist/newer.msi")
	if olderErr != nil || newerErr != nil {
		t.Fatal(olderErr, newerErr)
	}
	p := proofProduct(t)
	p.older, p.newer = older, newer
	p.exe = filepath.Join(
		proofFolder(t, windows.FOLDERID_ProgramFiles), p.product.WindowsPackage.InstallDir, p.product.Name+".exe",
	)
	return p
}

// environment is the service's own, and whether the service is registered whole.
func (p *proofed) registered() ([]string, bool) {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Services\`+p.product.WindowsService, registry.QUERY_VALUE)
	if err != nil {
		return nil, false
	}
	defer key.Close()
	_, _, err = key.GetStringValue("ImagePath")
	env, _, _ := key.GetStringsValue("Environment")
	return env, err == nil
}

// recorded says whether an update's folder is on record for the service.
func (p *proofed) recorded() bool {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SOFTWARE\MustardSeedNetworks\`+p.product.WindowsService, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer key.Close()
	_, _, err = key.GetStringValue("UpdateFolder")
	return err == nil
}

// The run ends as in a power cut, just after the old package, on its way back, has
// registered the service without its settings. The new one leaves them.
func TestProofCutWithoutSettings(t *testing.T) {
	p := proofReady(t, "cut")
	proofRun(t, "msiexec.exe", "/i", p.older, "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0")
	p.waitForFirstStart(t)
	p.control(t, "Stop-Service")
	p.giveItsOwnPlace(t)
	p.control(t, "Start-Service")
	p.runs(t, "before", "98.0.0")
	go func() { t.Errorf("the update ended: %v", p.install(t, "v99.0.1")) }()
	for end := time.Now().Add(8 * time.Minute); time.Now().Before(end) && !t.Failed(); time.Sleep(time.Millisecond) {
		if env, whole := p.registered(); whole && len(env) == 0 {
			_, _ = os.Stdout.WriteString("cut: the service is registered without its settings\n")
			os.Exit(0)
		}
	}
	t.Fatal("the service never lost its settings")
}

func TestProofSettleAsSystem(t *testing.T) {
	p := proofReady(t, "settle")
	p.moved = p.data(filepath.Join(proofFolder(t, windows.FOLDERID_ProgramData), "OwnPlace"))
	env, whole := p.registered()
	t.Logf("after the cut: registered %v, settings %q", whole, env)
	out, _ := exec.CommandContext(t.Context(), "reg.exe", "query", `HKLM\SOFTWARE\MustardSeedNetworks`, "/s", "/reg:64").
		CombinedOutput()
	t.Logf("recorded: %s", out)
	if len(env) > 0 {
		t.Error("the service has its settings, so this is another cut")
	}
	version := strings.Fields(proofRun(t, p.exe, "version"))
	installed := version[len(version)-1]
	t.Logf("installed: %s", installed)
	cli, err := p.cli(new(bytes.Buffer), installed)
	if !strings.EqualFold(cli.DataDir, p.moved) || err != nil {
		t.Errorf("the update works on %s (%v)", cli.DataDir, err)
	}
	t.Logf("settled: %v", p.update(t, "v99.0.1", installed, update.Args{Settle: true}))
	p.runs(t, "after the restart", "98.0.0")
	env, _ = p.registered()
	t.Logf("settings again: %q", env)
	if len(env) == 0 {
		t.Error("the service has no settings")
	}
	if p.recorded() {
		t.Error("the record is still there")
	}
	t.Logf("settled again: %v", p.update(t, "v99.0.1", "98.0.0", update.Args{Settle: true}))
	p.runs(t, "at the end", "98.0.0")
}

// The cut-off update is not finished. The product is removed with its data, and
// installed again, so its service is on the package's directory.
func TestProofUninstallForgets(t *testing.T) {
	p := proofReady(t, "uninstall")
	record := `HKLM\SOFTWARE\MustardSeedNetworks\` + p.product.WindowsService
	t.Logf("before: %s", proofRun(t, "reg.exe", "query", record, "/reg:64"))
	p.uninstalled = true
	proofRun(t, "msiexec.exe", "/x", p.older, "/qn", "/norestart", "PURGE=1")
	if p.recorded() {
		t.Error("the record is still there")
	}
	left, _ := filepath.Glob(filepath.Join(proofFolder(t, windows.FOLDERID_ProgramData), "OwnPlace", ".*"))
	t.Logf("the moved data and the update's folder are still there: %q", left)
	proofRun(t, "msiexec.exe", "/i", p.older, "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0")
	p.waitForFirstStart(t)
	cli, err := p.cli(new(bytes.Buffer), "98.0.0")
	if err != nil || !strings.HasPrefix(strings.ToLower(cli.DataDir), strings.ToLower(p.packaged)) {
		t.Fatalf("the update works on %s (%v), want the package's %s", cli.DataDir, err, p.packaged)
	}
	p.moved = cli.DataDir
	if err = os.WriteFile(p.marker(), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.runs(t, "installed again", "98.0.0")
	if err = p.install(t, "v99.0.0"); err != nil {
		t.Errorf("the next update: %v", err)
	}
	p.runs(t, "updated", "99.0.0")
}

func (p *proofed) control(t *testing.T, verb string) {
	t.Helper()
	proofRun(t, "powershell.exe", "-NoProfile", "-Command", verb+" "+p.product.WindowsService)
}

func (p *proofed) marker() string { return filepath.Join(p.moved, "marker.txt") }

// giveItsOwnPlace sets a certificate and a data directory for the service alone.
func (p *proofed) giveItsOwnPlace(t *testing.T) {
	t.Helper()
	root := filepath.Join(proofFolder(t, windows.FOLDERID_ProgramData), "OwnPlace")
	certs := filepath.Join(root, "certs")
	proofSecure(t, root)
	proofSecure(t, certs)
	p.moved = p.data(root)
	if p.moved != p.packaged {
		proofSecure(t, p.moved)
	}
	proofCertificate(t, certs)
	if err := os.WriteFile(p.marker(), []byte("kept"), 0o600); err != nil {
		t.Fatal(err)
	}
	if p.prepare != nil {
		p.prepare(t, p.moved)
	}
	proofRun(t, "icacls.exe", root, "/setowner", "*S-1-5-32-544", "/T")
	registered, err := registry.OpenKey(
		registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Services\`+p.product.WindowsService, registry.SET_VALUE,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer registered.Close()
	own := p.environment(p.moved, filepath.Join(certs, "c.pem"), filepath.Join(certs, "k.pem"))
	if err = registered.SetStringsValue("Environment", own); err != nil {
		t.Fatal(err)
	}
}

// runs checks which version runs, and that it runs on the service's own directory.
func (p *proofed) runs(t *testing.T, when, version string) {
	t.Helper()
	dir := p.lockDir(p.moved)
	// The pin fails: only what the service recorded counts.
	health := update.ServiceHealth(dir, func() (string, error) { return "", errors.New("no certificate recorded") })
	says := health(t.Context(), version)
	for end := time.Now().Add(90 * time.Second); says != nil && time.Now().Before(end); time.Sleep(time.Second) {
		says = health(t.Context(), version)
	}
	holder, _, _ := instance.Probe(dir)
	kept, readErr := os.ReadFile(p.marker())
	t.Logf("%s: %s runs in %s (%v), certificate %.23s..., marker %q",
		when, version, p.moved, says, holder.Certificate, kept)
	if says != nil || readErr != nil || !strings.Contains(proofRun(t, p.exe, "version"), version) {
		t.Errorf("%s: %v, %v", when, says, readErr)
	}
}

// install runs the product's own update command on the package newer, which it is
// told is the release tag.
func (p *proofed) install(t *testing.T, tag string) error {
	t.Helper()
	return p.update(t, tag, "98.0.0", update.Args{})
}

func (p *proofed) update(t *testing.T, tag, running string, args update.Args) error {
	t.Helper()
	var out bytes.Buffer
	cli, err := p.cli(&out, running)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(cli.DataDir, p.moved) || cli.Blocked != nil {
		t.Fatalf("the update works on %s (%v), want %s", cli.DataDir, cli.Blocked, p.moved)
	}
	cli.SetupComplete = func() (bool, error) { return true, nil }
	extend := cli.Extend
	cli.Extend = func(ctx context.Context, u *update.Updater) func() error {
		method, detectErr := update.Detect(ctx, update.ExecRunner, p.product, "windows", p.exe)
		if detectErr != nil {
			t.Fatal(detectErr)
		}
		u.Method, u.Health = method, cli.DaemonHealth
		u.Source, u.Verifier = proofRelease{tag, p.older, p.newer}, proofRelease{tag, p.older, p.newer}
		if extend != nil {
			return extend(ctx, u)
		}
		return func() error { return nil }
	}
	err = cli.Run(t.Context(), args)
	status, _ := os.ReadFile(filepath.Join(p.moved, "update-status.json"))
	t.Logf("update to %s with method msi: %v\n%s\n%s", tag, err, out.String(), status)
	return err
}

// waitForFirstStart waits until the service that the package started has made
// its files.
func (p *proofed) waitForFirstStart(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(time.Second) {
		holder, held, err := instance.Probe(p.lockDir(p.packaged))
		if err == nil && held && holder.Certificate != "" {
			return
		}
	}
	t.Error("the installed service recorded no certificate")
}

type proofed struct {
	uninstalled       bool // the service has no settings of its own any more
	older, newer, exe string
	moved             string // the service's own data directory
	product           update.Product
	packaged          string // the data directory of a plain install
	data              func(root string) string
	prepare           func(t *testing.T, data string)
	environment       func(data, cert, key string) []string
	lockDir           func(data string) string
	cli               func(out io.Writer, running string) (update.CLI, error)
}

func proofProduct(t *testing.T) *proofed {
	t.Helper()
	packaged := filepath.Join(proofFolder(t, windows.FOLDERID_ProgramData), "Seed")
	return &proofed{
		product:  api.UpdateProduct(),
		packaged: packaged,
		data:     func(root string) string { return filepath.Join(root, "data") },
		prepare:  proofConfig(filepath.Join(packaged, "config", "seed.json")),
		environment: func(data, cert, key string) []string {
			return []string{
				"SEED_CONFIG_PATH=" + filepath.Join(data, "seed.json"),
				"SEED_TLS_CERT_FILE=" + cert, "SEED_TLS_KEY_FILE=" + key,
			}
		},
		lockDir: func(data string) string {
			if strings.HasPrefix(strings.ToLower(data), strings.ToLower(packaged)) {
				return filepath.Join(packaged, "config")
			}
			return data
		},
		// What runUpdateCommand does before it runs the update.
		cli: func(out io.Writer, running string) (update.CLI, error) {
			state, cmd := new(cliState), new(cobra.Command)
			addWorkDirFlag(cmd)
			ofService, blocked := readServiceSettings(state)
			l, err := resolveLayout(state, cmd)
			l.OfService = ofService
			cli := updateCLI(l, out, out)
			cli.Running, cli.Blocked = running, blocked
			cli.Extend = (&updateAccess{layout: l, log: cli.Log}).extend
			return cli, err
		},
	}
}

// proofConfig puts the packaged configuration into the service's own directory,
// with the database and the log there as well.
func proofConfig(packaged string) func(t *testing.T, data string) {
	return func(t *testing.T, data string) {
		t.Helper()
		raw, err := os.ReadFile(packaged)
		if errors.Is(err, fs.ErrNotExist) {
			raw, err = []byte("{}"), nil
		}
		if err != nil {
			t.Fatal(err)
		}
		var cfg map[string]any
		if err = json.Unmarshal(raw, &cfg); err != nil {
			t.Fatal(err)
		}
		for section, set := range map[string]map[string]string{
			"database": {"path": filepath.Join(data, "seed.db")},
			"logging":  {"file": filepath.Join(data, "seed.log")},
		} {
			values, ok := cfg[section].(map[string]any)
			if !ok {
				values = map[string]any{}
				cfg[section] = values
			}
			for key, value := range set {
				values[key] = value
			}
		}
		if raw, err = json.MarshalIndent(cfg, "", "  "); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(data, "seed.json"), raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
