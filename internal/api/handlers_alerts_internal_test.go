package api

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

// newAlertsTestServer mirrors newTopologyTestServer but exists as
// its own helper so the per-handler test file stays self-contained.
func newAlertsTestServer(t *testing.T) (*Server, *database.DB) {
	t.Helper()
	db := newTestDB(t)
	s := &Server{}
	s.persist = app.NewPersistence(db)
	s.alertInbox = app.NewAlertInbox(s.persistence)
	return s, db
}

// seedAlert inserts one alert via the repository and returns its
// generated ID.
func seedAlert(t *testing.T, db *database.DB, severity string) int64 {
	t.Helper()
	a := &alerts.Alert{
		Type:     alerts.TypeConnectivity,
		Severity: severity,
		Title:    "test alert",
		Message:  "for testing",
		Source:   "10.0.0.1",
	}
	if err := db.Alerts().Create(context.Background(), a); err != nil {
		t.Fatalf("seed alert: %v", err)
	}
	return a.ID
}

func TestHandleAlerts_ReturnsList(t *testing.T) {
	s, db := newAlertsTestServer(t)
	seedAlert(t, db, alerts.SeverityWarning)
	seedAlert(t, db, alerts.SeverityError)

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/alerts", http.NoBody)
	w := httptest.NewRecorder()
	s.handleAlerts(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Count  int              `json:"count"`
		Alerts []map[string]any `json:"alerts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Count != 2 {
		t.Errorf("count = %d, want 2", resp.Count)
	}
}

func TestHandleAlerts_SeverityFilter(t *testing.T) {
	s, db := newAlertsTestServer(t)
	seedAlert(t, db, alerts.SeverityWarning)
	seedAlert(t, db, alerts.SeverityError)

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/alerts?severity=error", http.NoBody)
	w := httptest.NewRecorder()
	s.handleAlerts(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var resp struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Count != 1 {
		t.Errorf("count = %d, want 1 (only error severity)", resp.Count)
	}
}

func TestHandleAlerts_InvalidSinceReturns400(t *testing.T) {
	s, _ := newAlertsTestServer(t)
	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/alerts?since=not-a-date", http.NoBody)
	w := httptest.NewRecorder()
	s.handleAlerts(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestHandleAlertAction_Acknowledge(t *testing.T) {
	s, db := newAlertsTestServer(t)
	id := seedAlert(t, db, alerts.SeverityWarning)

	url := APIVersionPrefix + "/alerts/" + strconv.FormatInt(id, 10) + "/acknowledge"
	req := httptest.NewRequest(http.MethodPost, url, http.NoBody)
	req = req.WithContext(auth.WithUsername(req.Context(), "alice"))
	w := httptest.NewRecorder()
	routed(alertAcknowledgePath, s.handleAlertAcknowledge)(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}

	// Verify the row actually flipped via the repo.
	alert, err := db.Alerts().Get(context.Background(), id)
	if err != nil {
		t.Fatalf("get alert: %v", err)
	}
	if !alert.Acknowledged {
		t.Error("alert should be acknowledged in DB")
	}
	if alert.AcknowledgedBy == nil || *alert.AcknowledgedBy != "alice" {
		t.Errorf("acknowledgedBy = %v, want alice", alert.AcknowledgedBy)
	}
}

func TestHandleAlertAction_Resolve(t *testing.T) {
	s, db := newAlertsTestServer(t)
	id := seedAlert(t, db, alerts.SeverityWarning)

	url := APIVersionPrefix + "/alerts/" + strconv.FormatInt(id, 10) + "/resolve"
	req := httptest.NewRequest(http.MethodPost, url, http.NoBody)
	w := httptest.NewRecorder()
	routed(alertResolvePath, s.handleAlertResolve)(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}

	alert, _ := db.Alerts().Get(context.Background(), id)
	if !alert.Resolved {
		t.Error("alert should be resolved in DB")
	}
}

func TestHandleAlertAction_BadIDReturns400(t *testing.T) {
	s, _ := newAlertsTestServer(t)
	for _, id := range []string{"abc", "0", "-1"} {
		t.Run(id, func(t *testing.T) {
			for pattern, h := range map[string]http.HandlerFunc{
				alertAcknowledgePath: s.handleAlertAcknowledge,
				alertResolvePath:     s.handleAlertResolve,
			} {
				path := strings.Replace(pattern, "{alertId}", id, 1)
				w := httptest.NewRecorder()
				routed(pattern, h)(w, httptest.NewRequest(http.MethodPost, path, http.NoBody))
				if w.Code != http.StatusBadRequest {
					t.Errorf("POST %s = %d, want 400", path, w.Code)
				}
			}
		})
	}
}

func TestHandleAlerts_PaginationLimitClamped(t *testing.T) {
	s, db := newAlertsTestServer(t)
	for range 5 {
		seedAlert(t, db, alerts.SeverityInfo)
	}
	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/alerts?limit=2", http.NoBody)
	w := httptest.NewRecorder()
	s.handleAlerts(w, req)
	var resp struct {
		Count int `json:"count"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Count != 2 {
		t.Errorf("count = %d, want 2 (limited)", resp.Count)
	}
}

func TestUsernameFromRequest_FallsBackToSystem(t *testing.T) {
	s := &Server{}
	r := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	if got := s.usernameFromRequest(r); got != "system" {
		t.Errorf("got %q, want system", got)
	}
}

// Make sure seedAlert + the underlying repo handle the createdAt
// default — without this test a regression elsewhere could leave
// the JSON encoder serializing a zero time and clients seeing
// "0001-01-01T00:00:00Z" instead of "".
func TestSeedAlert_HasNonZeroCreatedAt(t *testing.T) {
	_, db := newAlertsTestServer(t)
	id := seedAlert(t, db, alerts.SeverityWarning)
	alert, _ := db.Alerts().Get(context.Background(), id)
	if alert.CreatedAt.IsZero() {
		t.Error("CreatedAt should be auto-populated by repo")
	}
	if !alert.CreatedAt.Before(time.Now().UTC().Add(time.Minute)) {
		t.Errorf("CreatedAt looks wrong: %v", alert.CreatedAt)
	}
}

// The inbox can only show a receiver that stopped accepting if the list
// serves each channel's outcome (#2606, #2997); an alert never offered to a
// receiver carries no deliveries key at all.
func TestHandleAlerts_ServesEachChannelsDelivery(t *testing.T) {
	s, db := newAlertsTestServer(t)
	ctx := context.Background()
	offered := seedAlert(t, db, alerts.SeverityError)
	seedAlert(t, db, alerts.SeverityWarning)
	attemptedAt := time.Date(2026, 10, 4, 1, 0, 0, 0, time.UTC)
	const reason = "AUTH: 535 5.7.8 authentication credentials invalid"
	if err := db.Alerts().RecordDelivery(ctx, offered, alerts.ChannelEmail,
		alerts.DeliveryFailed, attemptedAt, reason); err != nil {
		t.Fatalf("record delivery: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/alerts", http.NoBody)
	w := httptest.NewRecorder()
	s.handleAlerts(w, req)
	var resp struct {
		Alerts []struct {
			ID         int64            `json:"id"`
			Deliveries []map[string]any `json:"deliveries"`
		} `json:"alerts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, a := range resp.Alerts {
		if a.ID != offered {
			if a.Deliveries != nil {
				t.Errorf("alert %d was never offered to a receiver but serves %v", a.ID, a.Deliveries)
			}
			continue
		}
		want := map[string]any{
			"channel": "email", "status": "failed",
			"attemptedAt": "2026-10-04T01:00:00Z", "error": reason,
		}
		if len(a.Deliveries) != 1 || !maps.Equal(a.Deliveries[0], want) {
			t.Errorf("alert %d deliveries = %v, want [%v]", a.ID, a.Deliveries, want)
		}
	}
}

// An escalation ladder is keyed by the alert's rule, so the inbox serves the
// rule, and the stage the alert was last escalated to (P-B2). An alert that
// was never escalated carries neither escalation key.
func TestHandleAlerts_ServesRuleAndEscalation(t *testing.T) {
	s, db := newAlertsTestServer(t)
	ctx := context.Background()
	escalated := &alerts.Alert{
		Type: alerts.TypeConnectivity, Severity: alerts.SeverityError,
		Title: "Interface eth0 down", Source: "t-1", Rule: "snmp-interface-down",
	}
	if err := db.Alerts().Create(ctx, escalated); err != nil {
		t.Fatalf("create: %v", err)
	}
	quiet := seedAlert(t, db, alerts.SeverityWarning)
	at := time.Date(2026, 10, 4, 7, 16, 47, 0, time.UTC)
	if moved, err := db.Alerts().AdvanceEscalation(ctx, escalated.ID, 0, nil, 2, at); err != nil || !moved {
		t.Fatalf("advance: %v, %v", moved, err)
	}

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/alerts", http.NoBody)
	w := httptest.NewRecorder()
	s.handleAlerts(w, req)
	var resp struct {
		Alerts []map[string]any `json:"alerts"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	for _, a := range resp.Alerts {
		switch int64(a["id"].(float64)) {
		case escalated.ID:
			if a["rule"] != "snmp-interface-down" || a["escalationStage"] != float64(2) ||
				a["escalatedAt"] != "2026-10-04T07:16:47Z" {
				t.Errorf("escalated alert serves rule %v, stage %v at %v",
					a["rule"], a["escalationStage"], a["escalatedAt"])
			}
		case quiet:
			for _, key := range []string{"rule", "escalationStage", "escalatedAt"} {
				if v, ok := a[key]; ok {
					t.Errorf("alert with no rule and no escalation serves %s = %v", key, v)
				}
			}
		}
	}
}
