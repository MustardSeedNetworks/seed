package pipeline_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	alertmodel "github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// fakeObservations returns rows newest first, as the snmp_observations
// repository does (ORDER BY observed_at DESC). Tests list them oldest first.
type fakeObservations struct {
	rows []*observation.SNMPObservation
	// failKind is a kind List fails for; bounds is what each List started from.
	failKind string
	bounds   []time.Time
}

func (f *fakeObservations) List(
	_ context.Context,
	opts observation.ListOptions,
) ([]*observation.SNMPObservation, error) {
	f.bounds = append(f.bounds, opts.Bound())
	if f.failKind != "" && opts.Kind() == f.failKind {
		return nil, errors.New("list failed")
	}
	out := make([]*observation.SNMPObservation, 0, len(f.rows))
	for _, row := range f.rows {
		if opts.Kind() != "" && row.Kind != opts.Kind() {
			continue
		}
		out = append(out, row)
	}
	slices.SortStableFunc(out, func(a, b *observation.SNMPObservation) int {
		return b.ObservedAt.Compare(a.ObservedAt)
	})
	return out, nil
}

func (f *fakeObservations) LatestPerTarget(
	_ context.Context,
	kind string,
) ([]*observation.SNMPObservation, error) {
	return latestPerTarget(f.rows, kind), nil
}

// latestPerTarget is the repository's LatestPerTarget over rows: each
// (client, target)'s newest observation of kind.
func latestPerTarget(rows []*observation.SNMPObservation, kind string) []*observation.SNMPObservation {
	latest := make(map[[2]string]*observation.SNMPObservation)
	for _, row := range rows {
		key := [2]string{row.ClientID, row.TargetID}
		if prev := latest[key]; row.Kind == kind && (prev == nil || !row.ObservedAt.Before(prev.ObservedAt)) {
			latest[key] = row
		}
	}
	out := make([]*observation.SNMPObservation, 0, len(latest))
	for _, row := range latest {
		out = append(out, row)
	}
	return out
}

func iftableObs(target string, observed time.Time, rows []map[string]any) *observation.SNMPObservation {
	b, _ := json.Marshal(map[string]any{"Rows": rows})
	return &observation.SNMPObservation{
		ClientID: "default", TargetID: target, Kind: "if_table",
		ObservedAt: observed, PayloadJSON: string(b),
	}
}

// bgpObs hardcodes target="t-1" because the V1.0 tests
// only exercise single-target scenarios for these kinds; iftable
// tests cover the multi-target case. If multi-target bgp/storage
// tests arrive later, lift target back into a parameter.
func bgpObs(observed time.Time, peers []map[string]any) *observation.SNMPObservation {
	b, _ := json.Marshal(map[string]any{"Peers": peers})
	return &observation.SNMPObservation{
		ClientID: "default", TargetID: "t-1", Kind: "bgp4_mib",
		ObservedAt: observed, PayloadJSON: string(b),
	}
}

func TestNewObservationPipeline_RejectsMissingDeps(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		cfg  pipeline.ObservationConfig
	}{
		{"missing Observations", pipeline.ObservationConfig{Alerts: &fakeAlerts{}, Settings: newFakeSettings()}},
		{"missing Alerts", pipeline.ObservationConfig{Observations: &fakeObservations{}, Settings: newFakeSettings()}},
		{"missing Settings", pipeline.ObservationConfig{Observations: &fakeObservations{}, Alerts: &fakeAlerts{}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if _, err := pipeline.NewObservationPipeline(tt.cfg); err == nil {
				t.Errorf("expected error for %s", tt.name)
			}
		})
	}
}

func TestObservationScanOnce_InterfaceUpToDownEmitsAlert(t *testing.T) {
	t.Parallel()
	alerts := &fakeAlerts{}
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		iftableObs("t-1", at().Add(-time.Minute), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 1},
		}),
		iftableObs("t-1", at(), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 7},
			{"IfIndex": 2, "IfName": "Gi0/1", "IfAdmin": 1, "IfOper": 1},
		}),
	}}
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at,
	})
	if err := p.ScanOnce(context.Background()); err != nil {
		t.Fatalf("ScanOnce: %v", err)
	}
	if len(alerts.created) != 1 {
		t.Fatalf("alerts = %d, want 1 (only the up->down transition)", len(alerts.created))
	}
	a := alerts.created[0]
	if a.Severity != alertmodel.SeverityWarning || a.Type != alertmodel.TypeConnectivity {
		t.Errorf("type/severity = %q/%q", a.Type, a.Severity)
	}
	// The evidence is the row that went down, not the table it came from.
	assertEvidence(t, a, alertmodel.InterfaceDownEvidence{IfIndex: 1, IfName: "Gi0/0", IfOperStatus: 7})
}

