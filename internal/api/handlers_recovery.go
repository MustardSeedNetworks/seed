package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// RecoveryCompleteResponse represents a recovery completion response.
type RecoveryCompleteResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// handleRecoveryStatus serves recovery.Status. It is public so the login page
// can ask, and asking is what turns the operator's trigger file into a token.
// An unclaimed install, or one without recovery, has nothing to recover and
// answers recovery.Status{}.
func (s *Server) handleRecoveryStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.recovery == nil || s.setupRequired() {
		apierr.WriteJSON(w, r, logger, http.StatusOK, recovery.Status{})
		return
	}
	// pollRecovery logs the trigger it turns into a token; Status then finds
	// that token outstanding and only reports it. A trigger Status cannot
	// read was logged by pollRecovery, and Status still carries the step that
	// creates it.
	pollRecovery(s.recovery)
	status, _ := s.recovery.Status()
	apierr.WriteJSON(w, r, logger, http.StatusOK, status)
}

// handleRecoveryComplete resets the admin password with a recovery token. The
// token is checked first, in constant time; only a caller holding it reaches
// the password policy and the Argon2 hash. The write then replaces the
// password, clears the admin's TOTP (enrolled or staged) and passkeys, and
// ends every session, and the token is spent only when that write succeeded.
func (s *Server) handleRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	clientIP := s.proxies.ClientIP(r)

	if s.recovery == nil {
		logger.WarnContext(r.Context(), "Recovery attempt but recovery is not available",
			"client_ip", clientIP, "event", "auth.recovery.not_configured")
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Unavailable,
				"Password recovery is not available",
				i18n.FromRequest(r).T("errors.service.notAvailableHint"),
			),
		)
		return
	}
	if d := s.loginRateLimiter().Peek(clientIP); !d.Allowed {
		logger.WarnContext(r.Context(), "Recovery blocked due to rate limiting",
			"client_ip", clientIP, "event", "auth.recovery.blocked")
		writeErr(w, r, apierr.New(
			apierr.RateLimited,
			"Too many recovery attempts from this address.",
			fmt.Sprintf("Wait %d minutes, then try again with the recovery token.", wholeMinutes(d.RetryAfter)),
		).WithRetryAfter(d.RetryAfter))
		return
	}

	var req recovery.CompleteRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, MaxBodySizeAuth,
		logger, localizer, "client_ip", clientIP) {
		return
	}

	s.config.RLock()
	username := s.config.Auth.DefaultUsername
	s.config.RUnlock()
	before, _ := s.identityUsers.Get(r.Context(), username)
	revoked := s.tokensInForce(r.Context(), username)
	err := s.recovery.Recover(r.Context(), req.Token, func(ctx context.Context) error {
		return s.applyRecovery(ctx, clientIP, req.Password)
	})
	if errors.Is(err, recovery.ErrLeftover) {
		logger.WarnContext(r.Context(), "Recovery completed but the token file was not removed", "error", err)
		err = nil
	}
	if err != nil {
		s.respondRecoveryFailure(w, r, err)
		return
	}

	s.loginRateLimiter().Reset(clientIP)
	logger.InfoContext(r.Context(), "Password recovery completed; second factors cleared and sessions ended",
		"client_ip", clientIP, "username", username,
		"event", "password_change", "result", "accepted", "source", "recovery")
	s.recordAccountAudit(r, auditPasswordRecovered, username, before, true)
	s.recordTokensRevoked(r, revoked)

	apierr.WriteJSON(w, r, logger, http.StatusOK, RecoveryCompleteResponse{
		Success: true,
		Message: "Password has been reset. Two-factor sign-in, passkeys and API tokens were removed; " +
			"set them up again after signing in. All existing sessions have been signed out.",
	})
}

// auditPasswordRecovered is the audit action of either recovery. The request
// has no session, so the record's user is empty and its resource is the account.
const auditPasswordRecovered = "auth.password.recovered"

// respondRecoveryFailure maps a failed Recover to its response.
func (s *Server) respondRecoveryFailure(w http.ResponseWriter, r *http.Request, err error) {
	logger := logging.FromContext(r.Context())
	clientIP := s.proxies.ClientIP(r)
	var rej *passwordpolicy.Rejection
	switch {
	case errors.As(err, &rej):
		s.writePasswordRejection(w, r, "recovery", rej)
	case isHashBusy(err):
		writeHashBusy(w, r)
	case errors.Is(err, recovery.ErrMismatch), errors.Is(err, recovery.ErrNoToken),
		errors.Is(err, recovery.ErrExpired):
		logger.WarnContext(r.Context(), "Recovery failed - invalid or expired token",
			"client_ip", clientIP, "event", "auth.recovery.invalid_token")
		s.loginRateLimiter().Allow(clientIP)
		writeErr(w, r, apierr.New(apierr.Unauthenticated, "Invalid or expired recovery token",
			"Create the trigger file on the host again with the command the recovery page shows, "+
				"then enter the new token.").WithField("token"))
	default:
		writeErr(w, r, internalErr(r, err, "errors.recovery.failed"))
	}
}

// applyRecovery is the write Recover runs while it holds the token: policy,
// hash, then the user store, then the config file and the in-memory
// credential. The store write is setup's (storeAdmin): the config admin comes
// out an active admin with the new password, no TOTP, no passkeys, no API
// tokens, no lockout and a bumped token version, and is created when another
// admin deleted it, since whoever proved control of the host must end up able to
// sign in and manage it. Every failure is returned, so the token survives it.
// With no user store the config hash is the only copy.
func (s *Server) applyRecovery(ctx context.Context, client, password string) error {
	s.config.RLock()
	username := s.config.Auth.DefaultUsername
	s.config.RUnlock()

	if err := s.checkPassword(ctx, username, password); err != nil {
		return err
	}
	hash, err := s.hashPassword(ctx, client, password)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err = s.storeAdmin(ctx, username, hash); err != nil {
		return err
	}

	s.config.Lock()
	previous := s.config.Auth.DefaultPasswordHash
	s.config.Auth.DefaultPasswordHash = hash
	s.config.Unlock() // Save takes its own read lock (#783, #815).
	if err = s.config.Save(s.configPath); err != nil {
		s.config.Lock()
		s.config.Auth.DefaultPasswordHash = previous
		s.config.Unlock()
		return fmt.Errorf("save config: %w", err)
	}
	s.authManager().SetPasswordHash(hash)
	// Recovery proves control of the host, not of any session: every account
	// signs in again.
	s.sessions.RevokeAll()
	// A passkey ceremony or recovery grant from before the reset must not
	// complete after it.
	s.passkeyCeremonies.Clear()
	s.passkeyGrants.Clear()
	return nil
}
