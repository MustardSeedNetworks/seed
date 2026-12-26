package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/export"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

// TestExportHealthChecks: every enabled health check is exported with its
// newest result, one that never ran without a result, and a probe that is not
// a health check not at all.
func TestExportHealthChecks(t *testing.T) {
	db := newTestDB(t)
	s := &Server{persist: app.NewPersistence(db)}
	s.scrape = app.NewScrape(s.persistence)

	ran := &database.Probe{
		Kind:            "http",
		DisplayName:     "Portal",
		Target:          "portal.example",
		IntervalSeconds: 60,
		Enabled:         true,
	}
	never := &database.Probe{
		Kind:            "ping",
		DisplayName:     "New",
		Target:          "new.example",
		IntervalSeconds: 60,
		Enabled:         true,
	}
	other := &database.Probe{Kind: "dns", DisplayName: "DNS", Target: "dns.example", IntervalSeconds: 60, Enabled: true}
	for _, p := range []*database.Probe{ran, never, other} {
		require.NoError(t, db.Probes().CreateProbe(t.Context(), p))
	}
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	require.NoError(t, db.Probes().RecordResult(t.Context(), &database.ProbeResult{
		ProbeID: ran.ID, Kind: ran.Kind, Timestamp: at, LatencyMs: 12, Error: "status 503",
	}))

	checks, err := serverExportSources{s: s}.healthChecks(t.Context())

	require.NoError(t, err)
	require.ElementsMatch(t, []export.HealthCheckRecord{
		{
			Name:   "Portal",
			Kind:   "http",
			Result: &export.HealthCheckResult{Timestamp: at, Latency: 12, Error: "status 503"},
		},
		{Name: "New", Kind: "ping"},
	}, checks)
}

// TestExportWithAnUnjoinedAdapter: a Wi-Fi adapter without a network has no card, and
// the rest of the export goes on.
func TestExportWithAnUnjoinedAdapter(t *testing.T) {
	mgr := netif.NewMockManager(netif.DefaultMockConfig())
	require.True(t, mgr.IsWireless("wlan0"))
	s := &Server{netMgr: mgr, wifiMgr: wifi.NewManager("seed-test-absent")}

	require.Nil(t, serverExportSources{s: s}.wifiCard("wlan0"))
}

func TestExportDevicesInStableOrder(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	card := exportDevices([]*discovery.DiscoveredDevice{
		{IP: "192.0.2.3", MAC: "02:00:00:00:00:03", LastSeen: at},
		{
			IP: "192.0.2.2", MAC: "02:00:00:00:00:02", IPv6Addresses: []string{"2001:db8::2"},
			Hostname: "printer.example", Vendor: "Example", OSGuess: "Linux",
			DiscoveryMethod: []discovery.Method{discovery.MethodARP}, LastSeen: at,
		},
	})

	require.Equal(t, []export.DeviceRecord{
		{
			IP: "192.0.2.2", IPv6Addresses: []string{"2001:db8::2"}, MAC: "02:00:00:00:00:02",
			Name: "printer.example", Vendor: "Example", OS: "Linux",
			DiscoveryMethod: []string{string(discovery.MethodARP)}, LastSeen: at,
		},
		{
			IP: "192.0.2.3", IPv6Addresses: []string{}, MAC: "02:00:00:00:00:03",
			Name: card.Devices[1].Name, DiscoveryMethod: []string{}, LastSeen: at,
		},
	}, card.Devices)
}
