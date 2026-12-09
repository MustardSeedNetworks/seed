package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

// The last result of a speed test or iperf3 run is readable by any signed-in
// user, so a viewer's Performance card shows it; any other kind is refused,
// since a job's own route is operator-only.
func TestLatestJobServesTheListedKindsOnly(t *testing.T) {
	t.Parallel()

	srv, runner := newJobsTestServer(t, jobs.Config{Retention: 0})
	if err := runner.Register(speedtestJobKind, func(context.Context, any, func(float64)) (any, error) {
		return SpeedtestResponse{Download: 412.5, Location: "Denver"}, nil
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	get := func(kind string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		srv.handleLatestJob(rr, httptest.NewRequest(http.MethodGet, "/api/v1/jobs/latest?kind="+kind, nil))
		return rr
	}

	rr := get(speedtestJobKind)
	if rr.Code != http.StatusOK || rr.Body.String() != "{\"job\":null}\n" {
		t.Fatalf("before any run: %d %s, want 200 with a null job", rr.Code, rr.Body.String())
	}

	id, err := runner.Submit(speedtestJobKind, nil)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	waitFor(t, "job succeeded", func() bool {
		j, ok := runner.Get(id)
		return ok && j.State == jobs.StateSucceeded
	})

	rr = get(speedtestJobKind)
	var got struct {
		Job struct {
			ID     string            `json:"id"`
			Result SpeedtestResponse `json:"result"`
		} `json:"job"`
	}
	if err = json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Job.ID != id || got.Job.Result.Download != 412.5 {
		t.Fatalf("latest = %+v, want job %s with its result", got.Job, id)
	}

	rr = get("device-config")
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("unlisted kind: status %d, want 400", rr.Code)
	}
	var refusal struct {
		Code  apierr.Code `json:"code"`
		Field string      `json:"field"`
		Hint  string      `json:"hint"`
	}
	if err = json.Unmarshal(rr.Body.Bytes(), &refusal); err != nil || refusal.Field != "kind" || refusal.Hint == "" {
		t.Fatalf("refusal = %+v (%v), want a kind field error with a next step", refusal, err)
	}
}
