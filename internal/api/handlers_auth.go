package api

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// LoginRequest represents a login request.
type LoginRequest struct {
	// Length cap is intentionally large; the auth layer applies its own
	// runtime guards on credential length. Catch only the obvious: empty.
	Username string `json:"username" validate:"required"`
	Password string `json:"password" validate:"required"`
}

// LoginResponse represents a successful login response.
//
// MFARequired and MFAToken are populated instead of Token/Expires when
// the user has TOTP enabled — the client must then call
// /api/v1/auth/login/totp with the supplied mfa_token + a fresh code
// to obtain the real access token. Wave 3 (#85).
type LoginResponse struct {
	Token       string `json:"token,omitempty"`
	Expires     int64  `json:"expires,omitempty"`
	MFARequired bool   `json:"mfaRequired,omitempty"`
	MFAToken    string `json:"mfaToken,omitempty"`
}

// handleLoginRateLimited checks and handles rate limiting, returns true if blocked.
func (s *Server) handleLoginRateLimited(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
	clientIP string,
) bool {
	d := s.loginRateLimiter().Peek(clientIP)
	if d.Allowed {
		return false
	}
	logger.WarnContext(r.Context(),
		"Login blocked due to rate limiting",
		"client_ip",
		clientIP,
		"event",
		"auth.login.blocked",
	)
	writeErr(w, r, signInPaused(localizer, "errors.auth.tooManyAttempts", d.RetryAfter))
	return true
}

// knownAccount returns username when it names an existing account and ""
// otherwise. People type passwords into the username field, so an unverified
// name from a failed login is never logged (fleet rule).
func (s *Server) knownAccount(ctx context.Context, username string) string {
	if _, err := s.identityUsers.Get(ctx, username); err == nil {
		return username
	}
	return ""
}

// handleLoginFailure handles a failed login attempt including rate limiting.
// account is the submitted username only when it named an existing account.
func (s *Server) handleLoginFailure(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
	account, clientIP string,
) {
	// Both values reach the log; strip line breaks so neither can forge a
	// record in a text sink.
	logAccount := strings.ReplaceAll(strings.ReplaceAll(account, "\n", " "), "\r", " ")
	logIP := strings.ReplaceAll(strings.ReplaceAll(clientIP, "\n", " "), "\r", " ")
	logger.WarnContext(r.Context(), "Login failed", "username", logAccount, "client_ip", logIP,
		"event", "auth.login.failed", "error", "invalid credentials")

	limiter := s.loginRateLimiter()
	d := limiter.Allow(clientIP)
	if !d.Allowed || d.Remaining == 0 {
		logger.WarnContext(r.Context(), "Account locked due to too many failed attempts",
			"username", logAccount, "client_ip", logIP, "event", "auth.account.locked")
		writeErr(w, r, signInPaused(localizer, "errors.auth.accountLocked", limiter.Peek(clientIP).RetryAfter))
		return
	}
	writeErr(w, r, apierr.New(apierr.Unauthenticated,
		localizer.T("errors.auth.invalidCredentials"),
		localizer.TWithData("errors.auth.invalidCredentialsHint", map[string]any{
			"remaining": d.Remaining, "minutes": wholeMinutes(loginPause()),
		})))
}

// wholeMinutes rounds a wait up to the minutes a hint names.
func wholeMinutes(d time.Duration) int {
	return max(1, int((d+time.Minute-1)/time.Minute))
}

// signInPaused is the lockout answer: rate limited, never "invalid
// credentials", with when to try again (ADR-0006). The limiter counts per
// client address, not per account, so the answer is the same for a real
// account and an unknown name and reveals neither.
func signInPaused(localizer *i18n.Localizer, messageKey string, retryAfter time.Duration) *apierr.Error {
	return apierr.New(apierr.RateLimited, localizer.T(messageKey),
		localizer.TWithData("errors.auth.signInPausedHint",
			map[string]any{"minutes": wholeMinutes(retryAfter)})).
		WithRetryAfter(retryAfter)
}

// openSession starts a session for username after a completed sign-in and
// sets its cookies. username must be the stored account name: the session is
// revoked by that exact name.
func (s *Server) openSession(w http.ResponseWriter, username string) (LoginResponse, error) {
	tokens, err := s.sessions.Start(username)
	if err != nil {
		return LoginResponse{}, fmt.Errorf("start session: %w", err)
	}
	s.sessions.SetCookies(w, tokens)
	return LoginResponse{Token: tokens.Access, Expires: tokens.AccessExpires.Unix()}, nil
}