func TestObservationScanOnce_AdminDownDoesNotAlert(t *testing.T) {
	t.Parallel()
	alerts := &fakeAlerts{}
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		iftableObs("t-1", at().Add(-time.Minute), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 1},
		}),
		// Operator pulled the port down intentionally — admin=2,
		// oper=2. Must not alert.
		iftableObs("t-1", at(), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 2, "IfOper": 2},
		}),
	}}
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at,
	})
	_ = p.ScanOnce(context.Background())
	if len(alerts.created) != 0 {
		t.Errorf("admin-down should not alert, got %d", len(alerts.created))
	}
}

func TestObservationScanOnce_FirstObservationDoesNotAlert(t *testing.T) {
	t.Parallel()
	// No prior state -> the first observation cannot be a transition.
	alerts := &fakeAlerts{}
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		iftableObs("t-1", at(), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 2},
		}),
	}}
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at,
	})
	_ = p.ScanOnce(context.Background())
	if len(alerts.created) != 0 {
		t.Errorf("first-ever observation should not alert, got %d", len(alerts.created))
	}
}

func TestObservationScanOnce_BGPLeavingEstablishedFires(t *testing.T) {
	t.Parallel()
	alerts := &fakeAlerts{}
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		bgpObs(at().Add(-time.Minute), []map[string]any{
			{"RemoteAddr": "192.0.2.1", "State": 6, "RemoteAS": 65001},
		}),
		bgpObs(at(), []map[string]any{
			{"RemoteAddr": "192.0.2.1", "State": 3, "RemoteAS": 65001}, // Active
		}),
	}}
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at,
	})
	_ = p.ScanOnce(context.Background())
	if len(alerts.created) != 1 {
		t.Fatalf("alerts = %d, want 1", len(alerts.created))
	}
	if alerts.created[0].Severity != alertmodel.SeverityError {
		t.Errorf("BGP flap should be error severity, got %q", alerts.created[0].Severity)
	}
	assertEvidence(t, alerts.created[0], alertmodel.BGPPeerEvidence{RemoteAddr: "192.0.2.1", RemoteAS: 65001, State: 3})
}

func TestObservationScanOnce_BGPStillEstablishedNoAlert(t *testing.T) {
	t.Parallel()
	alerts := &fakeAlerts{}
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		bgpObs(at().Add(-time.Minute), []map[string]any{
			{"RemoteAddr": "192.0.2.1", "State": 6, "RemoteAS": 65001},
		}),
		bgpObs(at(), []map[string]any{
			{"RemoteAddr": "192.0.2.1", "State": 6, "RemoteAS": 65001},
		}),
	}}
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at,
	})
	_ = p.ScanOnce(context.Background())
	if len(alerts.created) != 0 {
		t.Errorf("steady BGP shouldn't alert, got %d", len(alerts.created))
	}
}

// Two polls of one peer in a single scan batch: the repository lists them
// newest first, and reading them in that order turns a peer coming up into a
// peer leaving Established.
func TestObservationScanOnce_BGPPeerComingUpIsNotAFlap(t *testing.T) {
	t.Parallel()
	alerts := &fakeAlerts{}
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		bgpObs(at().Add(-time.Minute), []map[string]any{
			{"RemoteAddr": "192.0.2.1", "State": 3, "RemoteAS": 65001},
		}),
		bgpObs(at(), []map[string]any{
			{"RemoteAddr": "192.0.2.1", "State": 6, "RemoteAS": 65001},
		}),
	}}
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at,
	})
	_ = p.ScanOnce(context.Background())
	if len(alerts.created) != 0 {
		t.Errorf("Active -> Established raised %d alerts, want 0", len(alerts.created))
	}
}

