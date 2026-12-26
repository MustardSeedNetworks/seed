package api

// profile_license_gates.go holds the licence gate a new profile passes.

import (
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// enforceMultiClientGate returns true if the request may proceed and writes a
// 422 + returns false when the operator has reached the Free/Starter 1-profile
// cap and lacks the `multi_client` feature. The first profile (bootstrap) is
// always allowed so a fresh install is functional on any tier; this gate fires
// only when creating a 2nd or later profile.
//
// MSP positioning: customer-facing copy always calls these "client profiles."
// The internal feature key stays `multi_client`.
func (s *Server) enforceMultiClientGate(w http.ResponseWriter, r *http.Request) bool {
	logger := logging.FromContext(r.Context())

	if !s.profiles.Available() {
		// No DB → no profile count to compare; fall through. The downstream
		// handler returns a service-unavailable error.
		return true
	}

	count, err := s.profiles.Count(r.Context())
	if err != nil {
		logger.WarnContext(r.Context(), "multi_client gate: failed to count profiles", "error", err)
		// Fail open — refusing to gate is safer than blocking the operator when
		// the DB hiccups. CI catches it as a real error.
		return true
	}
	if count < 1 {
		// First-ever profile is always free.
		return true
	}

	// 2nd+ profile. Check the license.
	if s.hasFeature("multi_client") {
		return true
	}

	localizer := i18n.FromRequest(r)
	writeErr(w, r, apierr.New(apierr.Precondition, localizer.T("errors.profile.multiClientRequired"),
		s.upgradeHint(r, license.TierPro)))
	return false
}
