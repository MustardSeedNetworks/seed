// SPDX-License-Identifier: BUSL-1.1

package api

// The proof an account change needs beyond the caller's role (D-SEED-163,
// D-SEED-167). A stolen session cookie must not be enough to take an account
// or to turn into access that outlives the session:
//
//   - Your own password needs the current one. A wrong one counts toward the
//     account's lock and the per-address sign-in limiter, exactly as a failed
//     sign-in does.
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

// authorizeAccountChange checks the proof a PATCH to target needs, writing
// the refusal when it is missing: the current password to change your own
// password, a step-up to set someone else's, change a role or change whether
// the account is active.
func (s *Server) authorizeAccountChange(
	w http.ResponseWriter, r *http.Request, target string, req *UpdateUserRequest,
) bool {
	self := usernameFromContext(r) == target
	if req.Password != "" && self {
		if _, err := stepUpClaims(r); err != nil {
			s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
			return false
		}
		if !s.checkCurrentPassword(w, r, target, req.CurrentPassword) {
			return false
		}
	}
	if (req.Password != "" && !self) || req.Role != "" || req.IsActive != nil {
		return s.redeemStepUp(w, r)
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
			WithField("currentPassword"))
	}
	return false
}

// keepCallerSignedIn opens a new session for a caller who just changed their
// own password, and does nothing when the password was someone else's. The
// change ended every session of the account, this one included: the user who
// proved the current password stays signed in and nobody else does. It runs
// right after the write, so a later failure in the same request cannot leave
// the caller signed out. If no session can be opened the change still stands;
// the cookies are cleared and the user signs in with the new password.
func (s *Server) keepCallerSignedIn(w http.ResponseWriter, r *http.Request, target string) {
	username := usernameFromContext(r)
	if username != target {
		return
	}
	if _, err := s.openSession(w, username); err != nil {
		logging.FromContext(r.Context()).WarnContext(r.Context(),
			"Password changed, but no new session could be opened; the user must sign in again",
			"username", username, "error", err, "event", "auth.session.reissue_failed")
		s.sessions.ClearCookies(w)
	}
}
