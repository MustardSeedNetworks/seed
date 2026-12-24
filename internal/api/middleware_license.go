// SPDX-License-Identifier: BUSL-1.1

package api

// middleware_license.go provides per-route license-tier gating. Wrap any
// handler that exposes a paid feature with Server.requireFeature so the
// route answers precondition (422) with the command that unlocks it when the
// active license doesn't cover the feature.

import (
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// requireFeature wraps `next` so it only runs when the active license
// includes `feature`; otherwise it answers with sendFeatureGate.
//
// A nil license manager is treated as "license disabled" (developer
// builds, tests with no manager wired) and permits all features — so
// the gating layer never breaks local development workflows.
func (s *Server) requireFeature(feature string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.hasFeature(feature) {
			next(w, r)

			return
		}

		s.sendFeatureGate(w, r, feature)
	}
}

// hasFeature reports whether the active license includes `feature`.
//
// A nil license manager is treated as "license disabled" (developer builds,
// tests with no manager wired) and permits everything, matching requireFeature.
func (s *Server) hasFeature(feature string) bool {
	mgr := s.licenseManager()

	return mgr == nil || mgr.HasFeature(feature)
}

// sendFeatureGate writes the refusal a gated surface answers with:
// precondition, naming the feature and the active tier, with the trial and
// activation commands as the next step.
//
// Split out of requireFeature because not every entitlement boundary is a whole
// route: a report is Pro because of the format it asks for, not because of the
// path it was posted to, so the handler has to be able to answer the same way
// the middleware would.
func (s *Server) sendFeatureGate(w http.ResponseWriter, r *http.Request, feature string) {
	tierName := license.TierFree.String()
	if mgr := s.licenseManager(); mgr != nil {
		tierName = license.EffectiveTier(mgr).String()
	}
	localizer := i18n.FromRequest(r)
	writeErr(w, r, apierr.New(apierr.Precondition,
		localizer.TWithData("errors.license.featureNotLicensed", map[string]any{"feature": feature, "tier": tierName}),
		s.upgradeHint(r, license.TierFor(feature))))
}

// trialAvailable reports whether to offer the trial. Beyond an install with
// a key or trial saved, that rules out one whose last run was licensed: its
// next step is that license.
func (s *Server) trialAvailable() bool {
	mgr := s.licenseManager()
	return mgr != nil && mgr.TrialAvailable() && s.licenseSaved.edition() == "" &&
		s.licenseStart.currentProblem(mgr) == nil
}

// upgradeHint is how this install gets a feature of the tier needs: by a restart
// once a license that includes it is saved, or by renewing its expired license
// only when that one included the feature. Only an administrator can do any of
// these, so everyone else is told to ask one.
func (s *Server) upgradeHint(r *http.Request, needs license.Tier) string {
	step := "keyHint"
	saved := s.licenseSaved.edition()
	switch mgr := s.licenseManager(); {
	case saved != "" && (saved != license.TierStarter.String() || needs == license.TierStarter):
		step = "restartFor"
	case s.trialAvailable():
		step = "trialHint"
	case saved == "" && mgr != nil && expiredTier(mgr) >= needs:
		step = "renewHint"
	}
	prefix := "errors.license."
	if !s.callerIsAdmin(r) {
		prefix += "askAdmin."
	}
	return i18n.FromRequest(r).TWithData(prefix+step, map[string]any{"tier": needs.String(), "edition": saved})
}

// expiredTier is the tier of a license that has expired, or else TierFree.
func expiredTier(mgr *license.Manager) license.Tier {
	if st := mgr.GetState(); st != nil && mgr.Term().State == fnd.TermExpired {
		return license.Tier(st.Tier)
	}
	return license.TierFree
}