// assertEvidence checks an alert's Metadata decodes to exactly want.
func assertEvidence[T comparable](t *testing.T, a *alertmodel.Alert, want T) {
	t.Helper()
	var got T
	dec := json.NewDecoder(strings.NewReader(a.Metadata))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil {
		t.Fatalf("metadata %s: %v", a.Metadata, err)
	}
	if got != want {
		t.Errorf("evidence = %+v, want %+v", got, want)
	}
}

func TestObservationScanOnce_DifferentTargetsTrackedIndependently(t *testing.T) {
	t.Parallel()
	alerts := &fakeAlerts{}
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		iftableObs("t-1", at().Add(-time.Minute), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 1},
		}),
		iftableObs("t-2", at().Add(-time.Minute), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 1},
		}),
		iftableObs("t-1", at(), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 2},
		}),
		iftableObs("t-2", at(), []map[string]any{
			{"IfIndex": 1, "IfName": "Gi0/0", "IfAdmin": 1, "IfOper": 2},
		}),
	}}
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: alerts, Settings: newFakeSettings(),
		Logger: silentLogger(), Now: at,
	})
	_ = p.ScanOnce(context.Background())
	if len(alerts.created) != 2 {
		t.Errorf("two targets transitioning should fire 2 alerts, got %d", len(alerts.created))
	}
}

func TestObservationScanOnce_PersistsMaxObservedAtAcrossKinds(t *testing.T) {
	t.Parallel()
	newer := at()
	older := at().Add(-2 * time.Hour)
	o := &fakeObservations{rows: []*observation.SNMPObservation{
		iftableObs("t-1", older, nil),
		bgpObs(newer, nil),
	}}
	s := newFakeSettings()
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: o, Alerts: &fakeAlerts{}, Settings: s,
		Logger: silentLogger(), Now: at,
	})
	_ = p.ScanOnce(context.Background())

	hw, _ := s.GetWithDefault(context.Background(), "alerts.observation.high_water", "")
	parsed, perr := time.Parse(time.RFC3339Nano, hw)
	if perr != nil {
		t.Fatalf("parse: %v", perr)
	}
	if !parsed.Equal(newer) {
		t.Errorf("high-water = %v, want %v", parsed, newer)
	}
}

// An empty scan used to leave the mark at zero, so every later tick walked the
// whole retention window again (seed#4371).
func TestObservationScanOnce_AnEmptyScanAdvancesTheMark(t *testing.T) {
	t.Parallel()
	retentionFloor := at().Add(time.Minute).AddDate(0, 0, -observation.RetentionDays)
	tests := []struct {
		name     string
		failKind string
		want     time.Time
	}{
		{"every kind empty", "", observation.AfterEmptyScan(time.Time{}, at())},
		{"a kind that failed may hold rows", "stp", retentionFloor},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			o := &fakeObservations{failKind: tt.failKind}
			now := at()
			p, err := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
				Observations: o, Alerts: &fakeAlerts{}, Settings: newFakeSettings(),
				Logger: silentLogger(), Now: func() time.Time { return now },
			})
			if err != nil {
				t.Fatal(err)
			}
			if err = p.ScanOnce(t.Context()); err != nil {
				t.Fatal(err)
			}
			o.bounds = nil
			now = now.Add(time.Minute)
			if err = p.ScanOnce(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(o.bounds) == 0 {
				t.Fatal("the second tick listed nothing")
			}
			for _, bound := range o.bounds {
				if !bound.Equal(tt.want) {
					t.Errorf("the second tick listed from %v, want %v", bound, tt.want)
				}
			}
		})
	}
}

func TestObservationPipeline_EngineName(t *testing.T) {
	t.Parallel()
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: &fakeObservations{},
		Alerts:       &fakeAlerts{},
		Settings:     newFakeSettings(),
		Logger:       silentLogger(),
		Now:          at,
	})
	if p.Name() != pipeline.ObservationPipelineName {
		t.Errorf("Name() = %q, want %q", p.Name(), pipeline.ObservationPipelineName)
	}
}

func TestObservationStartStop_Idempotent(t *testing.T) {
	t.Parallel()
	p, _ := pipeline.NewObservationPipeline(pipeline.ObservationConfig{
		Observations: &fakeObservations{},
		Alerts:       &fakeAlerts{},
		Settings:     newFakeSettings(),
		Logger:       silentLogger(),
		Now:          at,
		Interval:     500 * time.Millisecond,
	})
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := p.Start(context.Background()); err != nil {
		t.Fatalf("second Start: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := p.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}
