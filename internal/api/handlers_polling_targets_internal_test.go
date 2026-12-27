package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/polling"
)

// newPollingTargetsTestServer returns a Server with only the bits
// the polling-targets handlers touch.
func newPollingTargetsTestServer(t *testing.T) (*Server, *database.DB) {
	t.Helper()
	db := newTestDB(t)
	s := &Server{}
	s.persist = app.NewPersistence(db)
	s.pollingTargets = app.NewPollingTargets(s.persistence, s.pollingTargetLimit)
	return s, db
}

// testClientID is the tenant every request in this file is authenticated as.
const testClientID = database.DefaultClientID

// withClaim attaches the test session's client claim, which every
// polling-targets route now requires. A request without one is a 401, so this
// helper is what makes a test request represent an authenticated caller rather
// than an anonymous one. Tests that want the anonymous case simply skip it.
func withClaim(req *http.Request) *http.Request {
	return req.WithContext(auth.WithClientID(req.Context(), testClientID))
}

// The by-id patterns the route table registers, for tests that call a by-id
// handler directly.
const (
	pollingTargetPath    = pollingTargetsPath + "/{targetId}"
	deviceCredentialPath = deviceCredentialsPath + "/{credentialId}"
	alertRulePath        = alertRulesPath + "/{ruleId}"
	jobPath              = jobsPath + "/{jobId}"
	tokenPath            = APIVersionPrefix + "/tokens/{tokenId}"
	userPath             = APIVersionPrefix + "/users/{username}"
	historyProbePath     = APIVersionPrefix + "/history/probes/{probeId}"
	topologyNodePath     = APIVersionPrefix + "/topology/nodes/{nodeId}"
	alertAcknowledgePath = alertsPath + "/{alertId}/acknowledge"
	alertResolvePath     = alertsPath + "/{alertId}/resolve"

	vulnFindingStatusPath  = vulnFindingsPath + "/{findingId}/status"
	vulnFindingHistoryPath = vulnFindingsPath + "/{findingId}/history"
	capturePath            = APIVersionPrefix + "/captures/{captureId}"
)

// routed serves h behind pattern on its own mux, so a handler that reads
// r.PathValue sees the values the daemon's router gives it.
func routed(pattern string, h http.HandlerFunc) http.HandlerFunc {
	mux := http.NewServeMux()
	mux.HandleFunc(pattern, h)
	return mux.ServeHTTP
}

// seedTarget inserts a polling target via the repo and returns it.
func seedTarget(t *testing.T, db *database.DB, name string) *polling.Target {
	return seedTargetFor(t, db, testClientID, name)
}

// seedTargetFor inserts a polling target owned by clientID.
func seedTargetFor(t *testing.T, db *database.DB, clientID, name string) *polling.Target {
	t.Helper()
	target := &polling.Target{
		ClientID:        clientID,
		Name:            name,
		IPAddress:       "10.0.0.1",
		SNMPVersion:     "v2c",
		PollIntervalSec: 60,
		Enabled:         true,
		CollectorChain:  []string{"sys_info"},
	}
	if err := db.PollingTargets().Create(context.Background(), target); err != nil {
		t.Fatalf("seed target: %v", err)
	}
	return target
}

