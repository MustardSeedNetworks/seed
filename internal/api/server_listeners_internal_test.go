package api

import (
	"net"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/listener/microburst"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// freeAddr returns a free UDP loopback address as a "host:port"
// string. Used to seed env vars for listener wire-up tests so the
// integration doesn't collide with real :514 / :162.
func freeAddr(t *testing.T) string {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freeAddr: %v", err)
	}
	addr := c.LocalAddr().String()
	_ = c.Close()
	return addr
}

func newTestDB(t *testing.T) *database.DB {
	t.Helper()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestInitListeners_NoEnvVarsRegistersNoListeners(t *testing.T) {
	t.Setenv("SEED_SYSLOG_BIND", "")
	t.Setenv("SEED_SNMP_TRAP_BIND", "")

	s := &Server{engines: engine.NewRegistry(nil)}
	before := len(s.engines.Engines())
	s.initListeners(app.NewListenerPersistence(app.NewPersistence(newTestDB(t))))
	after := len(s.engines.Engines())

	if after != before {
		t.Errorf("engines after init = %d, want %d (no listeners enabled)", after, before)
	}
}

func TestInitListeners_SyslogEnvVarRegistersListener(t *testing.T) {
	t.Setenv("SEED_SYSLOG_BIND", freeAddr(t))
	t.Setenv("SEED_SNMP_TRAP_BIND", "")

	s := &Server{engines: engine.NewRegistry(nil), licenseMgr: licenseManagerAt(t, license.TierPro)}
	s.initListeners(app.NewListenerPersistence(app.NewPersistence(newTestDB(t))))

	names := make(map[string]bool)
	for _, e := range s.engines.Engines() {
		names[e.Name()] = true
	}
	if !names["syslog-udp"] {
		t.Errorf("syslog-udp not registered; got engines = %v", names)
	}
	if names["snmp-trap"] {
		t.Errorf("snmp-trap should NOT be registered when env unset")
	}
}

func TestInitListeners_SnmpTrapEnvVarRegistersListener(t *testing.T) {
	t.Setenv("SEED_SYSLOG_BIND", "")
	t.Setenv("SEED_SNMP_TRAP_BIND", freeAddr(t))

	s := &Server{engines: engine.NewRegistry(nil), licenseMgr: licenseManagerAt(t, license.TierPro)}
	s.initListeners(app.NewListenerPersistence(app.NewPersistence(newTestDB(t))))

	names := make(map[string]bool)
	for _, e := range s.engines.Engines() {
		names[e.Name()] = true
	}
	if !names["snmp-trap"] {
		t.Errorf("snmp-trap not registered; got engines = %v", names)
	}
}

func TestInitListeners_BothEnvVarsRegistersBoth(t *testing.T) {
	t.Setenv("SEED_SYSLOG_BIND", freeAddr(t))
	t.Setenv("SEED_SNMP_TRAP_BIND", freeAddr(t))

	s := &Server{engines: engine.NewRegistry(nil), licenseMgr: licenseManagerAt(t, license.TierPro)}
	s.initListeners(app.NewListenerPersistence(app.NewPersistence(newTestDB(t))))

	names := make(map[string]bool)
	for _, e := range s.engines.Engines() {
		names[e.Name()] = true
	}
	if !names["syslog-udp"] || !names["snmp-trap"] {
		t.Errorf("expected both listeners registered, got %v", names)
	}
}

// An interface the manager does not know cannot be measured: nothing is
// registered and the server still starts.
func TestInitListeners_MicroburstUnknownInterfaceRegistersNothing(t *testing.T) {
	t.Setenv("SEED_SYSLOG_BIND", "")
	t.Setenv("SEED_SNMP_TRAP_BIND", "")
	t.Setenv("SEED_MICROBURST_IFACE", "no-such-iface0")

	mgr, err := netif.NewManager("")
	if err != nil {
		t.Fatalf("netif manager: %v", err)
	}
	s := &Server{engines: engine.NewRegistry(nil), netMgr: mgr}
	s.initListeners(app.NewListenerPersistence(app.NewPersistence(newTestDB(t))))
	for _, e := range s.engines.Engines() {
		if e.Name() == microburst.Name {
			t.Fatalf("microburst registered for an unknown interface")
		}
	}
}
