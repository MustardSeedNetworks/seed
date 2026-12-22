// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"

	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// auditResourceUser is the audit_log resource_type of an account change.
const auditResourceUser = "user"

// handleUserFactorsReset removes another user's second factors, for someone
// who lost their authenticator app or passkey: the authenticator app, every
// passkey and every session go, and the password alone signs in until they
// enrol again. The route takes an administrator and a step-up. An
// administrator's own factors are refused: turning TOTP off takes a current
// code, and this must not be a way around it.
func (s *Server) handleUserFactorsReset(w http.ResponseWriter, r *http.Request) {
	target := r.PathValue("username")
	caller := usernameFromContext(r)
	if caller == target {
		writeErr(w, r, apierr.New(apierr.Conflict, "You cannot reset your own sign-in factors here.",
			"Remove them from the Security page, or ask another administrator."))
		return
	}
	if !s.identityMFA.Available() {
		writeErr(w, r, errUserStoreUnavailable())
		return
	}
	removed, err := s.identityMFA.ResetFactors(r.Context(), target)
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

	logger := logging.FromContext(r.Context()).With("source", "admin_reset", "actor", caller)
	clientIP := s.proxies.ClientIP(r)
	if removed.TOTP {
		authlog.FactorChanged(r.Context(), logger, r, authlog.EventFactorRemoved, authlog.FactorTOTP, clientIP, target)
	}
	if removed.Passkeys > 0 {
		authlog.FactorChanged(
			r.Context(),
			logger,
			r,
			authlog.EventFactorRemoved,
			authlog.FactorPasskey,
			clientIP,
			target,
		)
	}
	s.recordAudit(r, "user.factors_reset", auditResourceUser, target, removed, mfa.Factors{})
	w.WriteHeader(http.StatusNoContent)
}
