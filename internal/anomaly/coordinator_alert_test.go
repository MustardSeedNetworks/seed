package anomaly_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
)

// fakeSink records the transitions a Coordinator hands its AlertSink.
type fakeSink struct {
	raised    []string // record ids, in order
	escalated []string // "id severity"
	resolved  []string
	fail      int // how many Raise calls fail first
}

func (f *fakeSink) Raise(_ context.Context, _ anomaly.Def, rec anomaly.Record) error {
	if f.fail > 0 {
		f.fail--
		return errors.New("alerts: insert failed")
	}
	f.raised = append(f.raised, rec.ID)
	return nil
}

func (f *fakeSink) Escalate(_ context.Context, _ anomaly.Def, rec anomaly.Record) error {
	f.escalated = append(f.escalated, rec.ID+" "+string(rec.Anomaly.Severity))
	return nil
}

func (f *fakeSink) Resolve(_ context.Context, ids []string, _ time.Time) error {
	f.resolved = append(f.resolved, ids...)
	return nil
}

const (
	defRaising = "port-errors"
	defQuiet   = "weak-signal"
)

func alertTestCatalog(t *testing.T) *anomaly.Catalog {
	t.Helper()
	c, err := anomaly.NewCatalog(
		anomaly.Def{
			ID: defRaising, Category: anomaly.CategoryNetHealth, DefaultSeverity: anomaly.SeverityWarning,
			Title: "Port errors", Description: "d", Impact: "i", Recommendation: "r", RaisesAlert: true,
		},
		anomaly.Def{
			ID: defQuiet, Category: anomaly.CategoryRF, DefaultSeverity: anomaly.SeverityWarning,
			Title: "Weak signal", Description: "d", Impact: "i", Recommendation: "r",
		},
	)
	if err != nil {
		t.Fatalf("NewCatalog: %v", err)
	}
	return c
}

func detection(def string, source anomaly.Source, id string) anomaly.Detection {
	return anomaly.Detection{
		DefKey: def, Source: source,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: id},
	}
}

// step is one thing that happens to the Coordinator, at an offset from the start.
type step struct {
	op  string // observe, prune (an hour of silence after at) or recover
	det anomaly.Detection
	at  time.Duration
}

func (s step) apply(ctx context.Context, c *anomaly.Coordinator, base time.Time) error {
	at := base.Add(s.at)
	var err error
	switch s.op {
	case "observe":
		err = c.Observe(ctx, s.det, at)
	case "prune":
		_, err = c.Prune(ctx, s.det.Source, at.Add(time.Hour))
	case "recover":
		_, err = c.ResolveSubject(ctx, s.det.Subject, at)
	}
	return err
}

func observeAt(d anomaly.Detection, minutes int) step {
	return step{op: "observe", det: d, at: time.Duration(minutes) * time.Minute}
}

// TestCoordinatorAlertSink drives one instance through the transitions the
// bridge keys on: an instance raises once while open, however often it recurs
// or escalates; it resolves when it clears, by either path; it raises again
// only after clearing; and a type that has not opted in never raises.
func TestCoordinatorAlertSink(t *testing.T) {
	t.Parallel()
	base := time.Unix(10_000, 0)
	snmp := detection(defRaising, anomaly.SourceSNMP, "sw1/Gi0/1")
	id := anomaly.RecordID(defRaising, snmp.Subject)
	recurring := make([]step, 0, 7)
	for i := range 7 { // past the escalation threshold of 5
		recurring = append(recurring, observeAt(snmp, i))
	}

	tests := []struct {
		name          string
		steps         []step
		wantRaised    []string
		wantEscalated []string
		wantResolved  []string
	}{
		{
			name:       "raise once on open",
			steps:      []step{observeAt(snmp, 0)},
			wantRaised: []string{id},
		},
		{
			name:          "recurrence and escalation update without a second alert",
			steps:         recurring,
			wantRaised:    []string{id},
			wantEscalated: []string{id + " error"}, // the fifth detection escalates once
		},
		{
			name: "a detection at a higher severity escalates the open instance",
			steps: []step{
				observeAt(snmp, 0),
				observeAt(withSeverity(snmp, anomaly.SeverityCritical), 1),
				observeAt(snmp, 2),
			},
			wantRaised:    []string{id},
			wantEscalated: []string{id + " critical", id + " warning"},
		},
		{
			name:         "prune resolves the cleared instance",
			steps:        []step{observeAt(snmp, 0), {op: "prune", det: snmp}},
			wantRaised:   []string{id},
			wantResolved: []string{id},
		},
		{
			name:         "explicit recovery resolves the cleared instance",
			steps:        []step{observeAt(snmp, 0), {op: "recover", det: snmp, at: time.Minute}},
			wantRaised:   []string{id},
			wantResolved: []string{id},
		},
		{
			name:         "recurrence after resolve raises a new alert",
			steps:        []step{observeAt(snmp, 0), {op: "prune", det: snmp}, observeAt(snmp, 120)},
			wantRaised:   []string{id, id},
			wantResolved: []string{id},
		},
		{
			name: "a type that has not opted in raises nothing, from any source",
			steps: []step{
				observeAt(detection(defQuiet, anomaly.SourceWiFi, "wifi"), 0),
				observeAt(detection(defQuiet, anomaly.SourceProbe, "probe"), 0),
				observeAt(detection(defQuiet, anomaly.SourceSNMP, "snmp"), 0),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			sink := &fakeSink{}
			c := anomaly.NewCoordinator(anomaly.NewEngine(alertTestCatalog(t)), newFakeStore())
			c.SetAlertSink(sink)
			for i, s := range tt.steps {
				if err := s.apply(context.Background(), c, base); err != nil {
					t.Fatalf("step %d (%s): %v", i, s.op, err)
				}
			}
			if !slices.Equal(sink.raised, tt.wantRaised) {
				t.Errorf("raised %v, want %v", sink.raised, tt.wantRaised)
			}
			if !slices.Equal(sink.escalated, tt.wantEscalated) {
				t.Errorf("escalated %v, want %v", sink.escalated, tt.wantEscalated)
			}
			if !slices.Equal(sink.resolved, tt.wantResolved) {
				t.Errorf("resolved %v, want %v", sink.resolved, tt.wantResolved)
			}
		})
	}
}

