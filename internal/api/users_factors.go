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

// resetSignIn is an administrator's reset of how another user signs in: a new
// password, their second factors, or both, in one write that also ends their
// sessions and revokes their API tokens. The caller's own account never gets
// here (checkUserUpdateAuthorization). Returns false (and writes the error
// response) when nothing was changed.
func (s *Server) resetSignIn(w http.ResponseWriter, r *http.Request, target string, req *UpdateUserRequest) bool {
	if !s.identityMFA.Available() {
		writeErr(w, r, errUserStoreUnavailable())
		return false
	}
	reset := mfa.SignInReset{Factors: req.ResetFactors, Tokens: true}
	if req.Password != "" {
		hash, ok := s.hashResetPassword(w, r, target, req.Password)
		if !ok {
			return false
		}
		reset.PasswordHash = hash
	}
	revoked := s.tokensInForce(r.Context(), target)
	before := s.mfaStatus(r.Context(), target)
	removed, err := s.identityMFA.ResetSignIn(r.Context(), target, reset)
	switch {
	case errors.Is(err, users.ErrUserNotFound):
		writeErr(w, r, errUserNotFound(target))
		return false
	case err != nil:
		writeErr(w, r, internalErrMsg(r, err, "The user's sign-in could not be reset, so nothing changed."))
		return false
	}
	// A recovery grant earned before this, perhaps with a passkey it removed,
	// must not outlive it.
	s.passkeyGrants.Clear()

	s.recordTokensRevoked(r, revoked)
	if req.ResetFactors {
		logger := logging.FromContext(r.Context()).With("source", "admin_reset", "actor", usernameFromContext(r))
		s.logFactorsRemoved(r, logger, removed, target)
		s.recordAudit(r, auditMFAUpdated, auditResourceUser, target, before, s.mfaStatus(r.Context(), target))
	}
	return true
}

// hashResetPassword checks and hashes the password an administrator chose for
// target. Returns false (and writes the error response) when it is refused.
func (s *Server) hashResetPassword(w http.ResponseWriter, r *http.Request, target, password string) (string, bool) {
	if !s.enforcePassword(w, r, "admin_reset", target, password) {
		return "", false
	}
	hash, err := s.hashPassword(r.Context(), s.proxies.ClientIP(r), password)
	if isHashBusy(err) {
		writeHashBusy(w, r)
		return "", false
	}
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The password could not be hashed, so the account was not changed."))
		return "", false
	}
	return hash, true
}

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
