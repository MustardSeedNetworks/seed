// SPDX-License-Identifier: BUSL-1.1

package api

// middleware_license.go provides per-route license-tier gating. Wrap any
// handler that exposes a paid feature with Server.requireFeature so the
// route answers precondition (422) with the command that unlocks it when the
// active license doesn't cover the feature.

import (
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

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
		localizer.TWithData("errors.license.upgradeHint", map[string]any{"tier": license.TierPro.String()})))
}
