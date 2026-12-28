package dhcpanomaly_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
)

// platform is the shared engine as the producer sees it: a store that keeps
// what it is given and an alert sink that counts what it is told.
type platform struct {
	mu       sync.Mutex
	active   map[string]anomaly.Record
	raised   []string
	resolved []string
}

func (p *platform) Upsert(_ context.Context, recs []anomaly.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, r := range recs {
		p.active[r.ID] = r
	}
	return nil
}

func (p *platform) MarkResolved(_ context.Context, ids []string, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, id := range ids {
		delete(p.active, id)
	}
	return nil
}

func (*platform) LoadActive(context.Context) ([]anomaly.Record, error) { return nil, nil }

func (p *platform) Raise(_ context.Context, _ anomaly.Def, rec anomaly.Record) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.raised = append(p.raised, rec.ID)
	return nil
}

func (*platform) Escalate(context.Context, anomaly.Def, anomaly.Record) error { return nil }

func (p *platform) Resolve(_ context.Context, ids []string, _ time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.resolved = append(p.resolved, ids...)
	return nil
}

func rogue(ip string, offers int, corroborated bool) dhcp.RogueServer {
	seen := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	return dhcp.RogueServer{
		IP: ip, MAC: "02:00:00:00:00:09", FirstSeen: seen, LastSeen: seen,
		OfferCount: offers, Corroborated: corroborated,
	}
}

func TestProducerKeepsOneAnomalyPerInterface(t *testing.T) {
	t.Parallel()
	eth0 := anomaly.RecordID(dhcpanomaly.DefRogueServer, anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "eth0"})
	first, second := rogue("10.0.0.9", 1, false), rogue("10.0.0.7", 3, true)
	var flood []dhcp.RogueServer
	for i := range dhcpanomaly.MaxListedServers + 4 {
		flood = append(flood, rogue(fmt.Sprintf("10.0.1.%d", i+1), 1, false))
	}
	floodListed := make([]string, 0, dhcpanomaly.MaxListedServers)
	for _, s := range flood[:dhcpanomaly.MaxListedServers] {
		floodListed = append(floodListed, s.IP)
	}
	tests := []struct {
		name     string
		events   func(p *dhcpanomaly.Producer, iface *string)
		servers  string
		total    string
		finding  string
		raised   []string
		resolved []string
	}{
		{
			name:    "the first rogue opens the anomaly and raises one alert",
			events:  func(p *dhcpanomaly.Producer, _ *string) { p.OnRogueDetected(first) },
			servers: "10.0.0.9", total: "1",
			finding: "A DHCP server not on the known list offered addresses on eth0: 10.0.0.9 (MAC 02:00:00:00:00:09).",
			raised:  []string{eth0},
		},
		{
			name: "a second rogue joins the evidence, most credible first, without a second alert",
			events: func(p *dhcpanomaly.Producer, _ *string) {
				p.OnRogueDetected(first)
				p.OnRogueDetected(second)
			},
			servers: "10.0.0.7,10.0.0.9", total: "2",
			finding: "2 DHCP servers not on the known list offered addresses on eth0",
			raised:  []string{eth0},
		},
		{
			name: "one of two stopping keeps the anomaly open",
			events: func(p *dhcpanomaly.Producer, _ *string) {
				p.OnRogueDetected(first)
				p.OnRogueDetected(second)
				p.OnRogueResolved(second)
			},
			servers: "10.0.0.9", total: "1",
			finding: "offered addresses on eth0: 10.0.0.9",
			raised:  []string{eth0},
		},
		{
			name: "the last one stopping resolves it on the interface it was raised for",
			events: func(p *dhcpanomaly.Producer, iface *string) {
				p.OnRogueDetected(first)
				*iface = "eth1"
				p.OnRogueResolved(first)
			},
			raised:   []string{eth0},
			resolved: []string{eth0},
		},
		{
			name:   "a server never reported is ignored",
			events: func(p *dhcpanomaly.Producer, _ *string) { p.OnRogueResolved(first) },
		},
		{
			name: "a flood of identifiers rewrites one anomaly with a bounded list",
			events: func(p *dhcpanomaly.Producer, _ *string) {
				for _, s := range flood {
					p.OnRogueDetected(s)
				}
			},
			servers: strings.Join(floodListed, ","), total: "20",
			finding: "and 4 more.",
			raised:  []string{eth0},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := &platform{active: map[string]anomaly.Record{}}
			cat, err := anomaly.NewCatalog(dhcpanomaly.Defs()...)
			require.NoError(t, err)
			coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), p)
			coord.SetAlertSink(p)
			iface := "eth0"
			producer, err := dhcpanomaly.New(coord, func() string { return iface }, nil)
			require.NoError(t, err)

			tt.events(producer, &iface)

			require.Equal(t, tt.raised, p.raised)
			require.Equal(t, tt.resolved, p.resolved)
			if tt.servers == "" {
				require.Empty(t, p.active)
				return
			}
			require.Len(t, p.active, 1)
			rec := p.active[eth0]
			require.Equal(t, anomaly.SourceWired, rec.Source)
			require.Equal(t, "eth0", rec.Anomaly.Evidence[anomaly.EvidenceTarget])
			require.Equal(t, tt.servers, rec.Anomaly.Evidence[dhcpanomaly.EvidenceServers])
			require.Equal(t, tt.total, rec.Anomaly.Evidence[dhcpanomaly.EvidenceTotal])
			require.Contains(t, rec.Anomaly.Evidence[anomaly.EvidenceFinding], tt.finding)
		})
	}
}