// refuseUnreadableSignIn answers a sign-in whose lock, password or second
// factor could not be read. Not knowing is never a reason to let the caller
// in, and it is not a wrong password, so no lockout counts it. The answer is
// the same at every step and does not say which read failed. account is logged,
// so it is empty unless it is known to name an account.
func (s *Server) refuseUnreadableSignIn(
	w http.ResponseWriter, r *http.Request, cause error, clientIP, account string,
) {
	authlog.Forbidden(r.Context(),
		logging.FromContext(r.Context()).With("cause", "sign-in state could not be read", "error", cause),
		r, authlog.ReasonCredentials, clientIP, account)
	writeErr(w, r, internalErr(r, cause, "errors.auth.signInUnreadable"))
}

// refuseUnreadableFactor answers a sign-in whose password was right but whose
// second factor could not be read. With TOTP on, its secret cannot be opened: it
// was erased for not being sealed, or the credential key is another one.
// Retrying cannot help then, so the answer says what does.
func (s *Server) refuseUnreadableFactor(
	w http.ResponseWriter, r *http.Request, cause error, totpOn bool, clientIP, account string,
) {
	if !totpOn {
		s.refuseUnreadableSignIn(w, r, cause, clientIP, account)
		return
	}
	authlog.Forbidden(r.Context(),
		logging.FromContext(r.Context()).With("cause", "two-factor secret cannot be opened", "error", cause),
		r, authlog.ReasonCredentials, clientIP, account)
	writeErr(w, r, localErr(r, apierr.Precondition, "errors.mfa.setUpAgain", "errors.mfa.setUpAgainHint"))
}

// handleLogin handles user login (fixes #544 - split from handlers.go).
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	clientIP := s.proxies.ClientIP(r)
	if s.handleLoginRateLimited(w, r, logger, localizer, clientIP) {
		return
	}

	var req LoginRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, MaxBodySizeAuth,
		logger, localizer, "client_ip", clientIP) {
		return
	}

	// Wave 3 (#85): verify password first, then check whether TOTP is
	// enrolled. If it is, hand back an MFA-pending token instead of
	// the real access token — the client must then post the TOTP code
	// to /api/v1/auth/login/totp to complete the login.
	// The Argon2 check runs under the same hashing caps as setup and
	// recovery, before any username is looked at.
	verifyErr := s.hashGuard.Hash(r.Context(), clientIP, func() error {
		return s.authManager().VerifyPasswordOnly(r.Context(), req.Username, req.Password)
	})
	if isHashBusy(verifyErr) {
		writeHashBusy(w, r)
		return
	}
	if errors.Is(verifyErr, auth.ErrStoreUnreadable) {
		s.refuseUnreadableSignIn(w, r, verifyErr, clientIP, s.knownAccount(r.Context(), req.Username))
		return
	}
	if verifyErr != nil {
		s.handleLoginFailure(w, r, logger, localizer, s.knownAccount(r.Context(), req.Username), clientIP)
		return
	}
	s.loginRateLimiter().Reset(clientIP)

	if s.identityMFA.Available() {
		_, totpEnabled, totpErr := s.identityMFA.GetTOTP(r.Context(), req.Username)
		if totpErr != nil {
			s.refuseUnreadableFactor(w, r, totpErr, totpEnabled, clientIP, req.Username)
			return
		}
		if totpEnabled {
			pending, err := s.sessions.BeginSecondFactor(req.Username)
			if err != nil {
				writeErr(w, r, internalErr(r, err, "errors.auth.sessionCreateFailed"))
				return
			}
			logger.InfoContext(r.Context(), "Login awaiting second factor",
				"username", req.Username,
				"client_ip", clientIP,
				"event", "auth.login.mfa_required",
				"factor", "totp")
			apierr.WriteJSON(w, r, logger, http.StatusOK, LoginResponse{
				MFARequired: true,
				MFAToken:    pending.Token,
			})
			return
		}
	}

	authlog.Succeeded(r.Context(), logger.With("factor", "password"), r, authlog.EventLogin, clientIP, req.Username)

	resp, err := s.openSession(w, req.Username)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.auth.sessionCreateFailed"))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// handleLogout handles user logout (fixes #544 - split from handlers.go).
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	// The route is not behind the auth wrapper, so a refresh cookie alone (the
	// access cookie expired) still ends the session. Logout clears both
	// cookies.
	if username := s.sessions.Logout(w, r); username != "" {
		s.totpEnrolments.spend(username)
	}

	// Security audit log: user logout (fixes #697)
	clientIP := s.proxies.ClientIP(r)
	authlog.Succeeded(r.Context(), logger, r, authlog.EventLogout, clientIP, "")

	apierr.WriteJSON(w, r, logger, http.StatusOK, LogoutResponse{Status: "logged out"})
}

