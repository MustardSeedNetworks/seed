package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/truststore"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/config"
)

// writeFixtureCert generates a self-signed PEM cert in a tempdir and
// returns the file path together with the expected SHA-256 fingerprint
// (uppercase colon-separated).
func writeFixtureCert(t *testing.T) (string, string) {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	template := x509.Certificate{
		SerialNumber:          big.NewInt(99),
		Subject:               pkix.Name{CommonName: "seed-install-ca-test"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create certificate: %v", err)
	}
	var buf bytes.Buffer
	if encErr := pem.Encode(&buf, &pem.Block{Type: "CERTIFICATE", Bytes: der}); encErr != nil {
		t.Fatalf("pem encode: %v", encErr)
	}
	path := filepath.Join(t.TempDir(), "server.crt")
	if writeErr := os.WriteFile(path, buf.Bytes(), 0o600); writeErr != nil {
		t.Fatalf("write cert: %v", writeErr)
	}
	return path, truststore.Fingerprint(mustParseCert(t, der))
}

func TestInstallCACmdRegistered(t *testing.T) {
	state := newCLIState()
	initCommands(state)

	cmd, _, err := state.rootCmd.Find([]string{"install-ca"})
	if err != nil {
		t.Fatalf("install-ca subcommand not registered: %v", err)
	}
	if cmd.Name() != "install-ca" {
		t.Errorf("expected install-ca, got %q", cmd.Name())
	}

	// Required flags must exist.
	for _, name := range []string{"cert", "uninstall", "print-fingerprint"} {
		if cmd.Flag(name) == nil {
			t.Errorf("install-ca missing --%s flag", name)
		}
	}
}

func TestInstallCAHelpRuns(t *testing.T) {
	state := newCLIState()
	initCommands(state)

	state.rootCmd.SetArgs([]string{"install-ca", "--help"})
	state.rootCmd.SetOut(&bytes.Buffer{})
	state.rootCmd.SetErr(&bytes.Buffer{})
	if err := state.rootCmd.Execute(); err != nil {
		t.Fatalf("install-ca --help returned error: %v", err)
	}
}

func mustParseCert(t *testing.T, der []byte) *x509.Certificate {
	t.Helper()
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("parse certificate: %v", err)
	}
	return cert
}

// The fingerprint install-ca prints for --cert is the SHA-256 of that file's
// certificate, whatever directory the command runs from.
func TestInstallCAPrintFingerprintFromAnyDirectory(t *testing.T) {
	path, want := writeFixtureCert(t)
	t.Chdir(t.TempDir())

	var out bytes.Buffer
	err := installCACLI().Exec(t.Context(), &out, truststore.Flags{Cert: path, PrintFingerprint: true})
	if err != nil {
		t.Fatalf("install-ca --print-fingerprint: %v", err)
	}
	if got := strings.TrimSpace(out.String()); got != want {
		t.Errorf("fingerprint = %s, want %s", got, want)
	}
}

func TestInstallCAWithACertificateOfTheOperators(t *testing.T) {
	inConfig, want := writeFixtureCert(t)
	inEnv, wantEnv := writeFixtureCert(t)
	inService, wantService := writeFixtureCert(t)
	configPath := filepath.Join(t.TempDir(), "seed.json")
	cfg := config.DefaultConfig()
	cfg.Server.CertFile, cfg.Server.KeyFile = inConfig, filepath.Join(filepath.Dir(inConfig), "server.key")
	if err := cfg.Save(configPath); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		flag, env   string
		service     []string
		served, sum string
	}{
		"in the configuration":           {configPath, "", nil, inConfig, want},
		"the variables win":              {configPath, inEnv, nil, inEnv, wantEnv},
		"in the service's configuration": {"", "", []string{configPathEnv + "=" + configPath}, inConfig, want},
		"in the service's own settings": {
			"", "", []string{configPathEnv + "=" + configPath, certFileEnv + "=" + inService, keyFileEnv + "=/k"}, inService, wantService,
		},
	} {
		t.Run(name, func(t *testing.T) {
			ask := func(string) ([]string, error) { return tc.service, nil }
			run := func(flags truststore.Flags) (string, error) {
				t.Setenv(configPathEnv, "")
				t.Setenv(httpsPortEnv, "")
				t.Setenv(certFileEnv, tc.env)
				t.Setenv(keyFileEnv, tc.env)
				var out bytes.Buffer
				err := installCA(t.Context(), &out, &cliState{cfgFile: tc.flag}, flags, ask)
				return strings.TrimSpace(out.String()), err
			}
			if got, err := run(truststore.Flags{PrintFingerprint: true}); err != nil || got != tc.sum {
				t.Errorf("fingerprint = %q (%v), want the served certificate's %s", got, err, tc.sum)
			}
			for _, flags := range []truststore.Flags{{}, {NewCertificate: true}} {
				if _, err := run(flags); err == nil || !strings.Contains(err.Error(), "Seed serves "+tc.served) {
					t.Errorf("%+v: %v; want it refused, naming %s", flags, err, tc.served)
				}
			}
		})
	}
}

