// SPDX-License-Identifier: BUSL-1.1

package api

// The proof an account change needs beyond the caller's role (D-SEED-163,
// D-SEED-167, UI-AUTH-SEED). A stolen session cookie must not be enough to
// take an account or to turn into access that outlives the session:
//
//   - Your own password changes only at POST /api/v1/auth/password, with the
//     current one. A wrong one counts toward the account's lock and the
//     per-address sign-in limiter, exactly as a failed sign-in does. The
//     change ends every session of the account; the caller gets a new one.
//   - Every change to who can use Seed needs a step-up token, the same
//     confirmation a host change needs: creating or deleting an account,
//     changing a role, activating or deactivating an account, setting someone
//     else's password, linking or unlinking a single sign-on identity, mapping
//     single sign-on groups to roles, and minting or revoking an API token.
//
// Either way it takes a signed-in browser session: an API token can do none
// of these. Seed keeps each account's lock in the users table, so the
// password check goes through the user store's verification under the
// hashing guard, as step-up does, rather than roots pkg/passwordchange, which
// is built for a single credstore account.

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// PasswordChangeRequest is the POST /api/v1/auth/password body.
type PasswordChangeRequest struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
	// RevokeAPITokens also revokes the caller's API tokens, which a new
	// password otherwise leaves working.
	RevokeAPITokens bool `json:"revokeApiTokens,omitempty"`
}

// PasswordChangeResponse answers a password change. SignedIn is false when
// the change stands but no new session could be opened, so the user signs in
// again with the new password.
type PasswordChangeResponse struct {
	SignedIn bool `json:"signedIn"`
}

// handleChangePassword changes the caller's own password. A policy refusal is
// a 400 on newPassword; a wrong current password is permission_denied on
// password, the step-up contract, so the UI keeps the session and asks again.
func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	clientIP := s.proxies.ClientIP(r)
	claims, err := stepUpClaims(r)
	if err != nil {
		s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
		return
	}
	var req PasswordChangeRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeAuth) {
		return
	}
	username := claims.Username
	switch _, accountErr := s.ssoAccount(r.Context(), username); {
	case accountErr == nil:
		writeErr(w, r, apierr.New(apierr.Conflict,
			"This account signs in through single sign-on, so it has no password here.",
			"Change the password at your identity provider."))
		return
	case !errors.Is(accountErr, errPasswordAccount):
		writeErr(w, r, errUserStoreUnavailable())
		return
	}
	if !s.checkCurrentPassword(w, r, username, req.CurrentPassword) ||
		!s.enforcePasswordOn(w, r, "newPassword", "user_change", username, req.NewPassword) {
		return
	}
	account, err := s.identityUsers.Get(r.Context(), username)
	if err != nil {
		writeErr(w, r, errUserStoreUnavailable())
		return
	}
	hash, err := s.hashPassword(r.Context(), clientIP, req.NewPassword)
	if isHashBusy(err) {
		writeHashBusy(w, r)
		return
	}
	var revoked []TokenListItem
	if err == nil && req.RevokeAPITokens {
		revoked = s.tokensInForce(r.Context(), username)
	}
	if err == nil {
		err = s.identityUsers.UpdatePassword(r.Context(), username, hash, req.RevokeAPITokens)
	}
	if s.refuseEndedSession(w, r, err) {
		return
	}
	if err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The new password could not be saved, so it was not changed."))
		return
	}
	// A recovery grant earned before this change must not overwrite it.
	s.passkeyGrants.Clear()
	logger := logging.FromContext(r.Context())
	authlog.Succeeded(r.Context(), logger, r, authlog.EventPasswordChanged, clientIP, username)
	s.recordAccountAudit(r, "auth.user.updated", username, account, true)
	s.recordTokensRevoked(r, revoked)
	apierr.WriteJSON(w, r, logger, http.StatusOK, PasswordChangeResponse{SignedIn: s.reopenSession(w, r, username)})
}

// authorizeAccountChange checks the step-up a PATCH to an account needs,
// writing the refusal when it is missing: to set someone else's password, reset
// their factors, change a role or change whether the account is active.
func (s *Server) authorizeAccountChange(w http.ResponseWriter, r *http.Request, req *UpdateUserRequest) bool {
	if req.Password != "" || req.ResetFactors || req.Role != "" || req.IsActive != nil {
		return s.redeemStepUp(w, r)
	}
	if _, err := stepUpClaims(r); err != nil {
		s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
		return false
	}
	return true
}

// checkCurrentPassword verifies the password username re-entered to change
// their own. A missing one is a plain validation error and counts nothing.
func (s *Server) checkCurrentPassword(w http.ResponseWriter, r *http.Request, username, current string) bool {
	logger := logging.FromContext(r.Context())
	clientIP := s.proxies.ClientIP(r)
	if s.handleLoginRateLimited(w, r, logger, i18n.FromRequest(r), clientIP) {
		return false
	}
	if current == "" {
		writeErr(w, r, apierr.Invalid("currentPassword", "Enter your current password to change it.",
			"Type the password you signed in with, then the new one."))
		return false
	}
	err := s.hashGuard.Hash(r.Context(), clientIP, func() error {
		return s.authManager().VerifyStepUpPassword(r.Context(), username, current)
	})
	switch {
	case err == nil:
		return true
	case isHashBusy(err):
		writeHashBusy(w, r)
	case errors.Is(err, auth.ErrStoreUnreadable):
		writeErr(
			w,
			r,
			internalErrMsg(r, err, "The current password could not be checked, so the password was not changed."),
		)
	default:
		s.loginRateLimiter().Allow(clientIP)
		authlog.Forbidden(r.Context(), logger.With("source", "password_change"), r,
			authlog.ReasonCredentials, clientIP, username)
		writeErr(w, r, apierr.New(apierr.PermissionDenied,
			"The current password is wrong, so the password was not changed.",
			"Re-enter your current password. Repeated wrong attempts lock the account.").
			WithField("password"))
	}
	return false
}

// errSelfPasswordReset refuses a PATCH that sets the caller's own password:
// that change needs the current password, at its own route.
func errSelfPasswordReset() error {
	return apierr.New(apierr.InvalidInput, "Change your own password from your account page.",
		"It asks for your current password (POST /api/v1/auth/password).").WithField("password")
}

// reopenSession opens a new session for a user who just changed their own
// password. The change ended every session of the account, this one included:
// the user who proved the current password stays signed in and nobody else
// does. If no session can be opened the change still stands; the cookies are
// cleared and the user signs in with the new password.
func (s *Server) reopenSession(w http.ResponseWriter, r *http.Request, username string) bool {
	if _, err := s.openSession(w, username); err != nil {
		logging.FromContext(r.Context()).WarnContext(r.Context(),
			"Password changed, but no new session could be opened; the user must sign in again",
			"username", username, "error", err, "event", "auth.session.reissue_failed")
		s.sessions.ClearCookies(w)
		return false
	}
	return true
}
