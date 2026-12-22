// handlers_mfa.go — TOTP + WebAuthn endpoints for the Wave 3 (#85)
// multi-factor authentication flow.
//
// The MFA endpoints are split across two phases:
//
//  1. Enrolment (authenticated user, after initial login)
//     POST /api/v1/auth/totp/setup    → returns secret + provisioning URI + QR PNG
//     POST /api/v1/auth/totp/verify   → confirms a code from the candidate secret, enables TOTP
//     POST /api/v1/auth/totp/disable  → password + code required, clears the secret
//     POST /api/v1/auth/webauthn/register/begin
//     POST /api/v1/auth/webauthn/register/finish
//
//  2. Login second factor (no session yet, only a pending second-factor token)
//     POST /api/v1/auth/login/totp    → trades the pending token + code for a session
//     POST /api/v1/auth/webauthn/login/begin
//     POST /api/v1/auth/webauthn/login/finish
//
// Rate-limit policy: TOTP verify and login/totp share a per-account
// limiter (5 attempts / 60s) to defeat brute-force of the code space.
//
// The WebAuthn handlers are in handlers_webauthn.go.

package api

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// TOTP/WebAuthn enrolment + login constants.
const (
	// mfaCodeAttemptLimit is the maximum TOTP verifications allowed
	// per account inside mfaCodeAttemptWindow before we block. 5 / 60s
	// gives us roughly the same protection as the password limiter but
	// scoped per-user instead of per-IP (so an attacker can't spread
	// the attempts across IPs).
	mfaCodeAttemptLimit  = 5
	mfaCodeAttemptWindow = time.Minute

	// mfaBodyLimit caps the request body size for MFA endpoints. The
	// JSON payloads are small (well under 32 KiB even for WebAuthn
	// assertions) so 64 KiB is a generous ceiling.
	mfaBodyLimit int64 = 64 * 1024

	// mfaFactorTOTP is the factor name used in mfa_attempt audit logs.
	mfaFactorTOTP = "totp"

	// mfaStatusEnabled is the JSON status string returned by TOTP
	// setup/verify on success.
	mfaStatusEnabled = "enabled"

	// mfaStatusDisabled is the JSON status string returned by TOTP
	// disable on success.
	mfaStatusDisabled = "disabled"
)

// MFAToggleResponse is the JSON body returned when a second factor is turned
// on or off: TOTP verify/disable and WebAuthn register/finish.
type MFAToggleResponse struct {
	Status  string `json:"status"  jsonschema:"enum=enabled,enum=disabled,enum=registered"`
	Enabled bool   `json:"enabled"`
}

// mfaAttemptStore is a per-account sliding-window rate limiter for
// TOTP code verifications. It deliberately lives in-memory: TOTP brute
// force protection is best-effort and the limiter resets across
// restarts, which is acceptable.
//
// Only failed attempts count toward the budget so legitimate users
// aren't locked out by intermittent network retries; the brute-force
// threat model is that an attacker can submit > mfaCodeAttemptLimit
// guesses per minute, which is precisely what we want to bound.
type mfaAttemptStore struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newMFAAttemptStore() *mfaAttemptStore {
	return &mfaAttemptStore{failures: make(map[string][]time.Time)}
}

// Allow returns true iff the account has fewer than mfaCodeAttemptLimit
// recorded failures in the current window. It does NOT record a new
// attempt — call RecordFailure after a failed verification.
func (s *mfaAttemptStore) Allow(username string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-mfaCodeAttemptWindow)
	pruned := s.failures[username][:0]
	for _, ts := range s.failures[username] {
		if ts.After(cutoff) {
			pruned = append(pruned, ts)
		}
	}
	s.failures[username] = pruned
	return len(pruned) < mfaCodeAttemptLimit
}

// RecordFailure marks one more failed verification for the account.
func (s *mfaAttemptStore) RecordFailure(username string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[username] = append(s.failures[username], time.Now())
}

// Reset clears all recorded failures (test helper).
func (s *mfaAttemptStore) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures = make(map[string][]time.Time)
}

// sendReauthRejected answers a wrong password or code on a route that
// already holds a valid session (TOTP verify and disable). It is invalid
// input, never a 401: the client reads 401 as an expired session, refreshes,
// replays the request (spending a second attempt against mfaAttempts) and then
// signs the user out over a typo (#2731). field tells the UI which factor was
// wrong ("password" or "code").
func sendReauthRejected(w http.ResponseWriter, r *http.Request, field, message, hint string) {
	writeErr(w, r, apierr.Invalid(field, message, hint))
}