// What cannot be read is not taken for a Seed that serves its generated certificate.
func TestInstallCAThatCannotTellTheCertificate(t *testing.T) {
	t.Setenv(configPathEnv, "")
	path, want := writeFixtureCert(t)
	ask := func(string) ([]string, error) { return nil, fs.ErrPermission }
	var out bytes.Buffer
	for _, flags := range []truststore.Flags{{}, {NewCertificate: true}, {PrintFingerprint: true}} {
		err := installCA(t.Context(), &out, &cliState{}, flags, ask)
		if !isTruststoreError(err) || !strings.Contains(err.Error(), "Next: run the command") || out.Len() != 0 {
			t.Errorf("%+v: %v, printed %q; want it refused with a next step", flags, err, &out)
		}
	}
	err := installCA(t.Context(), &out, &cliState{}, truststore.Flags{Cert: path, PrintFingerprint: true}, ask)
	if err != nil || strings.TrimSpace(out.String()) != want {
		t.Errorf("--cert: printed %q (%v), want %s", &out, err, want)
	}

	t.Setenv(configPathEnv, t.TempDir()) // a directory is no configuration file
	if err = installCA(t.Context(), io.Discard, &cliState{}, truststore.Flags{}, ask); !isTruststoreError(err) {
		t.Errorf("a configuration that does not load: %v, want it refused", err)
	}
}

func isTruststoreError(err error) bool {
	refusal, ok := errors.AsType[*truststore.Error](err)
	return ok && strings.Contains(refusal.What, "cannot tell")
}

// Asking for two actions at once is a usage error, refused before the trust
// store or the certificate is touched.
func TestInstallCARefusesTwoActions(t *testing.T) {
	path, _ := writeFixtureCert(t)
	var out bytes.Buffer
	err := installCACLI().Exec(t.Context(), &out,
		truststore.Flags{Cert: path, Uninstall: true, PrintFingerprint: true})
	if !errors.Is(err, truststore.ErrUsage) {
		t.Fatalf("err = %v, want truststore.ErrUsage", err)
	}
	if out.Len() != 0 {
		t.Errorf("wrote %q, want nothing", out.String())
	}
}

// install-ca runs as root and makes what it finds a trusted root CA, so a
// certs/server.crt in the directory it happens to run from must never be the
// file it picks: the daemon may use the working directory, install-ca may not.
func TestCertLocatorNeverTrustsTheWorkingDirectory(t *testing.T) {
	planted, _ := writeFixtureCert(t)
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, "certs"), 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(planted)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(cwd, "certs", "server.crt"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	inCwd, err := filepath.Abs(filepath.Join("certs", "server.crt"))
	if err != nil {
		t.Fatal(err)
	}

	found, findErr := certLocator("").Find()
	if findErr == nil && found.CertPath == inCwd {
		t.Fatalf("install-ca would trust %s from the working directory", inCwd)
	}
	for _, tried := range found.Tried {
		if tried == inCwd {
			t.Errorf("install-ca looked in the working directory: %s", tried)
		}
	}

	// The daemon, by contrast, keeps using a pair it generated where it runs
	// when no service is installed on this host.
	skipIfServiceInstalled(t)
	if got := certLocator("").Resolve(); got.CertPath != inCwd {
		t.Errorf("daemon cert = %s, want %s", got.CertPath, inCwd)
	}
}

