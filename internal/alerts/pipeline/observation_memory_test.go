package pipeline_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// A RAM row crossing a threshold is memory in use, and says so (seed#4039).
func TestObservationScanOnce_MemoryIsNotAFilesystem(t *testing.T) {
	t.Parallel()
	const ram, disk = "1.3.6.1.2.1.25.2.1.2", "1.3.6.1.2.1.25.2.1.4"
	storageObs := func(observed time.Time, typeOID, description string, used uint64) *observation.SNMPObservation {
		b, _ := json.Marshal(map[string]any{"Storage": []map[string]any{{
			"Index": 10, "TypeOID": typeOID, "Description": description, "SizeBytes": 100, "UsedBytes": used,
		}}})
		return &observation.SNMPObservation{
			ClientID: "default", TargetID: "dev-1", Kind: "host_resources",
			ObservedAt: observed, PayloadJSON: string(b),
		}
	}
	tests := []struct {
		name, typeOID, description, title string
		memory                            bool
	}{
		{"RAM row", ram, "Physical memory", "Memory Physical memory high on dev-1", true},
		{"disk row", disk, "/var", "Filesystem /var high on dev-1", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			alerts := &fakeAlerts{}
			p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
				Observations: &fakeObservations{rows: []*observation.SNMPObservation{
					storageObs(at().Add(-time.Minute), tt.typeOID, tt.description, 25),
					storageObs(at(), tt.typeOID, tt.description, 90),
				}},
				Alerts: alerts, Settings: newFakeSettings(), Logger: silentLogger(), Now: at,
			})
			if err := p.ScanOnce(context.Background()); err != nil {
				t.Fatalf("ScanOnce: %v", err)
			}
			if len(alerts.created) != 1 {
				t.Fatalf("alerts = %d, want 1", len(alerts.created))
			}
			a := alerts.created[0]
			var ev struct {
				Memory bool `json:"memory"`
			}
			if err := json.Unmarshal([]byte(a.Metadata), &ev); err != nil {
				t.Fatalf("evidence: %v", err)
			}
			if a.Title != tt.title || ev.Memory != tt.memory {
				t.Errorf("title %q memory %v, want %q %v", a.Title, ev.Memory, tt.title, tt.memory)
			}
		})
	}
}
