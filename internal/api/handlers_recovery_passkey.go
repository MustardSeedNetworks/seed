package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/authlog"
	"github.com/MustardSeedNetworks/roots/pkg/passkey"
	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Passkey recovery (roots pkg/recovery) is "Forgot password" for an account
// with a passkey: begin starts a discoverable ceremony, finish verifies the
// assertion and earns a grant, complete spends the grant on a new password.
// No step opens a session. The account keeps its TOTP and passkeys, since the
// user has just proved one; the password write bumps its token version, which
// ends every session it had. File-trigger recovery stays the fallback for an
// account with no passkey or a lost one.

// recoveryGrantCookie binds a grant to the browser that proved the passkey.
// It is scoped to the complete route, so it travels with no other request.
const recoveryGrantCookie = "seed_recovery_grant"

func setRecoveryGrantCookie(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     recoveryGrantCookie,
		Value:    value,
		Path:     APIVersionPrefix + "/recovery/passkey/complete",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	})
}

// passkeyRecoveryReady answers the refusals every step shares: the method,
// the login rate limiter, an unclaimed install and a listener with no passkey
// relying party.
func (s *Server) passkeyRecoveryReady(w http.ResponseWriter, r *http.Request) bool {
	if !requirePost(w, r) {
		return false
	}
	logger := logging.FromContext(r.Context())
	if s.handleLoginRateLimited(w, r, logger, i18n.FromRequest(r), s.proxies.ClientIP(r)) {
		return false
	}
	if s.passkeys == nil || s.setupRequired() {
		writeErr(w, r, localErr(r, apierr.Unavailable,
			"errors.recovery.passkeyUnavailable", "errors.recovery.passkeyUnavailableHint"))
		return false
	}
	return true
}

// handlePasskeyRecoveryBegin starts a username-free ceremony whose proof only
// earns a password reset.
func (s *Server) handlePasskeyRecoveryBegin(w http.ResponseWriter, r *http.Request) {
	if !s.passkeyRecoveryReady(w, r) {
		return
	}
	logger := logging.FromContext(r.Context())
	opts, session, err := s.passkeys.BeginLogin()
	if err == nil {
		err = s.startPasskeyCeremony(w, passkey.Recovery, session, "")
	}
	if err != nil {
		logger.WarnContext(r.Context(), "Passkey recovery begin failed", "error", err)
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.mfa.passkeyBusy", "errors.mfa.passkeyBusyHint"))
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, newWebAuthnRequestOptions(opts))
}

// handlePasskeyRecoveryFinish verifies the assertion, persists the updated
// credential record and answers a recovery.PasskeyGrant. A passkey no active
// account holds is 401.
func (s *Server) handlePasskeyRecoveryFinish(w http.ResponseWriter, r *http.Request) {
	if !s.passkeyRecoveryReady(w, r) {
		return
	}
	logger := logging.FromContext(r.Context())
	clientIP := s.proxies.ClientIP(r)
	session, ok := s.takePasskeyCeremony(w, r, passkey.Recovery, "")
	if !ok {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.mfa.sessionExpired", "errors.mfa.sessionExpiredHint"))
		return
	}

	var username string
	_, credential, err := s.passkeys.FinishLogin(s.resolvePasskeyOwner(r.Context(), &username), session, r)
	if err != nil {
		s.loginRateLimiter().Allow(clientIP)
		authlog.Forbidden(r.Context(), logger.With("factor", "webauthn", "source", "passkey_recovery"), r,
			authlog.ReasonCredentials, clientIP, username)
		writeErr(w, r, localErr(r, apierr.Unauthenticated,
			"errors.recovery.passkeyNoAccount", "errors.recovery.passkeyNoAccountHint"))
		return
	}
	if s.refusePasskeyOfSSOAccount(w, r, username) {
		return
	}
	record, err := passkey.MarshalCredential(*credential)
	if err == nil {
		err = s.identityMFA.UpdateWebAuthnCredential(r.Context(), credential.ID, record)
	}
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.recovery.failed"))
		return
	}

	const secretBytes = 32
	secret := make([]byte, secretBytes)
	_, _ = rand.Read(secret) // crypto/rand.Read never returns an error
	browser := base64.RawURLEncoding.EncodeToString(secret)
	grant, err := s.passkeyGrants.Issue(username, browser)
	if err != nil {
		logger.WarnContext(r.Context(), "Passkey recovery grant refused", "error", err)
		writeErr(w, r, localErr(r, apierr.Unavailable, "errors.mfa.passkeyBusy", "errors.mfa.passkeyBusyHint"))
		return
	}
	setRecoveryGrantCookie(w, browser, int(recovery.GrantTTL.Seconds()))
	apierr.WriteJSON(w, r, logger, http.StatusOK, grant)
}

