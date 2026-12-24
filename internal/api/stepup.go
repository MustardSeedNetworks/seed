package api

// Password step-up for actions that change the host (D-SEED-124, owner §29,
// roots pkg/stepup) or who can use Seed (D-SEED-167). A signed-in user
// re-enters their own password and gets a token bound to their session, good
// for one guarded request within five minutes. A stolen session cookie alone
// then cannot make the change, and an API token cannot at all: automation must
// not change the host or grant access unattended. Which routes are guarded is
// seed's policy, in the route tables and, for a handler that guards only some
// requests, in the handler.
//
// Seed has several accounts, each locked in the users table, so the step-up
// checks through stepup.Store.GrantVerified with seed's own password check
// rather than the guard's single-account counter.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// stepUpHeader carries the step-up token on a guarded request.
const stepUpHeader = "X-Seed-Step-Up"

// errNoSession: the request did not come from a signed-in browser session.
var errNoSession = errors.New("no browser session")

// StepUpRequest is the POST /api/v1/auth/step-up body.
type StepUpRequest struct {
	Password string `json:"password" validate:"required"`
}

// StepUpResponse is one token for one guarded request.
type StepUpResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expiresAt"`
}

// stepUpClaims names the browser session behind r: its user and the same
// session key CSRF uses. A personal access token has none.
func stepUpClaims(r *http.Request) (session.Claims, error) {
	if auth.IsAPITokenAuth(r.Context()) {
		return session.Claims{}, errNoSession
	}
	claims, ok := auth.SessionFromContext(r.Context())
	if !ok || claims.Kind != session.KindBrowser {
		return session.Claims{}, errNoSession
	}
	return claims, nil
}

// handleStepUp re-checks the caller's password and returns a step-up token.
// A wrong password counts toward the caller's lock and the per-address
// sign-in limiter, exactly as a failed sign-in does.
func (s *Server) handleStepUp(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	clientIP := s.proxies.ClientIP(r)
	if s.handleLoginRateLimited(w, r, logger, localizer, clientIP) {
		return
	}
	var req StepUpRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, MaxBodySizeAuth, logger, localizer, "client_ip", clientIP) {
		return
	}
	claims, err := stepUpClaims(r)
	if err != nil {
		s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
		return
	}
	// An account single sign-on created has no password to re-enter; it
	// confirms at its identity provider (stepup_sso.go). Refused here before
	// any check, so the attempt neither counts toward its lock nor reads as
	// a wrong password.
	switch _, accountErr := s.ssoAccount(r.Context(), claims.Username); {
	case accountErr == nil:
		writeErr(w, r, localErr(r, apierr.Conflict, "errors.stepUp.useSignOn", "errors.stepUp.useSignOnHint"))
		return
	case !errors.Is(accountErr, errPasswordAccount):
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.stepUp.unavailable", ""))
		return
	}
	token, expires, err := s.stepUps.GrantVerified(r.Context(), claims, func(ctx context.Context) error {
		return s.hashGuard.Hash(ctx, clientIP, func() error {
			return s.authManager().VerifyStepUpPassword(ctx, claims.Username, req.Password)
		})
	})
	switch {
	case err == nil:
		authlog.Succeeded(
			r.Context(),
			logger.With("factor", "password"),
			r,
			authlog.EventStepUp,
			clientIP,
			claims.Username,
		)
		apierr.WriteJSON(w, r, logger, http.StatusOK, StepUpResponse{
			Token: token, ExpiresAt: expires.UTC().Format(time.RFC3339),
		})
	case isHashBusy(err):
		writeHashBusy(w, r)
	case errors.Is(err, stepup.ErrBrowserOnly):
		s.refuseStepUp(w, r, err)
	case errors.Is(err, auth.ErrStoreUnreadable):
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.stepUp.unavailable", "").WithCause(err))
	default:
		s.loginRateLimiter().Allow(clientIP)
		authlog.Forbidden(r.Context(), logger, r, authlog.ReasonCredentials, clientIP, claims.Username)
		writeErr(w, r, localErr(r, apierr.PermissionDenied,
			"errors.stepUp.passwordWrong", "errors.stepUp.passwordWrongHint").WithField("password"))
	}
}

// requireStepUp guards a handler whose state-changing methods all change the
// host or who can use Seed. Safe methods pass; anything else needs a step-up
// token minted for the caller's session, spent whether or not the action then
// succeeds.
func (s *Server) requireStepUp(next http.HandlerFunc) http.HandlerFunc {
	return s.stepUps.Require(stepUpHeader, stepUpClaims, s.refuseStepUp)(next).ServeHTTP
}

// requireBrowser guards a handler that changes who can use Seed but takes no
// step-up: it refuses an API token.
func (s *Server) requireBrowser(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := stepUpClaims(r); err != nil {
			s.refuseStepUp(w, r, stepup.ErrBrowserOnly)
			return
		}
		next(w, r)
	}
}

// redeemStepUp is requireStepUp for a handler that has cheaper refusals to make
// first, such as a validation error, or that needs a step-up only for some
// requests. It spends the request's token, or writes the refusal and returns
// false.
func (s *Server) redeemStepUp(w http.ResponseWriter, r *http.Request) bool {
	if err := s.checkStepUp(r); err != nil {
		writeErr(w, r, err)
		return false
	}
	return true
}

// refuseEndedSession answers 401 when err is the user store refusing a change
// because the caller's session has ended, and reports whether it did.
func (s *Server) refuseEndedSession(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, users.ErrSessionEnded) {
		return false
	}
	authlog.Forbidden(r.Context(), logging.FromContext(r.Context()), r,
		authlog.ReasonCredentials, s.proxies.ClientIP(r), usernameFromContext(r))
	writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
	return true
}

// checkStepUp is redeemStepUp for a caller that writes the refusal itself.
func (s *Server) checkStepUp(r *http.Request) error {
	claims, err := stepUpClaims(r)
	if err != nil {
		return s.stepUpRefusal(r, stepup.ErrBrowserOnly)
	}
	if err = s.stepUps.Redeem(claims, r.Header.Get(stepUpHeader)); err != nil {
		return s.stepUpRefusal(r, err)
	}
	return nil
}

// refuseStepUp answers a guarded request the step-up turned away. A missing
// or spent token names the header, which tells the UI to ask for the
// password and retry; an API token is told it cannot do this at all.
func (s *Server) refuseStepUp(w http.ResponseWriter, r *http.Request, err error) {
	writeErr(w, r, s.stepUpRefusal(r, err))
}

// stepUpRefusal logs the refusal and returns what the caller is told.
func (s *Server) stepUpRefusal(r *http.Request, err error) error {
	authlog.Forbidden(r.Context(), logging.FromContext(r.Context()), r,
		authlog.ReasonCredentials, s.proxies.ClientIP(r), usernameFromContext(r))
	if errors.Is(err, stepup.ErrRequired) {
		return localErr(r, apierr.PermissionDenied,
			"errors.stepUp.required", "errors.stepUp.requiredHint").WithField(stepUpHeader)
	}
	return localErr(r, apierr.PermissionDenied, "errors.stepUp.browserOnly", "errors.stepUp.browserOnlyHint")
}
