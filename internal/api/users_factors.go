// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"

	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// handleUserFactorsReset removes another user's second factors, for someone
// who lost their authenticator app or passkey: the authenticator app, every
// passkey, every API token and every session go, and the password alone signs in
// until they enrol again. The route takes an administrator and a step-up. An
// administrator's own factors are refused: turning TOTP off takes a current
// code, and this must not be a way around it.
func (s *Server) handleUserFactorsReset(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("username")
	caller := usernameFromContext(r)
	if caller == target {
		writeErr(w, r, apierr.New(apierr.Conflict, "You cannot reset your own sign-in factors here.",
			"Remove them on the Account security page, or ask another administrator."))
		return
	}
	if !s.identityMFA.Available() {
		writeErr(w, r, errUserStoreUnavailable())
		return
	}
	before := s.mfaStatus(r.Context(), target)
	revoked := s.tokensInForce(r.Context(), target)
	removed, err := s.identityMFA.ResetFactors(r.Context(), target, true)
	switch {
	case errors.Is(err, users.ErrUserNotFound):
		writeErr(w, r, errUserNotFound(target))
		return
	case err != nil:
		writeErr(w, r, internalErrMsg(r, err, "The user's sign-in factors could not be reset, so nothing changed."))
		return
	}
	// A recovery grant one of the removed passkeys earned must not outlive it.
	s.passkeyGrants.Clear()

	s.logFactorsRemoved(
		r,
		logging.FromContext(r.Context()).With("source", "admin_reset", "actor", caller),
		removed,
		target,
	)
	s.recordAudit(r, auditMFAUpdated, auditResourceUser, target, before, s.mfaStatus(r.Context(), target))
	s.recordTokensRevoked(r, revoked)
	w.WriteHeader(http.StatusNoContent)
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
