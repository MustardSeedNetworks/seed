// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// TestRootsPathRequiresPro asserts the path-analysis route returns
// the licence refusal (422) for unlicensed (Free) callers and routes
// through to the handler for Pro-trial callers. Subsumes the manual
// proof that PR-B5's requireFeature wiring works end-to-end.
func TestRootsPathRequiresPro(t *testing.T) {
	t.Parallel()
	s, mgr, _ := apiTokenTestSetup(t)
	// setupRoutes is normally called by NewServer; the test helper
	// skips it (the helper builds a Server directly). Invoke it here
	// so the /path/path mux entry exists.
	s.setupRoutes()

	// 1. No license → 422.
	req := httptest.NewRequest(http.MethodPost, APIVersionPrefix+"/path/path", http.NoBody)
	req = req.WithContext(auth.WithUsername(req.Context(), "alice"))
	w := httptest.NewRecorder()
	s.Mux().ServeHTTP(w, req)
	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("free tier: status = %d, want 422; body=%s", w.Code, w.Body.String())
	}
	var body featureGate
	if decErr := json.NewDecoder(w.Body).Decode(&body); decErr != nil {
		t.Fatalf("decode 422 body: %v", decErr)
	}
	if body.RequiredFeature != "path_analysis" {
		t.Errorf("requiredFeature = %q, want %q", body.RequiredFeature, "path_analysis")
	}
	if body.CurrentTier != license.TierFree.String() {
		t.Errorf("currentTier = %q, want %q", body.CurrentTier, license.TierFree.String())
	}

	// 2. Start trial → Pro features → no longer 422. The handler may
	//    400/500 because it expects query params we don't supply, but
	//    crucially it must NOT 422. That's what we assert.
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
	req2 := httptest.NewRequest(http.MethodPost, APIVersionPrefix+"/path/path", http.NoBody)
	req2 = req2.WithContext(auth.WithUsername(req2.Context(), "alice"))
	w2 := httptest.NewRecorder()
	s.Mux().ServeHTTP(w2, req2)
	if w2.Code == http.StatusUnprocessableEntity {
		t.Errorf("trial license: status = 422 (should pass the gate); body=%s", w2.Body.String())
	}
}