// mfaAttempts is a package-level singleton used by all MFA handlers.
// It's safe for concurrent use.
var mfaAttempts = newMFAAttemptStore() //nolint:gochecknoglobals // process-wide rate limit

// requirePost rejects anything that isn't POST and returns false; the
// response has already been sent on rejection.
func requirePost(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == http.MethodPost {
		return true
	}
	writeMethodNotAllowed(w, r)
	return false
}

// usernameFromContext returns the authenticated username from the
// request, or empty if no auth middleware ran (e.g. login endpoints
// that haven't completed yet).
//
// #2632: this read X-Username, a header the caller could set. Any route that
// reached a handler without passing the JWT middleware — /sso/settings and
// /sso/update did, under the old bypass prefix — handed the role gate an
// identity the client had chosen.
func usernameFromContext(r *http.Request) string {
	return auth.UsernameFromContext(r.Context())
}

// recordMFAAuditEvent emits a structured audit log entry for an MFA
// attempt. We log all attempts (success + failure) to give operators
// a clean signal of brute-force / lockout events.
func recordMFAAuditEvent(
	r *http.Request, username, factor, result string,
) {
	logging.FromContext(r.Context()).InfoContext(r.Context(), "MFA attempt",
		"event", "mfa_attempt",
		"username", username,
		"factor", factor,
		"result", result,
	)
}

// ----------------------------------------------------------------------
// TOTP enrolment
// ----------------------------------------------------------------------

// TOTPSetupResponse is returned by POST /api/v1/auth/totp/setup.
// QRCodePNGBase64 is base64-encoded so the client can render it via
// <img src="data:image/png;base64,..." />.
type TOTPSetupResponse struct {
	Secret          string `json:"secret"`
	ProvisioningURI string `json:"provisioningUri"`
	QRCodePNGBase64 string `json:"qrCodePngBase64"`
}

// handleTOTPSetup generates a fresh TOTP secret for the authenticated
// user and persists it (with totp_enabled = 0). The client is then
// expected to scan the QR code in an authenticator app and POST a code
// to /verify to complete enrolment.
func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if !requirePost(w, r) {
		return
	}

	username := usernameFromContext(r)
	if username == "" || !s.identityMFA.Available() {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return
	}

	setup, err := auth.GenerateTOTPSecret(username, "Seed")
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.mfa.setupFailed"))
		return
	}

	before := s.mfaStatus(r.Context(), username)
	if storeErr := s.identityMFA.SetTOTPSecret(r.Context(), username, setup.Secret); storeErr != nil {
		writeErr(w, r, internalErr(r, storeErr, "errors.mfa.setupFailed"))
		return
	}

	logger.InfoContext(r.Context(), "TOTP setup initiated",
		"event", "mfa_setup", "username", username, "result", "pending")
	// A new secret turns an enrolled factor off until its first code.
	if before.TOTPEnabled {
		s.recordAudit(r, auditMFAUpdated, auditResourceUser, username, before, s.mfaStatus(r.Context(), username))
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, TOTPSetupResponse{
		Secret:          setup.Secret,
		ProvisioningURI: setup.ProvisioningURI,
		QRCodePNGBase64: base64.StdEncoding.EncodeToString(setup.QRCodePNG),
	})
}

// TOTPVerifyRequest is the body for POST /api/v1/auth/totp/verify.
type TOTPVerifyRequest struct {
	Code string `json:"code" validate:"required,numeric,len=6"`
}

