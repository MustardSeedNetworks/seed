// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// nopHandler is a handler that records whether it was reached and
// writes a fixed 200 body. Used to verify the middleware short-circuits
// on a feature-gate failure.
func nopHandler(seen *bool) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		*seen = true
		w.WriteHeader(http.StatusOK)
	}
}

func TestRequireFeature_AllowsWhenLicenseDisabled(t *testing.T) {
	t.Parallel()
	s, _, _ := apiTokenTestSetup(t)
	s.licenseMgr = nil // simulate dev build

	called := false
	h := s.requireFeature("any_feature", nopHandler(&called))
	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
	w := httptest.NewRecorder()
	h(w, req)

	if !called {
		t.Error("expected handler to run when license manager is nil")
	}
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
}

func TestRequireFeature_AllowsWhenFeaturePresent(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}

	called := false
	h := s.requireFeature("rest_api", nopHandler(&called))
	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
	w := httptest.NewRecorder()
	h(w, req)

	if !called {
		t.Error("expected handler to run when trial license has the feature")
	}
}

func TestRequireFeature_Blocks402WhenFeatureAbsent(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}

	called := false
	h := s.requireFeature("nonexistent_feature_xyz", nopHandler(&called))
	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
	w := httptest.NewRecorder()
	h(w, req)

	if called {
		t.Error("handler should not run when feature is missing")
	}
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("status = %d, want 422", w.Code)
	}

	var body featureGate
	if decErr := json.NewDecoder(w.Body).Decode(&body); decErr != nil {
		t.Fatalf("decode response: %v", decErr)
	}
	if body.Body.Code != apierr.Precondition {
		t.Errorf("Code = %q, want %q", body.Body.Code, apierr.Precondition)
	}
	if body.RequiredFeature != "nonexistent_feature_xyz" {
		t.Errorf("RequiredFeature = %q, want %q", body.RequiredFeature, "nonexistent_feature_xyz")
	}
	if body.Body.Hint == "" {
		t.Error("expected the upgrade commands in the hint")
	}
}

func TestRequireFeature_NoLicenseReturnsFreeTier(t *testing.T) {
	t.Parallel()
	s, _, _ := apiTokenTestSetup(t)
	// No StartTrial / Activate — state stays nil ⇒ Free tier.

	h := s.requireFeature("scheduled_reports", nopHandler(new(bool)))
	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/anything", http.NoBody)
	w := httptest.NewRecorder()
	h(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", w.Code)
	}
	var body featureGate
	_ = json.NewDecoder(w.Body).Decode(&body)
	if body.CurrentTier != license.TierFree.String() {
		t.Errorf("CurrentTier = %q, want %q", body.CurrentTier, license.TierFree.String())
	}
}

// featureGate is a licence-gate refusal as these tests read it: the fleet
// error body, plus the feature and tier its message names, so a test can tell
// which gate answered.
type featureGate struct {
	Body            apierr.Body
	RequiredFeature string
	CurrentTier     string
}

var featureGateMessage = regexp.MustCompile(
	"^The `([^`]+)` feature is not included in this install's (\\S+) licence\\.$",
)

func (g *featureGate) UnmarshalJSON(raw []byte) error {
	if err := json.Unmarshal(raw, &g.Body); err != nil {
		return err
	}
	if m := featureGateMessage.FindStringSubmatch(g.Body.Message); m != nil {
		g.RequiredFeature, g.CurrentTier = m[1], m[2]
	}
	return nil
}

// TestFeatureGateIsActionable: the refusal is a precondition naming the
// feature, with the trial and activation commands as the next step.
func TestFeatureGateIsActionable(t *testing.T) {
	t.Parallel()
	s := &Server{}
	w := httptest.NewRecorder()
	handler := i18n.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.sendFeatureGate(w, r, "audit_pdf")
	}))
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/v1/reports", http.NoBody))
	var gate featureGate
	if err := json.Unmarshal(w.Body.Bytes(), &gate); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusUnprocessableEntity || gate.Body.Code != apierr.Precondition ||
		gate.RequiredFeature != "audit_pdf" || !strings.Contains(gate.Body.Hint, "`seed license trial`") {
		t.Errorf("gate = %d %+v, want 422 precondition naming audit_pdf with the trial command", w.Code, gate)
	}
}
