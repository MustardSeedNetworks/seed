// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"log/slog"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"

	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
)

// errSelfFactorsReset refuses a reset of the caller's own factors: turning TOTP
// off takes a current code, and this must not be a way around it.
func errSelfFactorsReset() error {
	return apierr.New(apierr.Conflict, "You cannot reset your own sign-in factors here.",
		"Remove them under Settings > Account, or ask another administrator.")
}

// logFactorsRemoved logs each kind of second factor taken from username.
func (s *Server) logFactorsRemoved(r *http.Request, logger *slog.Logger, removed mfa.Factors, username string) {
	var kinds []authlog.Factor
	if removed.TOTP {
		kinds = append(kinds, authlog.FactorTOTP)
	}
	if removed.Passkeys > 0 {
		kinds = append(kinds, authlog.FactorPasskey)
	}
	for _, kind := range kinds {
		authlog.FactorChanged(r.Context(), logger, r, authlog.EventFactorRemoved, kind, s.proxies.ClientIP(r), username)
	}
}