// handleTOTPVerify confirms the user can derive a valid code from the
// candidate secret stored by /setup. On success it flips totp_enabled
// to 1; subsequent logins will then require a code.
func (s *Server) handleTOTPVerify(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if !requirePost(w, r) {
		return
	}
	username := usernameFromContext(r)
	if username == "" || !s.identityMFA.Available() {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return
	}

	if !mfaAttempts.Allow(username) {
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "rate_limited")
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.RateLimited,
				"errors.mfa.tooManyAttempts",
				"errors.mfa.tooManyAttemptsHint",
			).WithRetryAfter(mfaCodeAttemptWindow),
		)
		return
	}

	var req TOTPVerifyRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, mfaBodyLimit,
		logger, localizer, "username", username, "factor", mfaFactorTOTP) {
		return
	}

	secret, _, getErr := s.identityMFA.GetTOTP(r.Context(), username)
	if getErr != nil || secret == "" {
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "no_secret")
		writeErr(w, r, localErr(r, apierr.Precondition, "errors.mfa.notEnrolled", "errors.mfa.notEnrolledHint"))
		return
	}

	if err := s.totpCodes.Verify(secret, req.Code); err != nil {
		mfaAttempts.RecordFailure(username)
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "rejected")
		sendReauthRejected(
			w,
			r,
			"code",
			localizer.T("errors.mfa.invalidCode"),
			localizer.T("errors.mfa.invalidCodeHint"),
		)
		return
	}

	before := s.mfaStatus(r.Context(), username)
	if enableErr := s.identityMFA.EnableTOTP(r.Context(), username); enableErr != nil {
		writeErr(w, r, internalErr(r, enableErr, "errors.mfa.enableFailed"))
		return
	}

	recordMFAAuditEvent(r, username, mfaFactorTOTP, mfaStatusEnabled)
	logger.InfoContext(r.Context(), "TOTP enabled",
		"event", "mfa_setup", "username", username, "result", mfaStatusEnabled)
	s.recordAudit(r, auditMFAUpdated, auditResourceUser, username, before, s.mfaStatus(r.Context(), username))

	apierr.WriteJSON(w, r, logger, http.StatusOK, MFAToggleResponse{
		Status:  mfaStatusEnabled,
		Enabled: true,
	})
}

// TOTPDisableRequest is the body for POST /api/v1/auth/totp/disable.
// Both factors are required to disable.
type TOTPDisableRequest struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// handleTOTPDisable removes the TOTP enrolment for the authenticated
// user. Requires the current password AND a current code as both
// factors to defeat session hijacking attacks.
func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if !requirePost(w, r) {
		return
	}
	username := usernameFromContext(r)
	if username == "" || !s.identityMFA.Available() {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return
	}

	if !mfaAttempts.Allow(username) {
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "rate_limited")
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.RateLimited,
				"errors.mfa.tooManyAttempts",
				"errors.mfa.tooManyAttemptsHint",
			).WithRetryAfter(mfaCodeAttemptWindow),
		)
		return
	}

	var req TOTPDisableRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, mfaBodyLimit,
		logger, localizer, "username", username, "factor", mfaFactorTOTP) {
		return
	}

	passwordErr := s.hashGuard.Hash(r.Context(), s.proxies.ClientIP(r), func() error {
		return s.authManager().VerifyPasswordOnly(r.Context(), username, req.Password)
	})
	if errors.Is(passwordErr, auth.ErrStoreUnreadable) {
		writeErr(w, r, internalErr(r, passwordErr, "errors.mfa.disableFailed"))
		return
	}
	if passwordErr != nil {
		mfaAttempts.RecordFailure(username)
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "bad_password")
		sendReauthRejected(
			w,
			r,
			"password",
			localizer.T("errors.mfa.wrongPassword"),
			localizer.T("errors.mfa.wrongPasswordHint"),
		)
		return
	}
	secret, enabled, getErr := s.identityMFA.GetTOTP(r.Context(), username)
	if getErr != nil || !enabled || secret == "" {
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "not_enrolled")
		writeErr(w, r, localErr(r, apierr.Precondition, "errors.mfa.notEnrolled", "errors.mfa.notEnrolledHint"))
		return
	}
	if err := s.totpCodes.Verify(secret, req.Code); err != nil {
		mfaAttempts.RecordFailure(username)
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "bad_code")
		sendReauthRejected(
			w,
			r,
			"code",
			localizer.T("errors.mfa.invalidCode"),
			localizer.T("errors.mfa.invalidCodeHint"),
		)
		return
	}

	before := s.mfaStatus(r.Context(), username)
	if disableErr := s.identityMFA.DisableTOTP(r.Context(), username); disableErr != nil {
		writeErr(w, r, internalErr(r, disableErr, "errors.mfa.disableFailed"))
		return
	}
	recordMFAAuditEvent(r, username, mfaFactorTOTP, mfaStatusDisabled)
	logger.InfoContext(r.Context(), "TOTP disabled",
		"event", "mfa_disable", "username", username, "result", mfaStatusDisabled)
	s.recordAudit(r, auditMFAUpdated, auditResourceUser, username, before, s.mfaStatus(r.Context(), username))
	apierr.WriteJSON(w, r, logger, http.StatusOK, MFAToggleResponse{
		Status:  mfaStatusDisabled,
		Enabled: false,
	})
}

// ----------------------------------------------------------------------
// TOTP login (second factor)
// ----------------------------------------------------------------------

// TOTPLoginRequest is the body for POST /api/v1/auth/login/totp.
type TOTPLoginRequest struct {
	MFAToken string `json:"mfaToken" validate:"required"`
	Code     string `json:"code"     validate:"required,numeric,len=6"`
}

