package config_test

// migrate_removed_test.go pins the upgrade path: a config written by a real
// released version must still start the daemon.
//
// Config.UnmarshalJSON disallows unknown fields on purpose, and seed.service is
// Restart=on-failure, so a key the current schema has dropped does not degrade —
// it crash-loops an install the operator cannot reach, because the daemon never
// comes up. #377 was one instance of this; every schema removal is another.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// v0200Fixture is generated from the v0.200.0 tag, not written by hand — a
// hand-written one would only prove that the keys someone remembered are
// handled. Regenerate with:
//
//	git worktree add /tmp/seed-v0200 --detach v0.200.0
//	# a main() that prints json.MarshalIndent(config.DefaultConfig())
//
// then blank auth.default_password_hash and every *_secret / *_api_key before
// committing it.
const v0200Fixture = "testdata/config-v0.200.0.json"

func TestLoadConfigFromV0200(t *testing.T) {
	cfg, err := config.Load(v0200Fixture)
	if err != nil {
		t.Fatalf("a config written by v0.200.0 must still load: %v", err)
	}

	// The fixture is version 1; Load brings it to the current schema.
	if cfg.Version != config.ConfigVersion {
		t.Errorf("Version = %d after load, want %d", cfg.Version, config.ConfigVersion)
	}

	// Settings the release did carry must survive the migration rather than
	// being reset to defaults along with the removed ones.
	var raw map[string]any
	data, readErr := os.ReadFile(v0200Fixture)
	if readErr != nil {
		t.Fatalf("read fixture: %v", readErr)
	}
	if unmarshalErr := json.Unmarshal(data, &raw); unmarshalErr != nil {
		t.Fatalf("parse fixture: %v", unmarshalErr)
	}
	server, _ := raw["server"].(map[string]any)
	wantPort, _ := server["port"].(float64)
	if cfg.Server.Port != int(wantPort) {
		t.Errorf("Server.Port = %d, want %d from the fixture", cfg.Server.Port, int(wantPort))
	}
}