// LogoutResponse is the POST /api/v1/auth/logout body.
type LogoutResponse struct {
	Status string `json:"status"`
}

// handleRefreshToken handles token refresh using refresh token (fixes #478).
func (s *Server) handleRefreshToken(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	// Refresh honours login's per-IP block (#1224): an address locked out
	// for guessing passwords does not get to keep a session going either.
	clientIP := s.proxies.ClientIP(r)
	if s.handleLoginRateLimited(w, r, logger, localizer, clientIP) {
		return
	}

	// No refusal is charged to the login limiter. Having no refresh cookie is
	// the normal state of any unauthenticated page load, and refresh shares
	// login's per-IP bucket (#1224): charging it meant ordinary browsing spent
	// the login budget (#2178). A refresh token is 32 random bytes, so guessing
	// one is hopeless, and the refusals that do happen are sessions that ended
	// normally, which every open tab then reports at once.
	tokens, err := s.sessions.RefreshCookies(w, r)
	if err != nil {
		logger.WarnContext(r.Context(), "Token refresh failed",
			"client_ip", clientIP,
			"event", "auth.refresh.failed",
			"error", err.Error())
		writeErr(w, r, refreshErr(r, err))
		return
	}

	// Successful refresh resets the per-IP attempt counter (#1224).
	s.loginRateLimiter().Reset(clientIP)

	// Security audit log: successful token refresh (fixes #697)
	logger.InfoContext(r.Context(), "Token refresh successful",
		"client_ip", clientIP,
		"event", "auth.refresh.success")

	apierr.WriteJSON(w, r, logger, http.StatusOK, LoginResponse{
		Token:   tokens.Access,
		Expires: tokens.AccessExpires.Unix(),
	})
}

// refreshErr answers a refused refresh. A token another tab redeemed moments
// ago is a conflict, not a sign-out: the session goes on in the shared cookies.
func refreshErr(r *http.Request, err error) *apierr.Error {
	switch {
	case errors.Is(err, session.ErrRotated):
		return localErr(r, apierr.Conflict, "errors.auth.refreshedElsewhere", "errors.auth.refreshedElsewhereHint")
	case errors.Is(err, session.ErrNoToken):
		return localErr(r, apierr.Unauthenticated, "errors.auth.refreshNotFound", "errors.auth.unauthorizedHint")
	default:
		return localErr(r, apierr.Unauthenticated, "errors.auth.expiredToken", "errors.auth.unauthorizedHint")
	}
}

// CSRFTokenResponse represents the CSRF token response.
type CSRFTokenResponse struct {
	Token string `json:"token"`
}

// handleCSRFToken returns the authenticated session's CSRF token, minting one
// only when the session has none (#2660: minting a fresh one on every read let a
// second tab invalidate the first).
// The token must be included in X-CSRF-Token header for all state-changing requests.
func (s *Server) handleCSRFToken(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	sessionID, ok := s.sessions.CSRFKey(r)
	if !ok {
		logger.WarnContext(r.Context(), "CSRF token request without valid session")
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return
	}

	token, err := s.csrfManager().GetOrCreate(sessionID)
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.auth.csrfFailed"))
		return
	}

	// CSRF cookie must be readable by JS (so axios reads it and echoes as
	// X-CSRF-Token header) — that's the entire point of the double-submit
	// CSRF pattern. Locked down otherwise (Secure + SameSiteStrict).
	//nolint:gosec // G124: HttpOnly=false is intentional per double-submit-cookie CSRF pattern (OWASP-approved); Secure+Strict + HTTPS-required daemon are the actual defense
	// nosemgrep: go.lang.security.audit.net.cookie-missing-httponly.cookie-missing-httponly -- intentional double-submit CSRF cookie, Secure+SameSiteStrict, same rationale as the #nolint
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CSRFCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: false,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	})

	apierr.WriteJSON(w, r, logger, http.StatusOK, CSRFTokenResponse{Token: token})
}