// Both the daemon and install-ca look in the installed service's directory
// for this OS, named as internal/paths names it.
func TestCertLocatorCandidatesAreTheServiceDirectory(t *testing.T) {
	want := map[string]string{
		"linux":  "/var/lib/seed/certs",
		"darwin": "/usr/local/seed/certs",
	}
	got := certLocator("").Candidates
	if runtime.GOOS == "windows" {
		if len(got) != 1 || !strings.HasSuffix(got[0], `\Seed\certs`) {
			t.Fatalf("candidates = %v, want %%ProgramData%%\\Seed\\certs", got)
		}
		return
	}
	if dir, ok := want[runtime.GOOS]; ok && (len(got) != 1 || got[0] != dir) {
		t.Fatalf("candidates = %v, want [%s]", got, dir)
	}
}

func TestServiceStartHint(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ goos, want string }{
		{"linux", "`sudo systemctl start seed`"},
		{"darwin", "`sudo launchctl kickstart system/com.seed`"},
		{"windows", "`Start-Service SeedNetworkDiagnostics`"},
		{"freebsd", "`sudo systemctl start seed`"},
	} {
		if got := serviceStartHint(tt.goos); !strings.Contains(got, tt.want) {
			t.Errorf("serviceStartHint(%s) = %q, want it to contain %q", tt.goos, got, tt.want)
		}
	}
}

// With no certificate anywhere, the error names every path tried and the
// next step, and never the working directory.
func TestInstallCANotFoundNamesWhereItLooked(t *testing.T) {
	skipIfServiceInstalled(t)
	t.Chdir(t.TempDir())
	err := truststore.PrintFingerprint(&bytes.Buffer{}, caOptions(""))
	if err == nil {
		t.Fatal("PrintFingerprint found a certificate on a host with none")
	}
	for _, want := range []string{"no certificate found", "Next:", "--cert"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

// skipIfServiceInstalled skips a test that assumes no seed service on this
// host: an installed service's directory, readable or not, takes precedence.
func skipIfServiceInstalled(t *testing.T) {
	t.Helper()
	for _, dir := range certLocator("").Candidates {
		if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
			t.Skipf("a seed service directory exists on this host (%s)", dir)
		}
	}
}

// The daemon serves from the installed service's directory whenever that
// directory exists, even before the service has generated a certificate or
// when this account cannot read it; only a host with no install falls back to
// the working directory.
func TestDaemonCertDir(t *testing.T) {
	withCert := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		cert, _ := writeFixtureCert(t)
		data, err := os.ReadFile(cert)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, httpserver.DefaultCertFileName), data, 0o600); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	cases := []struct {
		name      string
		candidate func(t *testing.T) string
		wantCwd   bool
	}{
		{"installed with a certificate", withCert, false},
		{"installed, no certificate yet", func(t *testing.T) string { return t.TempDir() }, false},
		{"not installed", func(t *testing.T) string { return filepath.Join(t.TempDir(), "absent") }, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			candidate := tt.candidate(t)
			cwd := t.TempDir()
			t.Chdir(cwd)
			want := candidate
			if tt.wantCwd {
				abs, err := filepath.Abs("certs")
				if err != nil {
					t.Fatal(err)
				}
				want = abs
			}
			got, err := daemonCertDir(httpserver.Locator{Candidates: []string{candidate}}, runtime.GOOS)
			if err != nil {
				t.Fatalf("daemonCertDir: %v", err)
			}
			if got != want {
				t.Errorf("daemonCertDir = %s, want %s", got, want)
			}
		})
	}
}

// A daemon that cannot read the installed directory tells the operator which
// path and what to run, instead of a bare wrapped error.
func TestStartupFailureClassifiesPathPermission(t *testing.T) {
	t.Parallel()
	err := fmt.Errorf("https server: %w",
		&fs.PathError{Op: "open", Path: "/var/lib/seed/certs/server.key", Err: fs.ErrPermission})
	got := startupFailure(err).Error()
	for _, want := range []string{"/var/lib/seed/certs/server.key", "permission denied", "Next step:"} {
		if !strings.Contains(got, want) {
			t.Errorf("startupFailure = %q, want it to contain %q", got, want)
		}
	}
}

// A hand-run daemon that cannot read the installed directory stops with the
// directory and the next step instead of minting a certificate where it runs.
func TestDaemonCertDirUnreadableInstall(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs a Unix account that directory permissions apply to")
	}
	installed := t.TempDir()
	if err := os.Chmod(installed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(installed, 0o700) })
	t.Chdir(t.TempDir())

	_, err := daemonCertDir(httpserver.Locator{Candidates: []string{installed}}, "linux")
	if err == nil {
		t.Fatal("daemonCertDir fell back to the working directory")
	}
	for _, want := range []string{installed, "cannot read", "Next step:", "`sudo systemctl start seed`"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
}

