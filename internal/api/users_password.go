// SPDX-License-Identifier: BUSL-1.1

package api

// Who may set a password through PATCH /api/v1/users/{username} (D-SEED-163).
// A stolen session cookie must not be enough to take an account, so a
// password change asks for proof beyond the session:
//
//   - Your own password needs the current one. A wrong one counts toward the
//     account's lock and the per-address sign-in limiter, exactly as a failed
//     sign-in does.
//   - An administrator setting someone else's password needs a step-up
//     token, the same confirmation a host change needs.
//
// Either way it takes a signed-in browser session: an API token cannot change
// a password. Seed keeps each account's lock in the users table, so the check
// goes through the user store's password verification under the hashing
// guard, as step-up does, rather than roots pkg/passwordchange, which is
// built for a single credstore account.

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

// authorizePasswordChange reports whether this request may set target's
// password, writing the refusal when it may not. current is the password the
// caller re-entered, needed when target is the caller.
func (s *Server) authorizePasswordChange(w http.ResponseWriter, r *http.Request, target, current string) bool {
	claims, err := stepUpClaims(r)
	if err != nil {
		refusePasswordChange(w, r, s.proxies.ClientIP(r), stepup.ErrBrowserOnly)
		return false
	}
	if claims.Username == target {
		return s.checkCurrentPassword(w, r, target, current)
	}
	if err = s.stepUps.Redeem(claims, r.Header.Get(stepUpHeader)); err != nil {
		refusePasswordChange(w, r, s.proxies.ClientIP(r), err)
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
			WithField("currentPassword"))
	}
	return false
}

// refusePasswordChange answers a password change made without a browser
// session or without a valid step-up token. A missing or spent token names
// the step-up header, which tells the UI to ask for the password and retry.
func refusePasswordChange(w http.ResponseWriter, r *http.Request, clientIP string, err error) {
	authlog.Forbidden(r.Context(), logging.FromContext(r.Context()).With("source", "password_change"), r,
		authlog.ReasonCredentials, clientIP, usernameFromContext(r))
	if errors.Is(err, stepup.ErrRequired) {
		writeErr(w, r, apierr.New(apierr.PermissionDenied, "Confirm with your password to set another user's password.",
			"Enter your password when Seed asks, then try again.").WithField(stepUpHeader))
		return
	}
	writeErr(w, r, apierr.New(apierr.PermissionDenied, "Only a signed-in browser session can change a password.",
		"Sign in to Seed in a browser and do this from there; an API token cannot."))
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
