package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

func newHistoryServer(t *testing.T) (*Server, *database.DB) {
	t.Helper()
	db := newTestDB(t)
	s := &Server{}
	s.persist = app.NewPersistence(db)
	s.historyQueries = app.NewHistory(s.persistence)
	s.flows = app.NewFlows(s.persistence)
	return s, db
}

func historyRequest(t *testing.T, path string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	return req.WithContext(auth.WithClientID(req.Context(), database.DefaultClientID))
}

// A request that cannot be attributed to a tenant must not be answered with
// the default tenant's history.
func TestProbeHistoryRefusesARequestWithNoClientClaim(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	s, _ := newHistoryServer(t)
	routed(historyProbePath, s.handleProbeHistory)(rec,
		httptest.NewRequest(http.MethodGet, "/api/v1/history/probes/p1", nil))

	require.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestProbeHistoryRejectsAnUnusableRange(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"yesterday", "-24h", "0h", "7 d", "d", "1w"} {
		t.Run(raw, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			s, _ := newHistoryServer(t)
			routed(historyProbePath, s.handleProbeHistory)(rec,
				historyRequest(t, "/api/v1/history/probes/p1?range="+url.QueryEscape(raw)))

			require.Equal(t, http.StatusBadRequest, rec.Code, "range=%q", raw)
		})
	}
}

// The probe id is one path segment: an empty or nested one is not a probe, so
// the router answers 404 rather than reading every probe.
func TestProbeHistoryRequiresOneProbeIDSegment(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"/api/v1/history/probes/", "/api/v1/history/probes/p1/extra"} {
		rec := httptest.NewRecorder()
		s, _ := newHistoryServer(t)
		routed(historyProbePath, s.handleProbeHistory)(rec, historyRequest(t, path))

		require.Equal(t, http.StatusNotFound, rec.Code, path)
	}
}

// The window is the contract the UI half draws against: it must say which
// resolution it served, whether the last bucket is still filling, and — when
// the tier retains less than was asked for — that it was clamped.
func TestProbeHistoryReportsTheServedWindow(t *testing.T) {
	t.Parallel()

	s, db := newHistoryServer(t)
	now := time.Now().UTC()
	require.NoError(t, db.Probes().CreateProbe(t.Context(), &database.Probe{
		ID: "p-window", ClientID: database.DefaultClientID,
		Kind: "ping", Target: "10.0.0.1", Enabled: true,
	}))
	require.NoError(t, db.Probes().RecordResult(t.Context(), &database.ProbeResult{
		ProbeID: "p-window", Kind: "ping", Timestamp: now.Add(-10 * time.Minute),
		Success: true, LatencyMs: 12,
	}))

	rec := httptest.NewRecorder()
	routed(historyProbePath, s.handleProbeHistory)(rec, historyRequest(t, "/api/v1/history/probes/p-window?range=24h"))
	require.Equal(t, http.StatusOK, rec.Code)

	var got ProbeHistoryResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Equal(t, "p-window", got.ProbeID)
	require.Equal(t, historyResolutionHourly, got.Window.Resolution)
	require.Equal(t, historySourceRaw, got.Window.Source,
		"a 24h window is inside every tier's raw horizon, so the open bucket is included")
	require.False(t, got.Window.Clamped)
	require.Equal(t, 1, got.Window.Days)
	require.Len(t, got.Points, 1)
	require.InDelta(t, 12.0, got.Points[0].AvgLatencyMs, 0.001)
}

// An empty series is `[]`, not `null`: the client should not have to tell "no
// data" from "no field".
func TestProbeHistoryServesAnEmptySeriesAsAnArray(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	s, _ := newHistoryServer(t)
	routed(historyProbePath, s.handleProbeHistory)(rec,
		historyRequest(t, "/api/v1/history/probes/never-run"))

	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), `"points":[]`)
}

// Anomaly history is a whole-deployment view, so it carries no client claim
// requirement, but it must still report its window.
func TestAnomalyHistoryReportsTheServedWindow(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	s, _ := newHistoryServer(t)
	s.handleAnomalyHistory(rec,
		historyRequest(t, "/api/v1/history/anomalies?range=3d"))
	require.Equal(t, http.StatusOK, rec.Code)

	var got AnomalyHistoryResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Equal(t, 3, got.Window.Days)
	require.Equal(t, historySourceRaw, got.Window.Source)
	require.Len(t, got.Days, 4, "every day in the inclusive range, quiet days included")
	for _, d := range got.Days {
		require.Zero(t, d.Count)
	}
}

// With no interface selected there is nothing to read: the series is served
// empty, as `[]`, not as an error, so the cards can say they are collecting.
func TestTelemetryHistoryWithNoInterfaceIsEmpty(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()
	s, _ := newHistoryServer(t)
	s.handleTelemetryHistory(rec, historyRequest(t, "/api/v1/history/telemetry"))

	require.Equal(t, http.StatusOK, rec.Code)
	var raw map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &raw))
	require.JSONEq(t, `[]`, string(raw["points"]))
	var got TelemetryHistoryResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Empty(t, got.Interface)
	// 24 buckets: the hour in progress and the 23 before it.
	require.Equal(t, 23*time.Hour, got.To.Truncate(time.Hour).Sub(got.From))
}