func postJSON(t *testing.T, body any) *http.Request {
	t.Helper()
	buf := &bytes.Buffer{}
	if err := json.NewEncoder(buf).Encode(body); err != nil {
		t.Fatalf("encode body: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, APIVersionPrefix+"/polling-targets", buf)
	req.Header.Set("Content-Type", "application/json")
	return withClaim(req)
}

func TestHandlePollingTargets_GETReturnsList(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	seedTarget(t, db, "router-1")
	seedTarget(t, db, "router-2")

	req := withClaim(httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/polling-targets", http.NoBody))
	w := httptest.NewRecorder()
	s.handlePollingTargets(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Count   int              `json:"count"`
		Targets []map[string]any `json:"targets"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Count != 2 {
		t.Errorf("count = %d, want 2", resp.Count)
	}
}

func TestHandlePollingTargets_POSTCreates(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	req := postJSON(t, map[string]any{
		"name":                "router-1",
		"ipAddress":           "10.0.0.1",
		"snmpVersion":         "v2c",
		"pollIntervalSeconds": 60,
		"enabled":             true,
	})
	w := httptest.NewRecorder()
	s.handlePollingTargets(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	if loc := w.Header().Get("Location"); loc == "" {
		t.Error("missing Location header on create")
	}
	var resp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["name"] != "router-1" || resp["ipAddress"] != "10.0.0.1" {
		t.Errorf("response = %+v", resp)
	}
	// Confirm the row landed in the DB.
	list, _ := db.PollingTargets().ListAll(context.Background(), testClientID)
	if len(list) != 1 {
		t.Errorf("db rows = %d, want 1", len(list))
	}
}

func TestHandlePollingTargets_POSTMissingNameReturns400(t *testing.T) {
	s, _ := newPollingTargetsTestServer(t)
	req := postJSON(t, map[string]any{"ipAddress": "10.0.0.1"})
	w := httptest.NewRecorder()
	s.handlePollingTargets(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestHandlePollingTargets_POSTMissingIPReturns400(t *testing.T) {
	s, _ := newPollingTargetsTestServer(t)
	req := postJSON(t, map[string]any{"name": "router-1"})
	w := httptest.NewRecorder()
	s.handlePollingTargets(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

// The form shows the refusal at the field, in the language of the page.
func TestAnAddressThatCannotBePolledIsRefused(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	stored := seedTarget(t, db, "router-1")
	// The Free licence has one target, so a new one is only looked at where there is none.
	empty, emptyDB := newPollingTargetsTestServer(t)
	for _, address := range []string{"10.0.0.1:161", "[2001:db8::1]", "core sw", "10.0.0.256"} {
		for language, says := range map[string]string{"en": "Enter an IP address", "es": "Introduzca una dirección IP"} {
			for _, method := range []string{http.MethodPost, http.MethodPut} {
				req := postJSON(t, map[string]any{"name": "router-2", "ipAddress": address})
				req.Method = method
				req.Header.Set("Accept-Language", language)
				w := httptest.NewRecorder()
				handler := empty.handlePollingTargets
				if method == http.MethodPut {
					req.SetPathValue("targetId", stored.ID)
					handler = s.handlePollingTargetByID
				}
				i18n.Middleware()(http.HandlerFunc(handler)).ServeHTTP(w, req)
				require.Equal(t, http.StatusBadRequest, w.Code, "%s %q", method, address)
				require.Contains(t, w.Body.String(), `"field":"ipAddress"`)
				require.Contains(t, w.Body.String(), says)
			}
		}
	}
	list, err := db.PollingTargets().ListAll(t.Context(), testClientID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, stored.IPAddress, list[0].IPAddress)
	list, err = emptyDB.PollingTargets().ListAll(t.Context(), testClientID)
	require.NoError(t, err)
	require.Empty(t, list)
}

func TestSpacesAroundAnAddressGo(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	w := httptest.NewRecorder()
	s.handlePollingTargets(w, postJSON(t, map[string]any{"name": "router-1", "ipAddress": " fe80::1%eth0 "}))
	require.Equal(t, http.StatusOK, w.Code)
	list, err := db.PollingTargets().ListAll(t.Context(), testClientID)
	require.NoError(t, err)
	require.Equal(t, "fe80::1%eth0", list[0].IPAddress)
}

// One stored before the address was checked stays in the list, marked.
func TestTheListMarksAnAddressThatCannotBePolled(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	seedTarget(t, db, "good")
	bad := seedTarget(t, db, "bad")
	_, err := db.Exec(t.Context(), "UPDATE polling_targets SET ip_address = '10.0.0.1:161' WHERE id = ?", bad.ID)
	require.NoError(t, err)

	w := httptest.NewRecorder()
	s.handlePollingTargets(w, withClaim(httptest.NewRequest(http.MethodGet, pollingTargetsPath, http.NoBody)))
	var list PollingTargetListResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
	usable := map[string]bool{}
	for _, target := range list.Targets {
		usable[target.Name] = target.AddressUsable
	}
	require.Equal(t, map[string]bool{"good": true, "bad": false}, usable)
}

func TestHandlePollingTargets_POSTUnknownFieldsReturns400(t *testing.T) {
	s, _ := newPollingTargetsTestServer(t)
	// "extra" isn't a known input field; the disallow-unknown-fields
	// decoder rejects the request.
	body := []byte(`{"name":"r","ipAddress":"10.0.0.1","extra":true}`)
	req := withClaim(
		httptest.NewRequest(http.MethodPost, APIVersionPrefix+"/polling-targets", bytes.NewReader(body)),
	)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.handlePollingTargets(w, req)
	if w.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", w.Code)
	}
}

func TestHandlePollingTargets_UnknownMethodReturns405(t *testing.T) {
	s, _ := newPollingTargetsTestServer(t)
	req := withClaim(httptest.NewRequest(http.MethodPatch, APIVersionPrefix+"/polling-targets", http.NoBody))
	w := httptest.NewRecorder()
	s.handlePollingTargets(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}

func TestHandlePollingTargetByID_GET(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	target := seedTarget(t, db, "router-1")

	req := withClaim(
		httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/polling-targets/"+target.ID, http.NoBody),
	)
	w := httptest.NewRecorder()
	routed(pollingTargetPath, s.handlePollingTargetByID)(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d", w.Code)
	}
	var resp map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp["id"] != target.ID {
		t.Errorf("id = %v, want %v", resp["id"], target.ID)
	}
}

func TestHandlePollingTargetByID_GETUnknownReturns404(t *testing.T) {
	s, _ := newPollingTargetsTestServer(t)
	req := withClaim(
		httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/polling-targets/no-such-id", http.NoBody),
	)
	w := httptest.NewRecorder()
	routed(pollingTargetPath, s.handlePollingTargetByID)(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestHandlePollingTargetByID_PUTUpdates(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	target := seedTarget(t, db, "old-name")

	buf := &bytes.Buffer{}
	_ = json.NewEncoder(buf).Encode(map[string]any{
		"name":                "new-name",
		"ipAddress":           "10.0.0.99",
		"snmpVersion":         "v2c",
		"pollIntervalSeconds": 120,
		"enabled":             false,
		"collectorChain":      []string{"sys_info", "if_table"},
	})
	req := withClaim(httptest.NewRequest(http.MethodPut, APIVersionPrefix+"/polling-targets/"+target.ID, buf))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	routed(pollingTargetPath, s.handlePollingTargetByID)(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", w.Code, w.Body.String())
	}
	// Re-fetch from DB to confirm.
	got, _ := db.PollingTargets().Get(context.Background(), testClientID, target.ID)
	if got.Name != "new-name" || got.IPAddress != "10.0.0.99" {
		t.Errorf("update didn't persist: %+v", got)
	}
	if got.Enabled {
		t.Error("Enabled should be false after update")
	}
}

func TestHandlePollingTargetByID_PUTUnknownReturns404(t *testing.T) {
	s, _ := newPollingTargetsTestServer(t)
	buf := &bytes.Buffer{}
	_ = json.NewEncoder(buf).Encode(map[string]any{
		"name":      "x",
		"ipAddress": "10.0.0.1",
	})
	req := withClaim(httptest.NewRequest(http.MethodPut, APIVersionPrefix+"/polling-targets/no-such-id", buf))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	routed(pollingTargetPath, s.handlePollingTargetByID)(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestHandlePollingTargetByID_DELETERemoves(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	target := seedTarget(t, db, "to-delete")

	req := withClaim(
		httptest.NewRequest(http.MethodDelete, APIVersionPrefix+"/polling-targets/"+target.ID, http.NoBody),
	)
	w := httptest.NewRecorder()
	routed(pollingTargetPath, s.handlePollingTargetByID)(w, req)
	if w.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", w.Code)
	}

	if _, err := db.PollingTargets().Get(context.Background(), testClientID, target.ID); err == nil {
		t.Error("target should be deleted from DB")
	}
}

func TestHandlePollingTargetByID_DELETEUnknownReturns404(t *testing.T) {
	s, _ := newPollingTargetsTestServer(t)
	req := withClaim(
		httptest.NewRequest(http.MethodDelete, APIVersionPrefix+"/polling-targets/no-such-id", http.NoBody),
	)
	w := httptest.NewRecorder()
	routed(pollingTargetPath, s.handlePollingTargetByID)(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestHandlePollingTargetByID_PATCHRejected(t *testing.T) {
	s, db := newPollingTargetsTestServer(t)
	target := seedTarget(t, db, "r-1")
	req := withClaim(
		httptest.NewRequest(http.MethodPatch, APIVersionPrefix+"/polling-targets/"+target.ID, http.NoBody),
	)
	w := httptest.NewRecorder()
	routed(pollingTargetPath, s.handlePollingTargetByID)(w, req)
	if w.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405", w.Code)
	}
}
