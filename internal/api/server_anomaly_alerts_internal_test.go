package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	dhcpanomaly "github.com/MustardSeedNetworks/seed/internal/dhcp/anomaly"
	discoveryanomaly "github.com/MustardSeedNetworks/seed/internal/discovery/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/license"
	snmpanomaly "github.com/MustardSeedNetworks/seed/internal/polling/snmp/anomaly"
)

type recordingAlerts struct{ created []*alerts.Alert }

func (r *recordingAlerts) Create(_ context.Context, a *alerts.Alert) error {
	r.created = append(r.created, a)
	return nil
}

func (*recordingAlerts) ResolveAnomalies(context.Context, []string, time.Time) (int64, error) {
	return 0, nil
}

func (*recordingAlerts) EscalateAnomaly(context.Context, string, string, []string, time.Time) (bool, error) {
	return false, nil
}

type memAnomalyStore struct{}

func (memAnomalyStore) Upsert(context.Context, []anomaly.Record) error          { return nil }
func (memAnomalyStore) MarkResolved(context.Context, []string, time.Time) error { return nil }
func (memAnomalyStore) LoadActive(context.Context) ([]anomaly.Record, error)    { return nil, nil }

// TestRegisterAnomalyAlerts_TierGate: alerting is Pro, so the registry starts
// the bridge only on a Pro licence and below it an SNMP anomaly raises no
// alert. Duplicate IP and rogue DHCP alert at every tier. Each instance is
// observed twice and raises at most one alert.
func TestRegisterAnomalyAlerts_TierGate(t *testing.T) {
	t.Parallel()
	detections := map[string]anomaly.Detection{
		"snmp": {
			DefKey: snmpanomaly.DefDeviceRebooted, Source: anomaly.SourceSNMP,
			Subject: anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: "t-1"},
		},
		"duplicate IP": {
			DefKey: discoveryanomaly.DefDuplicateIP, Source: anomaly.SourceWired,
			Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: "10.0.0.5"},
		},
		"rogue DHCP": {
			DefKey: dhcpanomaly.DefRogueServer, Source: anomaly.SourceWired,
			Subject: anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: "eth0"},
		},
		"unauthorized device": {
			DefKey: discoveryanomaly.DefUnauthorizedDevice, Source: anomaly.SourceWired,
			Subject: anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: "02:00:00:00:00:0A"},
		},
		"flagged device": {
			DefKey: discoveryanomaly.DefFlaggedDevice, Source: anomaly.SourceWired,
			Subject: anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: "02:00:00:00:00:0B"},
		},
	}
	tests := []struct {
		tier license.Tier
		want map[string]int
	}{
		{license.TierFree, map[string]int{"snmp": 0, "duplicate IP": 1, "rogue DHCP": 1}},
		{license.TierStarter, map[string]int{"snmp": 0, "duplicate IP": 1, "rogue DHCP": 1}},
		{license.TierPro, map[string]int{
			"snmp": 1, "duplicate IP": 1, "rogue DHCP": 1,
			"unauthorized device": 1, "flagged device": 1,
		}},
	}
	for _, tt := range tests {
		for kind, d := range detections {
			t.Run(fmt.Sprintf("%s/%s", tt.tier, kind), func(t *testing.T) {
				t.Parallel()
				if got := alertsRaised(t, tt.tier, d); got != tt.want[kind] {
					t.Errorf("alerts = %d, want %d", got, tt.want[kind])
				}
			})
		}
	}
}

// alertsRaised observes d twice on a server licensed at tier, with the
// anomaly alert bridge registered as the daemon registers it, and returns how
// many alerts the bridge raised.
func alertsRaised(t *testing.T, tier license.Tier, d anomaly.Detection) int {
	t.Helper()
	ctx := context.Background()
	cat, err := anomaly.NewCatalog(anomalyDefs()...)
	if err != nil {
		t.Fatalf("catalog: %v", err)
	}
	s := &Server{
		engines:      engine.NewRegistry(nil),
		licenseMgr:   licenseManagerAt(t, tier),
		anomalyCoord: anomaly.NewCoordinator(anomaly.NewEngine(cat), memAnomalyStore{}),
	}
	rec := &recordingAlerts{}
	s.registerAnomalyAlerts(alertbridge.New(rec, rec, nil))
	if startErr := s.engines.Start(ctx); startErr != nil {
		t.Fatalf("Start: %v", startErr)
	}
	t.Cleanup(func() { _ = s.engines.Stop(ctx) })
	for range 2 {
		if obsErr := s.anomalyCoord.Observe(ctx, d, time.Now()); obsErr != nil {
			t.Fatalf("Observe: %v", obsErr)
		}
	}
	return len(rec.created)
}