// TestLoadConfigRejectsUnknownKey is the other half: the removal table must not
// turn the strict decode into a shrug. A key nobody removed is still fatal.
func TestLoadConfigRejectsUnknownKey(t *testing.T) {
	data, err := os.ReadFile(v0200Fixture)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var document map[string]any
	if unmarshalErr := json.Unmarshal(data, &document); unmarshalErr != nil {
		t.Fatalf("parse fixture: %v", unmarshalErr)
	}

	// A plausible misspelling of a real key, not a removed one.
	document["netwrokDiscovery"] = map[string]any{"enabled": true}

	corrupted, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatalf("re-encode fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "typo.json")
	if writeErr := os.WriteFile(path, corrupted, 0o600); writeErr != nil {
		t.Fatalf("write fixture: %v", writeErr)
	}

	_, err = config.Load(path)
	if err == nil {
		t.Fatal("a misspelled key loaded without error; the strict decode is no longer strict")
	}
	if !strings.Contains(err.Error(), "netwrokDiscovery") {
		t.Errorf("error does not name the offending key: %v", err)
	}
}

// TestRemovedKeysAreStripped names every key that blocks an upgrade from a
// released version, so a future change that drops the table fails here rather
// than in the field.
//
// The companion is TestLoadRejectsRemovedTLSServerSettings in tls_config_test.go:
// `server.https: false` must still be fatal. Stripping a key is only right when
// the value on disk asks for something the product still does.
func TestRemovedKeysAreStripped(t *testing.T) {
	for _, tc := range []struct {
		name     string
		document map[string]any
	}{
		{
			name:     "top-level pipeline",
			document: map[string]any{"pipeline": map[string]any{"phases": map[string]any{}}},
		},
		{
			name: "the interface's address, now read from the system",
			document: map[string]any{"ip": map[string]any{
				"interface": "eth0", "mode": "static",
				"static": map[string]any{"address": "192.0.2.10", "netmask": "24", "gateway": "", "dns": nil},
			}},
		},
		{
			name:     "the interface Seed picked and wrote down itself",
			document: map[string]any{"interface": map[string]any{"default": "eth0"}},
		},
		{
			name: "the lists of interfaces nobody saw watched",
			document: map[string]any{"interface": map[string]any{
				"ethernet": []any{"eth1"}, "wifi_list": []any{"wlan1"},
			}},
		},
		{
			name:     "link speed, never applied (#4456)",
			document: map[string]any{"link": map[string]any{"mode": "100/full", "available_modes": []any{"100/full"}}},
		},
		{
			name: "database tuning nothing read (#2570)",
			document: map[string]any{"database": map[string]any{
				"path": "data/seed.db", "enable_wal": false, "max_connections": 10,
			}},
		},
		{
			name: "fixed google/microsoft/github SSO providers (§33)",
			document: map[string]any{"auth": map[string]any{"sso": map[string]any{
				"providers": []any{
					map[string]any{"enabled": true, "name": "google", "client_id": "c", "client_secret": "", "redirect_url": ""},
					map[string]any{"enabled": false, "name": "github", "client_id": "", "client_secret": "", "redirect_url": ""},
				},
			}}},
		},
		{
			name: "DHCP limits nothing used (D-SEED-376)",
			document: map[string]any{"thresholds": map[string]any{
				"dhcp": map[string]any{"total": map[string]any{"warning": 500000000, "critical": 2000000000}},
			}},
		},
		{
			name: "auth.jwt_secret, now a key generated at every start",
			document: map[string]any{"auth": map[string]any{
				"default_username": "admin", "jwt_secret": "a-secret-an-older-release-persisted",
			}},
		},
		{
			name:     "server.https when it is already satisfied",
			document: map[string]any{"server": map[string]any{"https": true}},
		},
		{
			name:     "snmp.communities, now the vault's",
			document: map[string]any{"snmp": map[string]any{"communities": []any{"public"}}},
		},
		{
			name: "snmp.v3_credentials, now the vault's",
			document: map[string]any{"snmp": map[string]any{
				"v3_credentials": []any{map[string]any{"name": "lab", "username": "operator"}},
			}},
		},
		{
			name: "discovery timers nothing read (#491)",
			document: map[string]any{"networkDiscovery": map[string]any{
				"arp_scan_workers": 50,
				"ping_timeout":     500000000,
				"scan_interval":    0,
				"timing": map[string]any{
					"probe_interval":  75000000,
					"rescan_interval": 60000000000,
					"workers":         50,
				},
				"options": map[string]any{"portScan": map[string]any{"bannerTimeout": 2000000000}},
			}},
		},
		{
			name: "discovery settings nothing read (#2926)",
			document: map[string]any{"networkDiscovery": map[string]any{
				"auto_scan": true,
				"profiler": map[string]any{
					"enabled": true, "timeout": 2000000000, "max_concurrent": 5,
					"quick_ports": []any{22, 80, 443, 8080},
				},
				"options": map[string]any{
					"tcpProbe": map[string]any{"timeout": 2000000000, "workers": 20},
					"portScan": map[string]any{"preset": "custom", "tcpPorts": "22", "udpPorts": "53"},
				},
			}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.document["version"] = 1
			encoded, err := json.MarshalIndent(tc.document, "", "  ")
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			path := filepath.Join(t.TempDir(), "legacy.json")
			if writeErr := os.WriteFile(path, encoded, 0o600); writeErr != nil {
				t.Fatalf("write: %v", writeErr)
			}
			if _, loadErr := config.Load(path); loadErr != nil {
				t.Errorf("Load with a removed key present: %v", loadErr)
			}
		})
	}
}

// TestRemovedKeyIsNotStrippedWhenItCountermands is the boundary between the two:
// the same key is dropped when it agrees with current behaviour and fatal when
// it does not.
func TestRemovedKeyIsNotStrippedWhenItCountermands(t *testing.T) {
	for _, tc := range []struct {
		name      string
		https     bool
		wantError bool
	}{
		{name: "https true is satisfied and dropped", https: true, wantError: false},
		{name: "https false asks for plaintext and is refused", https: false, wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			encoded, err := json.MarshalIndent(
				map[string]any{"version": 1, "server": map[string]any{"https": tc.https}}, "", "  ")
			if err != nil {
				t.Fatalf("encode: %v", err)
			}
			path := filepath.Join(t.TempDir(), "legacy.json")
			if writeErr := os.WriteFile(path, encoded, 0o600); writeErr != nil {
				t.Fatalf("write: %v", writeErr)
			}

			_, loadErr := config.Load(path)
			if tc.wantError && loadErr == nil {
				t.Error("Load accepted server.https: false; a plaintext request must not be silently ignored")
			}
			if !tc.wantError && loadErr != nil {
				t.Errorf("Load rejected server.https: true, which current behaviour satisfies: %v", loadErr)
			}
		})
	}
}
