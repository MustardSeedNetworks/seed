// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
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
// feature, with the way to get it as the next step.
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
		gate.RequiredFeature != "audit_pdf" || !strings.Contains(gate.Body.Hint, "Enter a Pro key in Settings") {
		t.Errorf("gate = %d %+v, want 422 precondition naming audit_pdf with the way to a key", w.Code, gate)
	}
}

// TestUpgradeHintFitsTheInstall: only an install that can still have the trial
// is offered it, and an expired license is renewed (D-SEED-239).
func TestUpgradeHintFitsTheInstall(t *testing.T) {
	t.Parallel()
	const (
		day   = 24 * time.Hour
		renew = "To renew, contact Mustard Seed Networks, then enter the new key in Settings > Account > License."
	)
	key := func(tier string) string { return "Enter a " + tier + " key in Settings > Account > License." }
	trial := func(tier string) string {
		return "Start a 14-day Pro trial, or enter a " + tier + " key, in Settings > Account > License."
	}
	paid := func(tier license.Tier, left time.Duration) func(*testing.T) *license.Manager {
		return func(t *testing.T) *license.Manager {
			t.Helper()
			return licensetest.PaidManager(t, tier, time.Now().Add(left), thisDevice(t))
		}
	}
	for _, tc := range []struct {
		name     string
		mgr      func(*testing.T) *license.Manager
		starter  string
		pro      string
		trial    bool
		daysLeft int
		expiry   bool
	}{
		{"never licensed", func(t *testing.T) *license.Manager {
			t.Helper()
			mgr, err := license.NewManagerWithDir(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			return mgr
		}, trial("Starter"), trial("Pro"), true, 0, false},
		{"trial used", withState(func(t *testing.T) license.ActivationState {
			t.Helper()
			return trialState(t, license.TrialDays+1)
		}), key("Starter"), key("Pro"), false, 0, false},
		{"31 days left", paid(license.TierStarter, 31*day), key("Starter"), key("Pro"), false, 0, true},
		{"30 days left", paid(license.TierStarter, 30*day), key("Starter"), key("Pro"), false, 30, true},
		{"last day", paid(license.TierStarter, time.Hour), key("Starter"), key("Pro"), false, 1, true},
		{"expired Starter", paid(license.TierStarter, -time.Hour), renew, key("Pro"), false, 0, true},
		{"expired Pro", paid(license.TierPro, -time.Hour), renew, renew, false, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := &Server{licenseMgr: tc.mgr(t)}
			req := httptest.NewRequest(http.MethodGet, "/api/v1/license", http.NoBody)
			for needs, want := range map[license.Tier]string{
				license.TierStarter: tc.starter, license.TierPro: tc.pro,
			} {
				if got := s.upgradeHint(req, needs); got != want {
					t.Errorf("hint for %s = %q, want %q", needs, got, want)
				}
			}
			resp := licenseStatusJSON(t, s)
			if resp.TrialAvailable != tc.trial || resp.DaysLeft != tc.daysLeft || resp.ExpiresAt.IsZero() == tc.expiry {
				t.Errorf("trialAvailable=%t daysLeft=%d expiresAt=%s, want %t, %d and an end: %t",
					resp.TrialAvailable, resp.DaysLeft, resp.ExpiresAt, tc.trial, tc.daysLeft, tc.expiry)
			}
		})
	}
}

// TestUpgradeHintAfterASave: once a license that includes the feature is saved,
// the hint is the restart, not another key.
func TestUpgradeHintAfterASave(t *testing.T) {
	t.Parallel()
	restart := func(edition string) string { return "Saved: " + edition + ". Restart Seed to use it." }
	for _, tc := range []struct{ saved, starter, pro string }{
		{"Pro", restart("Pro"), restart("Pro")},
		{trialEdition, restart(trialEdition), restart(trialEdition)},
		{"Starter", restart("Starter"), "Enter a Pro key in Settings > Account > License."},
	} {
		t.Run(tc.saved, func(t *testing.T) {
			t.Parallel()
			s := &Server{licenseMgr: licensetest.PaidManager(
				t, license.TierPro, time.Now().Add(-time.Hour), thisDevice(t))}
			s.licenseSaved.set(tc.saved)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/reports", http.NoBody)
			if got := s.upgradeHint(req, license.TierStarter); got != tc.starter {
				t.Errorf("hint for Starter = %q, want %q", got, tc.starter)
			}
			if got := s.upgradeHint(req, license.TierPro); got != tc.pro {
				t.Errorf("hint for Pro = %q, want %q", got, tc.pro)
			}
		})
	}
}

// TestUpgradeHintAsksAnAdministrator: only an administrator can change the
// license or restart, so nobody else is told to.
func TestUpgradeHintAsksAnAdministrator(t *testing.T) {
	t.Parallel()
	s, _ := ssoGateServerWithDB(t)
	hints := func(user string) map[string]string {
		req := newAuthedRequest(http.MethodGet, "/api/v1/reports", nil, user)
		got := map[string]string{}
		s.licenseMgr = licensetest.PaidManager(t, license.TierPro, time.Now().Add(-time.Hour), thisDevice(t))
		got["renew"] = s.upgradeHint(req, license.TierPro)
		s.licenseSaved.set("Pro")
		got["restart"] = s.upgradeHint(req, license.TierPro)
		s.licenseSaved.set("")
		s.licenseMgr = licensetest.PaidManager(t, license.TierStarter, time.Now().Add(time.Hour), thisDevice(t))
		got["key"] = s.upgradeHint(req, license.TierPro)
		mgr, err := license.NewManagerWithDir(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		s.licenseMgr = mgr
		got["trial"] = s.upgradeHint(req, license.TierPro)
		return got
	}
	ask := map[string]string{
		"renew":   "Ask an administrator to renew the license.",
		"restart": "Saved: Pro. Ask an administrator to restart Seed.",
		"key":     "Ask an administrator to enter a Pro key.",
		"trial":   "Ask an administrator to start a 14-day Pro trial or to enter a Pro key.",
	}
	for _, user := range []string{"viewer", "operator"} {
		if got := hints(user); !maps.Equal(got, ask) {
			t.Errorf("hints for the %s = %v, want %v", user, got, ask)
		}
	}
	for step, hint := range hints("admin") {
		if strings.Contains(hint, "administrator") {
			t.Errorf("%s hint for the administrator = %q", step, hint)
		}
	}
}
