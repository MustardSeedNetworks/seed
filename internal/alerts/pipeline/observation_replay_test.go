package pipeline_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// gatedObservations holds every replay read until release is closed or the
// caller's context ends, so a test can observe the pipeline mid-replay.
type gatedObservations struct {
	release chan struct{}
}

func (g *gatedObservations) LatestPerTarget(ctx context.Context, _ string) ([]*observation.SNMPObservation, error) {
	select {
	case <-g.release:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (*gatedObservations) List(context.Context, observation.ListOptions) ([]*observation.SNMPObservation, error) {
	return nil, nil
}

func newGatedPipeline(
	t *testing.T,
	cfg pipeline.ObservationConfig,
) (*pipeline.ObservationPipeline, *gatedObservations) {
	t.Helper()
	g := &gatedObservations{release: make(chan struct{})}
	cfg.Observations, cfg.Alerts, cfg.Settings = g, &fakeAlerts{}, newFakeSettings()
	cfg.Logger, cfg.Now, cfg.Interval = silentLogger(), at, time.Hour
	p, err := pipeline.NewObservationPipeline(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return p, g
}

// Start must not wait on the replay: on a large database it took ten minutes
// and held the HTTPS listener back with it (D-SEED-164).
func TestObservationStart_ReturnsBeforeReplayFinishes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p, g := newGatedPipeline(t, pipeline.ObservationConfig{})
	if p.ReplayPending() {
		t.Fatal("ReplayPending before Start, want false")
	}
	if err := p.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !p.ReplayPending() {
		t.Fatal("ReplayPending = false while the replay is held, want true")
	}
	close(g.release)
	<-p.Replayed()
	if p.ReplayPending() {
		t.Error("ReplayPending = true after the replay finished")
	}
	if err := p.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

func TestObservationStop_EndsAHeldReplay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p, _ := newGatedPipeline(t, pipeline.ObservationConfig{})
	if err := p.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := p.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	select {
	case <-p.Replayed():
	default:
		t.Fatal("Replayed still open after Stop returned")
	}
	if p.ReplayPending() {
		t.Error("ReplayPending = true after Stop")
	}
}

func TestObservationStart_WithoutReplayIsNeverPending(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	p, _ := newGatedPipeline(t, pipeline.ObservationConfig{DisableReplay: true})
	if err := p.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if p.ReplayPending() {
		t.Error("ReplayPending = true with replay disabled")
	}
	if err := p.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// Every target is primed, not only the newest two observations of each kind,
// so a device that was up before a restart and is down after it still
// alerts: an unprimed interface has no previous state and its first reading
// is never a transition (D-SEED-168).
func TestObservationRestart_AlertsEveryDeviceThatWentDown(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	const devices = 6
	up := []map[string]any{{"IfIndex": 1, "IfName": "Gi0/1", "IfAdmin": 1, "IfOper": 1}}
	down := []map[string]any{{"IfIndex": 1, "IfName": "Gi0/1", "IfAdmin": 1, "IfOper": 2}}
	o := &sinceObservations{}
	for i := range devices {
		target := fmt.Sprintf("sw-%d", i)
		o.rows = append(o.rows,
			iftableObs(target, at().Add(-3*time.Minute), up),
			iftableObs(target, at().Add(-2*time.Minute), up))
	}
	settings := newFakeSettings()
	if err := settings.Set(
		ctx,
		"alerts.observation.high_water",
		at().Add(-time.Minute).Format(time.RFC3339Nano),
	); err != nil {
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
	<-p.Replayed()
	if err = p.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	for i := range devices {
		o.rows = append(o.rows, iftableObs(fmt.Sprintf("sw-%d", i), at(), down))
	}
	if err = p.ScanOnce(ctx); err != nil {
		t.Fatalf("ScanOnce: %v", err)
	}
	if len(alerts.created) != devices {
		t.Fatalf("alerts = %d after %d devices went down across a restart, want %d",
			len(alerts.created), devices, devices)
	}
}