// install-ca trusts exactly the certificate seed's listener generates for this
// host and refuses any other, so the options it passes roots must be the
// listener's own: a certificate generated with them passes the trust-anchor
// check, a look-alike self-signed CA does not.
func TestInstallCATrustsOnlySeedsGeneratedCertificate(t *testing.T) {
	dir := t.TempDir()
	certPath := filepath.Join(dir, httpserver.DefaultCertFileName)
	_, err := httpserver.EnsureCertificate(nil, certPath,
		filepath.Join(dir, httpserver.DefaultKeyFileName), api.SelfSignedCertOptions())
	if err != nil {
		t.Fatalf("EnsureCertificate: %v", err)
	}
	own, err := truststore.ValidateCertFile(certPath)
	if err != nil {
		t.Fatalf("ValidateCertFile: %v", err)
	}
	if err = httpserver.CheckTrustAnchor(own, caOptions("").Cert); err != nil {
		t.Errorf("seed's own certificate is refused: %v", err)
	}

	foreign, _ := writeFixtureCert(t)
	data, err := os.ReadFile(foreign)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		t.Fatal("fixture is not PEM")
	}
	if err = httpserver.CheckTrustAnchor(mustParseCert(t, block.Bytes), caOptions("").Cert); err == nil {
		t.Error("a self-signed CA that is not seed's passes the trust-anchor check")
	}
}

// install-ca and uninstall share one record of what was trusted, kept out of
// the certificate directory the service account owns, so uninstall removes
// only the root install-ca trusted.
func TestInstallCARecordsWhatItTrusts(t *testing.T) {
	opts := caOptions("")
	want := truststore.RecordDir(serviceDirNames())
	if opts.Record.Dir != want {
		t.Fatalf("Record.Dir = %q, want %q", opts.Record.Dir, want)
	}
	if want == "" {
		t.Skip("no trust record directory on " + runtime.GOOS)
	}
	for _, dir := range httpserver.ServiceCertDirs(serviceDirNames()) {
		if rel, err := filepath.Rel(dir, want); err == nil && !strings.HasPrefix(rel, "..") {
			t.Errorf("record %s is inside the certificate directory %s", want, dir)
		}
	}
}

// An explicit --cert-dir is the directory the daemon serves from even when the
// service is installed: a test run keeps its own certificate and never reads,
// or fails on, the installed root-owned directory.
func TestDaemonCertDirFlagOverridesInstalledService(t *testing.T) {
	installed := t.TempDir()
	if err := os.WriteFile(filepath.Join(installed, httpserver.DefaultCertFileName), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(t.TempDir(), "certs")

	got, err := daemonCertDir(httpserver.Locator{Dir: own, Candidates: []string{installed}}, "darwin")
	if err != nil {
		t.Fatalf("daemonCertDir: %v", err)
	}
	if got != own {
		t.Errorf("daemonCertDir = %s, want %s", got, own)
	}
}

// --cert-dir belongs to the daemon alone: install-ca keeps resolving the
// installed service's certificate, so the flag cannot redirect what it trusts.
func TestCertDirFlagIsLocalToServingCommands(t *testing.T) {
	state := newCLIState()
	initCommands(state)

	if state.rootCmd.Flags().Lookup("cert-dir") == nil {
		t.Error("root command has no --cert-dir")
	}
	for _, cmd := range state.rootCmd.Commands() {
		has := cmd.Flags().Lookup("cert-dir") != nil || cmd.InheritedFlags().Lookup("cert-dir") != nil
		if want := cmd.Name() == "serve"; has != want {
			t.Errorf("%s: has --cert-dir = %v, want %v", cmd.Name(), has, want)
		}
	}
}

// install-ca trusts what the service account owns, so the account it names has
// to be the one the packaged service runs as.
func TestCertLocatorNamesTheServiceAccount(t *testing.T) {
	unit, err := os.ReadFile(filepath.Join("..", "..", "deploy", "deb", "seed.service"))
	if err != nil {
		t.Fatal(err)
	}
	account := certLocator("").ServiceAccount
	if !strings.Contains(string(unit), "\nUser="+account+"\n") {
		t.Errorf("ServiceAccount %q is not the unit's User=", account)
	}
}
