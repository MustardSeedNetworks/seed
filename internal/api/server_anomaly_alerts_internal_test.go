package api

import (
	"context"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	"github.com/MustardSeedNetworks/seed/internal/engine"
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

// TestRegisterAnomalyAlerts_TierGate: the bridge turns SNMP anomalies into
// alerts on a live Pro grant and raises nothing below it, because the registry
// never starts an engine it did not register.
func TestRegisterAnomalyAlerts_TierGate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		daysAgo    int
		wantAlerts int
	}{
		{"live trial (Pro) raises", 1, 1},
		{"expired trial (Free) raises nothing", 400, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			cat, err := anomaly.NewCatalog(snmpanomaly.Defs()...)
			if err != nil {
				t.Fatalf("catalog: %v", err)
			}
			s := &Server{
				engines:      engine.NewRegistry(nil),
				licenseMgr:   managerWithState(t, trialState(t, tt.daysAgo)),
				anomalyCoord: anomaly.NewCoordinator(anomaly.NewEngine(cat), memAnomalyStore{}),
			}
			rec := &recordingAlerts{}
			s.registerAnomalyAlerts(alertbridge.New(rec, rec, nil))
			if startErr := s.engines.Start(ctx); startErr != nil {
				t.Fatalf("Start: %v", startErr)
			}
			t.Cleanup(func() { _ = s.engines.Stop(ctx) })

			d := anomaly.Detection{
				DefKey: snmpanomaly.DefDeviceRebooted, Source: anomaly.SourceSNMP,
				Subject: anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: "t-1"},
			}
			if obsErr := s.anomalyCoord.Observe(ctx, d, time.Now()); obsErr != nil {
				t.Fatalf("Observe: %v", obsErr)
			}
			if len(rec.created) != tt.wantAlerts {
				t.Errorf("alerts = %d, want %d", len(rec.created), tt.wantAlerts)
			}
		})
	}
}
