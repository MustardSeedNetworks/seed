package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/redact"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

const (
	secretJWT       = "jwt-SENTINEL-6f1c2d9a"
	secretHash      = "$2a$12$SENTINELPASSWORDHASHxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"
	secretClient    = "client-secret-SENTINEL-77aa"
	secretNVD       = "nvd-key-SENTINEL-1234abcd"
	secretCommunity = "community-SENTINEL-snmp"
	secretKeyring   = "keyring-SENTINEL-bytes-9981"
	secretTLSKey    = "TLSKEY-SENTINEL-material"
	secretDB        = "database-SENTINEL-row"
	secretEnvKey    = "env-keyring-SENTINEL-4455"
	secretBearer    = "bearerSENTINELtokenvalue123"
	secretWebhook   = "T0SENTINEL/B1SENTINEL/webhook"
	secretUndoneLog = "undone-log-SENTINEL-line"
	secretAside     = "set-aside-SENTINEL-value"
)

func TestSupportBundleNeverCarriesSecrets(t *testing.T) {
	in := newOpsInstall(t, func(doc map[string]any) {
		setPath(doc, "auth.jwt_secret", secretJWT)
		setPath(doc, "auth.default_password_hash", secretHash)
		setPath(doc, "security.vulnerability_scanning.nvd_api_key", secretNVD)
		setPath(doc, "auth.sso.providers", []any{
			map[string]any{"name": "okta", "client_secret": secretClient, "enabled": true},
		})
		setPath(doc, "alerts.trap.community", secretCommunity)
	})
	t.Setenv(keyringEnv, secretEnvKey)
	in.writeFile(in.keyringPath(), secretKeyring)
	for _, name := range []string{".unread-20270101T000000Z", ".backup.2027-01-01T00-00-00.000000000"} {
		in.writeFile(in.configPath+name, `{"version": 99, "password": "`+secretAside+`"}`)
	}
	in.writeFile(in.keyFile, "-----BEGIN PRIVATE KEY-----\n"+secretTLSKey+"\n-----END PRIVATE KEY-----\n")
	in.writeFile(in.dbPath, secretDB)
	in.plantUndoneLog()
	in.writeFile(
		filepath.Join(filepath.Dir(in.dbPath), api.InterfaceInUseFile),
		`{"at":"2026-11-21T08:00:00Z","interface":"eth7"}`,
	)
	in.writeFile(in.logFile, strings.Join([]string{
		"time=2026-11-21 level=INFO msg=\"Seed starting\" port=8443",
		"time=2026-11-21 level=WARN msg=\"auth failed\" jwt=" + secretJWT,
		"time=2026-11-21 level=INFO msg=\"snmp poll\" community=" + secretCommunity + " target=10.1.1.1",
		"time=2026-11-21 level=DEBUG msg=\"request\" Authorization: Bearer " + secretBearer,
		"time=2026-11-21 level=ERROR msg=\"keyring\" value=" + secretEnvKey,
		"-----BEGIN PRIVATE KEY-----", secretTLSKey, "-----END PRIVATE KEY-----",
		`time=2026-11-21 level=ERROR msg="alert delivery failed" error="post alert 7: Post \"https://h.example/` +
			secretWebhook + `\": failed to parse Location header \"https://h:x/` + secretWebhook + `\""`,
		`{"level":"ERROR","error":"post alert 8: Post \"https://h.example/` + secretWebhook + `\": EOF"}`,
		"time=2026-11-21 level=INFO msg=\"done\"",
	}, "\n")+"\n")

	out := filepath.Join(t.TempDir(), "bundle.tar.gz")
	code, stdout, stderr := in.run("support-bundle", "-o", out)
	if code != 0 {
		t.Fatalf("exit = %d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	files := readTarGz(t, out)

	want := []string{
		"manifest.json", "config.json", "daemon.json", "platform.txt", "logs/seed.log",
		api.InterfaceInUseFile,
	}
	slices.Sort(want)
	if got := keys(files); !slices.Equal(got, want) {
		t.Errorf("the bundle holds %v, want %v", got, want)
	}
	if noted := files[api.InterfaceInUseFile]; !strings.Contains(noted, "eth7") ||
		!strings.Contains(noted, "2026-11-21") {
		t.Errorf("%s = %q, want the interface and its time", api.InterfaceInUseFile, noted)
	}
	everything := files.all()
	for name, secret := range map[string]string{
		"jwt secret": secretJWT, "password hash": secretHash, "sso client secret": secretClient,
		"nvd api key": secretNVD, "trap community": secretCommunity, "keyring file": secretKeyring,
		"tls private key": secretTLSKey, "database": secretDB, "keyring env override": secretEnvKey,
		"bearer token": secretBearer, "webhook address": secretWebhook,
		"undone release's log": secretUndoneLog, "settings file set aside": secretAside,
	} {
		if strings.Contains(everything, secret) {
			t.Errorf("the bundle carries the %s (%q)", name, secret)
		}
	}
	if !strings.Contains(files["config.json"], redact.Placeholder) {
		t.Error("config.json shows no sign that anything was redacted")
	}
	if !strings.Contains(files["config.json"], `"okta"`) {
		t.Error("redaction removed the non-secret SSO provider name")
	}
	if !strings.Contains(files["logs/seed.log"], "Seed starting") ||
		!strings.Contains(files["logs/seed.log"], "post alert 7: ") ||
		!strings.Contains(files["logs/seed.log"], "10.1.1.1") {
		t.Errorf("scrubbing removed the log's ordinary content:\n%s", files["logs/seed.log"])
	}
	var manifest bundleManifest
	if err := json.Unmarshal([]byte(files["manifest.json"]), &manifest); err != nil {
		t.Fatalf("manifest.json: %v", err)
	}
	if manifest.OS != runtime.GOOS || manifest.Arch != runtime.GOARCH || !manifest.ConfigFound || !manifest.LogFound {
		t.Errorf("manifest = %+v", manifest)
	}

	if code, _, _ = in.run("support-bundle", "-o", out); code != 1 {
		t.Errorf("overwriting an existing bundle exited %d, want 1", code)
	}
}

func TestSupportBundleSaysThatSeedIsStarting(t *testing.T) {
	in := newOpsInstall(t, nil)
	in.holdLockStarting("updating the database, step 2 of 3")
	out := filepath.Join(t.TempDir(), "bundle.tar.gz")
	if code, _, stderr := in.run("support-bundle", "-o", out); code != 0 {
		t.Fatalf("exit = %d, stderr %q", code, stderr)
	}
	daemon := readTarGz(t, out)["daemon.json"]
	if !strings.Contains(daemon, `"starting": "updating the database, step 2 of 3"`) {
		t.Errorf("daemon.json does not say so:\n%s", daemon)
	}
}

func TestSupportBundleOnAHostWhereSeedNeverRan(t *testing.T) {
	in := newOpsInstall(t, nil)
	if err := os.Remove(in.configPath); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "bundle.tar.gz")
	code, _, stderr := in.run("support-bundle", "-o", out)
	if code != 0 {
		t.Fatalf("exit = %d, stderr %q", code, stderr)
	}
	files := readTarGz(t, out)
	if _, ok := files["config.json"]; ok {
		t.Error("a bundle invented a config for a host with none")
	}
	if _, ok := files["manifest.json"]; !ok {
		t.Error("a bundle without a config or log still owes support the manifest")
	}
}

// Support is asked about just these hosts, so the bundle is written all the
// same. A credential under a misspelled name is not recognised as one.
func TestSupportBundleWithAConfigThatCannotBeUsed(t *testing.T) {
	const secret = "misspelled-SENTINEL-value"
	for _, tc := range []struct {
		name    string
		config  func(in *opsInstall) string
		problem string
		logged  string
		wantLog bool
	}{
		{
			name: "a misspelled setting",
			config: func(in *opsInstall) string {
				raw, _ := in.read(in.configPath)
				return strings.Replace(raw, "{", `{"jwt_secrt": "`+secret+`",`, 1)
			},
			problem: "jwt_secrt",
			wantLog: true,
		},
		{
			name:    "not JSON",
			config:  func(*opsInstall) string { return `{"auth": {"jwt_secret": "` + secret + `",}` },
			problem: "invalid character",
		},
		{
			name: "of a later version",
			config: func(*opsInstall) string {
				return `{"version": 99, "of_a_later_version": "` + secret + `"}`
			},
			problem: "later version",
			logged:  secret + "\n",
		},
		{
			name: "of a later version that this one may read",
			config: func(in *opsInstall) string {
				raw, _ := in.read(in.configPath)
				doc := map[string]any{}
				if err := json.Unmarshal([]byte(raw), &doc); err != nil {
					t.Fatal(err)
				}
				doc["version"], doc["readable_from"], doc["of_a_later_version"] = 99, 2, secret
				later, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				return string(later)
			},
			problem: "a later version of Seed saved it",
			logged:  secret + "\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := newOpsInstall(t, func(doc map[string]any) { setPath(doc, "logging.file", "") })
			in.writeFile(in.configPath, tc.config(in))
			in.writeFile(in.logFile, "level=ERROR msg=\"cannot start\"\n"+tc.logged)
			out := filepath.Join(t.TempDir(), "bundle.tar.gz")
			code, _, stderr := in.run("support-bundle", "-o", out)
			if code != 0 || !strings.Contains(stderr, tc.problem) {
				t.Fatalf("exit = %d, stderr %q", code, stderr)
			}
			files := readTarGz(t, out)
			if _, ok := files["config.json"]; ok || strings.Contains(files.all(), secret) {
				t.Error("the bundle carries the config")
			}
			if _, ok := files["logs/seed.log"]; ok != tc.wantLog {
				t.Errorf("log in the bundle = %v, want %v", ok, tc.wantLog)
			}
			if !strings.Contains(files["manifest.json"], tc.problem) {
				t.Errorf("the manifest does not name the problem:\n%s", files["manifest.json"])
			}
		})
	}
}