func withSeverity(d anomaly.Detection, sev anomaly.Severity) anomaly.Detection {
	d.Severity = sev
	return d
}

// TestCoordinatorAlertSinkSkipsRestoredInstances is the restart case: an
// instance Load restores was raised before the restart, so observing it again
// is a recurrence and raises nothing, while its clearing still resolves.
func TestCoordinatorAlertSinkSkipsRestoredInstances(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	store := newFakeStore()
	base := time.Unix(10_000, 0)
	snmp := detection(defRaising, anomaly.SourceSNMP, "sw1/Gi0/1")

	before := anomaly.NewCoordinator(anomaly.NewEngine(alertTestCatalog(t)), store)
	if err := before.Observe(ctx, snmp, base); err != nil {
		t.Fatalf("Observe before restart: %v", err)
	}

	sink := &fakeSink{}
	after := anomaly.NewCoordinator(anomaly.NewEngine(alertTestCatalog(t)), store)
	if n, err := after.Load(ctx); err != nil || n != 1 {
		t.Fatalf("Load = %d, %v; want 1 restored", n, err)
	}
	after.SetAlertSink(sink)
	if err := after.Observe(ctx, snmp, base.Add(5*time.Minute)); err != nil {
		t.Fatalf("Observe after restart: %v", err)
	}
	if len(sink.raised) != 0 {
		t.Errorf("raised %v after restart, want none", sink.raised)
	}
	if _, err := after.Prune(ctx, anomaly.SourceSNMP, base.Add(time.Hour)); err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if want := []string{anomaly.RecordID(defRaising, snmp.Subject)}; !slices.Equal(sink.resolved, want) {
		t.Errorf("resolved %v, want %v", sink.resolved, want)
	}
}

// A failed alert insert is retried on the next detection or flush, and the
// alert is raised once (#4096).
func TestCoordinatorRetriesAFailedRaise(t *testing.T) {
	t.Parallel()
	base := time.Unix(10_000, 0)
	snmp := detection(defRaising, anomaly.SourceSNMP, "sw1/Gi0/1")
	observe := func(ctx context.Context, c *anomaly.Coordinator) error {
		return c.Observe(ctx, snmp, base.Add(time.Minute))
	}
	flush := func(ctx context.Context, c *anomaly.Coordinator) error { return c.Flush(ctx) }
	for name, retry := range map[string]func(context.Context, *anomaly.Coordinator) error{
		"next detection": observe, "next flush": flush,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sink := &fakeSink{fail: 2}
			c := anomaly.NewCoordinator(anomaly.NewEngine(alertTestCatalog(t)), newFakeStore())
			c.SetAlertSink(sink)
			if err := c.Observe(t.Context(), snmp, base); err == nil {
				t.Fatal("Observe hid the failed raise")
			}
			if err := retry(t.Context(), c); err == nil {
				t.Fatal("the second failed raise was hidden")
			}
			for range 2 {
				if err := retry(t.Context(), c); err != nil {
					t.Fatalf("retry: %v", err)
				}
			}
			if want := []string{anomaly.RecordID(defRaising, snmp.Subject)}; !slices.Equal(sink.raised, want) {
				t.Errorf("raised %v, want %v", sink.raised, want)
			}
		})
	}
}