// handleLoginTOTP trades a pending second-factor token and a TOTP code for a
// session. The pending token lasts five minutes and opens one session; a
// wrong code leaves it for another try, under the per-account limiter that
// defeats brute force of the 6-digit code space. A code works once.
func (s *Server) handleLoginTOTP(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if !requirePost(w, r) {
		return
	}

	var req TOTPLoginRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, mfaBodyLimit,
		logger, localizer, "factor", mfaFactorTOTP) {
		return
	}

	username, err := s.sessions.PendingUser(req.MFAToken)
	if err != nil {
		recordMFAAuditEvent(r, "", mfaFactorTOTP, "bad_mfa_token")
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.mfa.invalidToken", "errors.mfa.signInAgainHint"))
		return
	}

	if !mfaAttempts.Allow(username) {
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "rate_limited")
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.RateLimited,
				"errors.mfa.tooManyAttempts",
				"errors.mfa.tooManyAttemptsHint",
			).WithRetryAfter(mfaCodeAttemptWindow),
		)
		return
	}

	if !s.identityMFA.Available() {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.mfa.storeUnavailable", "errors.service.notAvailableHint"),
		)
		return
	}

	secret, enabled, getErr := s.identityMFA.GetTOTP(r.Context(), username)
	if getErr != nil || !enabled || secret == "" {
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "not_enrolled")
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.mfa.notEnrolled", "errors.mfa.signInAgainHint"))
		return
	}
	if vErr := s.totpCodes.Verify(secret, req.Code); vErr != nil {
		mfaAttempts.RecordFailure(username)
		recordMFAAuditEvent(r, username, mfaFactorTOTP, "rejected")
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.Unauthenticated,
				"errors.mfa.invalidCode",
				"errors.mfa.invalidCodeHint",
			).WithField("code"),
		)
		return
	}

	// FinishSecondFactor claims the pending token, so of two requests racing
	// with valid codes only one opens a session.
	tokens, tokenErr := s.sessions.FinishSecondFactor(req.MFAToken, func(string) error { return nil })
	if errors.Is(tokenErr, session.ErrInvalidToken) {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.mfa.invalidToken", "errors.mfa.signInAgainHint"))
		return
	}
	if tokenErr != nil {
		writeErr(w, r, internalErr(r, tokenErr, "errors.auth.sessionCreateFailed"))
		return
	}
	s.sessions.SetCookies(w, tokens)
	recordMFAAuditEvent(r, username, mfaFactorTOTP, "success")
	authlog.Succeeded(r.Context(), logger.With("factor", mfaFactorTOTP), r, authlog.EventLogin,
		s.proxies.ClientIP(r), username)

	apierr.WriteJSON(w, r, logger, http.StatusOK, LoginResponse{
		Token:   tokens.Access,
		Expires: tokens.AccessExpires.Unix(),
	})
}

// ----------------------------------------------------------------------
// WebAuthn registration
// ----------------------------------------------------------------------

// MFAStatusResponse is returned by GET /api/v1/auth/mfa/status.
type MFAStatusResponse struct {
	TOTPEnabled       bool `json:"totpEnabled"`
	WebAuthnEnabled   bool `json:"webauthnEnabled"`
	WebAuthnCredCount int  `json:"webauthnCredentialCount"`
}

// handleMFAStatus returns a compact MFA enrolment summary for the UI.
func (s *Server) handleMFAStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	username := usernameFromContext(r)
	if username == "" || !s.identityMFA.Available() {
		writeErr(w, r, localErr(r, apierr.Unauthenticated, "errors.auth.unauthorized", "errors.auth.unauthorizedHint"))
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.mfaStatus(r.Context(), username))
}

// auditMFAUpdated is the audit action of a second factor added or removed.
const auditMFAUpdated = "auth.mfa.updated"

func (s *Server) mfaStatus(ctx context.Context, username string) MFAStatusResponse {
	_, totpEnabled, _ := s.identityMFA.GetTOTP(ctx, username)
	var credCount int
	if user, err := s.identityUsers.Get(ctx, username); err == nil {
		if creds, listErr := s.identityMFA.ListWebAuthnCredentials(ctx, user.ID); listErr == nil {
			credCount = len(creds)
		}
	}
	return MFAStatusResponse{
		TOTPEnabled:       totpEnabled,
		WebAuthnEnabled:   credCount > 0,
		WebAuthnCredCount: credCount,
	}
}
