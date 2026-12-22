package api

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	snmporchestrator "github.com/MustardSeedNetworks/seed/internal/polling/snmp/orchestrator"
)

func TestInitSNMPPoller_RegistersOnPro(t *testing.T) {
	// No license.Manager wired -> effectiveTier returns Pro,
	// so the Starter-tier snmp-poller registers.
	//
	// A config is required now that the poller resolves credentials: it supplies
	// the keyring the resolver decrypts with. Without one the poller
	// declines to register rather than come up unable to authenticate to
	// anything.
	cfg := &config.Config{}
	initTestKeyring(t, cfg)
	s := &Server{engines: engine.NewRegistry(nil), config: cfg}
	db := newTestDB(t)
	s.initSNMPPoller(snmporchestrator.Config{
		Targets:      db.PollingTargets(),
		Observations: db.SNMPObservations(),
		Metrics:      db.Metrics(),
		Credentials:  db.DeviceCredentials(),
	}, db.SNMPObservations())

	names := make(map[string]bool)
	for _, e := range s.engines.Engines() {
		names[e.Name()] = true
	}
	if !names["snmp-poller"] {
		t.Errorf("snmp-poller not registered; got engines = %v", names)
	}
}