func TestNewRejectsNilCoordinator(t *testing.T) {
	t.Parallel()
	_, err := dhcpanomaly.New(nil, func() string { return "eth0" }, nil)
	require.Error(t, err)
}

// After a restart the producer takes up the anomaly on the capture interface,
// so the last of its servers going resolves it, and resolves the one left on
// an interface nothing watches any more.
func TestProducerRestoresOpenAnomalies(t *testing.T) {
	t.Parallel()
	p := &platform{active: map[string]anomaly.Record{}}
	cat, err := anomaly.NewCatalog(dhcpanomaly.Defs()...)
	require.NoError(t, err)
	coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), p)
	coord.SetAlertSink(p)
	id := func(iface string) string {
		return anomaly.RecordID(dhcpanomaly.DefRogueServer,
			anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: iface})
	}
	start := func(iface string) *dhcpanomaly.Producer {
		producer, newErr := dhcpanomaly.New(coord, func() string { return iface }, nil)
		require.NoError(t, newErr)
		return producer
	}
	start("eth1").OnRogueDetected(rogue("10.0.1.9", 1, false))
	before := start("eth0")
	before.OnRogueDetected(rogue("10.0.0.9", 1, false))
	before.OnRogueDetected(rogue("10.0.0.7", 1, false))

	after := start("eth0")
	const mac = "02:00:00:00:00:09"
	rogues, shared := after.Restore(true)
	require.ElementsMatch(t, []dhcp.RogueServer{{IP: "10.0.0.7", MAC: mac}, {IP: "10.0.0.9", MAC: mac}}, rogues)
	require.Empty(t, shared)
	require.Equal(t, []string{id("eth1")}, p.resolved)
	after.OnRogueResolved(dhcp.RogueServer{IP: "10.0.0.7", MAC: mac})
	require.Contains(t, p.active, id("eth0"))
	after.OnRogueResolved(dhcp.RogueServer{IP: "10.0.0.9", MAC: mac})
	require.Equal(t, []string{id("eth1"), id("eth0")}, p.resolved)
	require.Empty(t, p.active)
	require.Len(t, p.raised, 2)

	start("eth0").OnRogueDetected(rogue("10.0.0.9", 1, false))
	rogues, _ = start("eth0").Restore(false)
	require.Empty(t, rogues)
	require.Empty(t, p.active, "nothing watches the interface once detection is off")
}

// Two devices on one known address are a warning of their own, which ends
// without touching a rogue's, and which a restart takes up.
func TestSharedAddressIsAWarningOfItsOwn(t *testing.T) {
	t.Parallel()
	p := &platform{active: map[string]anomaly.Record{}}
	cat, err := anomaly.NewCatalog(dhcpanomaly.Defs()...)
	require.NoError(t, err)
	coord := anomaly.NewCoordinator(anomaly.NewEngine(cat), p)
	coord.SetAlertSink(p)
	start := func() *dhcpanomaly.Producer {
		producer, newErr := dhcpanomaly.New(coord, func() string { return "eth0" }, nil)
		require.NoError(t, newErr)
		return producer
	}
	id := func(def string) string {
		return anomaly.RecordID(def, anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "eth0"})
	}
	addresses := []dhcp.SharedAddress{
		{IP: "192.0.2.1", MACs: []string{"02:00:00:00:00:01", "02:00:00:00:00:02"}},
		{IP: "192.0.2.2", MACs: []string{"02:00:00:00:00:03", "02:00:00:00:00:04"}},
	}
	before := start()
	before.OnRogueDetected(rogue("10.0.0.9", 1, false))
	before.OnSharedAddresses(addresses)
	require.Equal(t, []string{id(dhcpanomaly.DefRogueServer), id(dhcpanomaly.DefSharedAddress)}, p.raised)
	rec := p.active[id(dhcpanomaly.DefSharedAddress)].Anomaly
	require.Equal(t, anomaly.SeverityWarning, rec.Severity)
	require.Equal(t, "Several devices offered addresses as one known DHCP server on eth0: "+
		"2 devices as 192.0.2.1 (MAC 02:00:00:00:00:01, 02:00:00:00:00:02); "+
		"2 devices as 192.0.2.2 (MAC 02:00:00:00:00:03, 02:00:00:00:00:04).", rec.Evidence[anomaly.EvidenceFinding])

	after := start()
	rogues, shared := after.Restore(true)
	require.Len(t, rogues, 1)
	require.Equal(t, addresses, shared)
	after.OnRogueResolved(rogues[0])
	require.Equal(t, []string{id(dhcpanomaly.DefRogueServer)}, p.resolved)
	after.OnSharedAddresses(nil)
	require.Empty(t, p.active)
}