// handlePasskeyRecoveryComplete spends a grant on a new password. A spent,
// expired or foreign grant is 401; a password the policy refuses is 400 on
// field "password" and leaves the grant usable until it expires.
func (s *Server) handlePasskeyRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	if !s.passkeyRecoveryReady(w, r) {
		return
	}
	logger := logging.FromContext(r.Context())
	clientIP := s.proxies.ClientIP(r)
	var req recovery.PasskeyCompleteRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, MaxBodySizeAuth,
		logger, i18n.FromRequest(r), "client_ip", clientIP) {
		return
	}
	var browser string
	if cookie, err := r.Cookie(recoveryGrantCookie); err == nil {
		browser = cookie.Value
	}

	var username string
	var before *users.User
	var revoked []TokenListItem
	err := s.passkeyGrants.Redeem(r.Context(), req.Grant, browser, func(ctx context.Context, account string) error {
		username = account
		before, _ = s.identityUsers.Get(ctx, account)
		revoked = s.tokensInForce(ctx, account)
		return s.applyPasskeyRecovery(ctx, clientIP, account, req.Password)
	})
	var rej *passwordpolicy.Rejection
	switch {
	case err == nil:
	case errors.As(err, &rej):
		s.writePasswordRejection(w, r, "passkey_recovery", rej)
		return
	case isHashBusy(err):
		writeHashBusy(w, r)
		return
	case errors.Is(err, recovery.ErrNoGrant), errors.Is(err, users.ErrUserNotFound):
		s.loginRateLimiter().Allow(clientIP)
		authlog.Forbidden(r.Context(), logger.With("source", "passkey_recovery"), r,
			authlog.ReasonCredentials, clientIP, username)
		writeErr(w, r, localErr(r, apierr.Unauthenticated,
			"errors.recovery.grantExpired", "errors.recovery.grantExpiredHint"))
		return
	default:
		writeErr(w, r, internalErr(r, err, "errors.recovery.failed"))
		return
	}

	setRecoveryGrantCookie(w, "", -1)
	s.loginRateLimiter().Reset(clientIP)
	authlog.Succeeded(r.Context(), logger.With("factor", "webauthn"), r, authlog.EventRecovery, clientIP, username)
	s.recordAccountAudit(r, auditPasswordRecovered, username, before, true)
	s.recordTokensRevoked(r, revoked)
	w.WriteHeader(http.StatusNoContent)
}

// applyPasskeyRecovery is the write Redeem runs while it holds the grant:
// policy, hash, then the user store, whose token-version bump ends every
// session the account had. A ceremony begun before the reset must not
// complete after it.
func (s *Server) applyPasskeyRecovery(ctx context.Context, client, username, password string) error {
	if err := s.checkPassword(ctx, username, password); err != nil {
		return err
	}
	hash, err := s.hashPassword(ctx, client, password)
	if err != nil {
		return err
	}
	if err = s.identityUsers.RecoverPassword(ctx, username, hash); err != nil {
		return err
	}
	s.passkeyCeremonies.Clear()
	return nil
}
