package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	alertpipeline "github.com/MustardSeedNetworks/seed/internal/alerts/pipeline"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// heldReplay holds the alert pipeline's replay until release closes.
type heldReplay struct{ release chan struct{} }

func (h heldReplay) LatestPerTarget(ctx context.Context, _ string) ([]*observation.SNMPObservation, error) {
	select {
	case <-h.release:
		return nil, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (heldReplay) List(context.Context, observation.ListOptions) ([]*observation.SNMPObservation, error) {
	return nil, nil
}

// The engines start, and so the HTTPS listener binds, while the alert replay
// is still running; readiness reports it pending until it finishes
// (D-SEED-164). On seed-probe the replay held start-up for ten minutes.
func TestHealthReady_PendingUntilAlertReplayFinishes(t *testing.T) {
	db := newTestDB(t)
	s := &Server{
		engines:    engine.NewRegistry(nil),
		persist:    app.NewPersistence(db),
		licenseMgr: licenseManagerAt(t, license.TierPro),
	}
	held := heldReplay{release: make(chan struct{})}
	cfg := app.NewEnginePersistence(app.NewPersistence(db)).ObservationAlerts
	cfg.Observations, cfg.Interval = held, time.Hour
	s.initAlertPipelines(app.NewEnginePersistence(app.NewPersistence(db)).ListenerAlerts, cfg)
	t.Cleanup(func() { _ = s.engines.Stop(context.Background()) })

	ready := func() (int, ReadinessResponse) {
		t.Helper()
		rec := httptest.NewRecorder()
		s.handleHealthReady(rec, httptest.NewRequest(http.MethodGet, "/health/ready", http.NoBody))
		var body ReadinessResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		return rec.Code, body
	}

	if code, _ := ready(); code != http.StatusOK {
		t.Fatalf("before start: status = %d, want 200", code)
	}
	s.startBackgroundEngines() // returns with the replay still held
	code, body := ready()
	if code != http.StatusServiceUnavailable || body.Checks["alert_replay"].Status != "pending" {
		t.Fatalf("during replay: status = %d, checks = %+v; want 503 with alert_replay pending", code, body.Checks)
	}

	close(held.release)
	<-s.alertReplay.(*alertpipeline.ObservationPipeline).Replayed()
	if code, body = ready(); code != http.StatusOK || body.Checks["alert_replay"].Status != "ok" {
		t.Fatalf("after replay: status = %d, checks = %+v; want 200", code, body.Checks)
	}
}
