package pipeline_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	alertmodel "github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// The pethPsePortDetectionStatus values the tests use.
const (
	poeDisabled   = 1
	poeSearching  = 2
	poeDelivering = 3
	poeFault      = 4
)

// psePort is one pethPsePortTable row as the poe collector publishes it.
type psePort struct {
	Group           int
	Port            int
	AdminEnabled    bool
	DetectionStatus int
}

func powered(port int) psePort { return psePort{1, port, true, poeDelivering} }

func poeObs(observed time.Time, ports ...psePort) *observation.SNMPObservation {
	b, _ := json.Marshal(map[string]any{"Ports": ports})
	return &observation.SNMPObservation{
		ClientID: "default", TargetID: "sw-1", Kind: "poe",
		ObservedAt: observed, PayloadJSON: string(b),
	}
}

func scanPoE(t *testing.T, rows ...*observation.SNMPObservation) []*alertmodel.Alert {
	t.Helper()
	alerts := &fakeAlerts{}
	p, err := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: &fakeObservations{rows: rows}, Alerts: alerts,
		Settings: newFakeSettings(), Logger: silentLogger(), Now: at,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = p.ScanOnce(context.Background()); err != nil {
		t.Fatalf("ScanOnce: %v", err)
	}
	return alerts.created
}

func TestObservationScanOnce_PoE(t *testing.T) {
	t.Parallel()
	earlier := at().Add(-time.Minute)
	evidence := func(port, status int) string {
		b, _ := json.Marshal(alertmodel.PoEPowerLostEvidence{Group: 1, Port: port, DetectionStatus: status})
		return alertmodel.RulePoEPowerLost + " " + alertmodel.SeverityWarning + " sw-1 " + string(b)
	}
	tests := []struct {
		name string
		rows []*observation.SNMPObservation
		want []string
	}{
		{
			name: "a port still delivering is quiet",
			rows: []*observation.SNMPObservation{poeObs(earlier, powered(1)), poeObs(at(), powered(1))},
		},
		{
			name: "first poll is not a loss",
			rows: []*observation.SNMPObservation{poeObs(at(), psePort{1, 1, true, poeFault})},
		},
		{
			name: "a delivering port faults",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, powered(1), powered(2)),
				poeObs(at(), powered(1), psePort{1, 2, true, poeFault}),
			},
			want: []string{evidence(2, poeFault)},
		},
		{
			name: "the powered device goes away",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, powered(5)), poeObs(at(), psePort{1, 5, true, poeSearching}),
			},
			want: []string{evidence(5, poeSearching)},
		},
		{
			name: "the switch stops powering an enabled port",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, powered(6)), poeObs(at(), psePort{1, 6, true, poeDisabled}),
			},
			want: []string{evidence(6, poeDisabled)},
		},
		{
			name: "an operator turns power off",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, powered(3)), poeObs(at(), psePort{1, 3, false, poeDisabled}),
			},
		},
		{
			name: "a port that was never powered stays quiet",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, psePort{1, 4, true, poeSearching}), poeObs(at(), psePort{1, 4, true, poeFault}),
			},
		},
		{
			name: "power returning raises nothing",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, psePort{1, 2, true, poeFault}), poeObs(at(), powered(2)),
			},
		},
		{
			name: "a port in another group with the same number is its own port",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, powered(1), psePort{2, 1, true, poeDelivering}),
				poeObs(at(), powered(1), psePort{2, 1, true, poeFault}),
			},
			want: []string{
				alertmodel.RulePoEPowerLost + " " + alertmodel.SeverityWarning +
					` sw-1 {"group":2,"port":1,"detectionStatus":4}`,
			},
		},
		{
			name: "an unreadable payload is skipped",
			rows: []*observation.SNMPObservation{
				poeObs(earlier, powered(1)),
				{ClientID: "default", TargetID: "sw-1", Kind: "poe", ObservedAt: at(), PayloadJSON: "{"},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, a := range scanPoE(t, tt.rows...) {
				got = append(got, a.Rule+" "+a.Severity+" "+a.Source+" "+a.Metadata)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("alerts =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

// The title names what happened, on which switch and port; the message says
// why, as far as the detection status tells, and what to check.
func TestObservationScanOnce_PoECopy(t *testing.T) {
	t.Parallel()
	tests := []struct {
		status            int
		because, checkFor string
	}{
		{poeFault, "power fault", "short or an overload"},
		{6, "power fault", "short or an overload"},
		{poeSearching, "no longer detects a powered device", "unplugged or has failed"},
		{poeDisabled, "stopped powering the port", "PoE budget"},
		{5, "detection status 5", "PoE budget"},
	}
	for _, tt := range tests {
		raised := scanPoE(t, poeObs(at().Add(-time.Minute), powered(9)), poeObs(at(), psePort{1, 9, true, tt.status}))
		if len(raised) != 1 {
			t.Fatalf("status %d raised %d alerts, want 1", tt.status, len(raised))
		}
		a := raised[0]
		if a.Title != "PoE power lost on sw-1 port 1/9" {
			t.Errorf("status %d: title = %q", tt.status, a.Title)
		}
		if !strings.Contains(a.Message, tt.because) || !strings.Contains(a.Message, tt.checkFor) {
			t.Errorf("status %d: message = %q, want it to say %q and %q", tt.status, a.Message, tt.because, tt.checkFor)
		}
	}
}

// A port that loses power, gets it back and loses it again inside the
// suppression window raises one alert, not one per loss.
func TestObservationScanOnce_PoEFlapSuppressed(t *testing.T) {
	t.Parallel()
	raised := scanPoE(t,
		poeObs(at().Add(-3*time.Minute), powered(1)),
		poeObs(at().Add(-2*time.Minute), psePort{1, 1, true, poeFault}),
		poeObs(at().Add(-time.Minute), powered(1)),
		poeObs(at(), psePort{1, 1, true, poeFault}),
	)
	if len(raised) != 1 {
		t.Errorf("alerts = %d, want 1", len(raised))
	}
}

// After a restart the only record of the port delivering power is what Start
// primed from history; losing it in the first new poll must still alert.
func TestObservationStart_PrimesPoEFromHistory(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	previous := at().Add(-time.Minute)
	o := &sinceObservations{rows: []*observation.SNMPObservation{poeObs(previous, powered(1))}}
	settings := newFakeSettings()
	if err := settings.Set(ctx, "alerts.observation.high_water",
		previous.Add(time.Second).Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	alerts := &fakeAlerts{}
	p, err := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: settings,
		Logger: silentLogger(), Now: at, Interval: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err = p.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	o.rows = append(o.rows, poeObs(at(), psePort{1, 1, true, poeFault}))
	if err = p.ScanOnce(ctx); err != nil {
		t.Fatalf("ScanOnce: %v", err)
	}
	if len(alerts.created) != 1 || alerts.created[0].Rule != alertmodel.RulePoEPowerLost {
		t.Fatalf("alerts = %+v, want one %s", alerts.created, alertmodel.RulePoEPowerLost)
	}
}
