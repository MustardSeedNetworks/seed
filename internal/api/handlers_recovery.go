package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/foundation/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// RecoveryStatusResponse represents the recovery mode status.
type RecoveryStatusResponse struct {
	Active        bool   `json:"active"`
	RemainingTime int    `json:"remainingTime,omitempty"` // Seconds remaining until token expires
	Instructions  string `json:"instructions,omitempty"`
}

// RecoveryCompleteRequest represents a password recovery request.
type RecoveryCompleteRequest struct {
	Token    string `json:"token"    validate:"required"`
	Password string `json:"password" validate:"required,min=8"`
}

// RecoveryCompleteResponse represents a recovery completion response.
type RecoveryCompleteResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// handleRecoveryStatus reports whether a recovery token is waiting. It is
// public so the login page can ask, and asking is what turns the operator's
// trigger file into a token.
func (s *Server) handleRecoveryStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.recovery == nil {
		apierr.WriteJSON(w, r, logger, http.StatusOK, RecoveryStatusResponse{Active: false})
		return
	}
	window, active := pollRecovery(s.recovery)
	resp := RecoveryStatusResponse{Active: active}
	if active {
		resp.RemainingTime = int(time.Until(window.ExpiresAt).Seconds())
		resp.Instructions = "Enter the recovery token from " + window.Path
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// handleRecoveryComplete resets the admin password with a recovery token. The
// token is checked first, in constant time; only a caller holding it reaches
// the password policy and the Argon2 hash. The write then replaces the
// password, clears the admin's TOTP (enrolled or staged) and passkeys, and
// ends every session, and the token is spent only when that write succeeded.
func (s *Server) handleRecoveryComplete(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	clientIP := s.getClientIP(r)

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

	var req RecoveryCompleteRequest
	if !decodeJSONStrictLocalizedWith(w, r, &req, MaxBodySizeAuth,
		logger, localizer, "client_ip", clientIP) {
		return
	}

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
	s.config.RLock()
	username := s.config.Auth.DefaultUsername
	s.config.RUnlock()
	logger.InfoContext(r.Context(), "Password recovery completed; second factors cleared and sessions ended",
		"client_ip", clientIP, "username", username,
		"event", "password_change", "result", "accepted", "source", "recovery")

	apierr.WriteJSON(w, r, logger, http.StatusOK, RecoveryCompleteResponse{
		Success: true,
		Message: "Password has been reset. Two-factor sign-in and passkeys were removed; " +
			"enrol them again after signing in. All existing sessions have been signed out.",
	})
}

// respondRecoveryFailure maps a failed Recover to its response.
func (s *Server) respondRecoveryFailure(w http.ResponseWriter, r *http.Request, err error) {
	logger := logging.FromContext(r.Context())
	clientIP := s.getClientIP(r)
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
			"Generate a new recovery token with the recovery command on the host, then try again."))
	default:
		writeErr(w, r, internalErr(r, err, "errors.recovery.failed"))
	}
}

// applyRecovery is the write Recover runs while it holds the token: policy,
// hash, then the user store in one transaction (hash, no TOTP, no passkeys, no
// lockout, a bumped token version that ends every session), then the config
// file and the in-memory credential. Every failure is returned, so the token
// survives it. With no user row for the admin (or no user store) the config
// hash is the only copy and there are no stored factors to clear.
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
	if s.identityMFA.Available() {
		resetErr := s.identityMFA.ResetCredentials(ctx, username, hash)
		if resetErr != nil && !errors.Is(resetErr, users.ErrUserNotFound) {
			return fmt.Errorf("reset admin credentials: %w", resetErr)
		}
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
	// A passkey ceremony begun before the reset must not complete after it.
	s.passkeyCeremonies.Clear()
	return nil
}

// RecoveryInstructionsResponse provides instructions for starting recovery.
type RecoveryInstructionsResponse struct {
	TriggerFile string   `json:"triggerFile"`
	TokenFile   string   `json:"tokenFile"`
	ExpiryTime  string   `json:"expiryTime"`
	Steps       []string `json:"steps"`
}

// handleRecoveryInstructions returns instructions for password recovery.
// This is a public endpoint that provides information without exposing secrets.
func (s *Server) handleRecoveryInstructions(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.recovery == nil {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Unavailable,
				"Password recovery is not configured",
				i18n.FromRequest(r).T("errors.service.notAvailableHint"),
			),
		)
		return
	}
	trigger := s.recovery.TriggerPath()
	token := recoveryTokenPath(s.recovery)
	expiry := recovery.DefaultTTL.String()
	apierr.WriteJSON(w, r, logger, http.StatusOK, RecoveryInstructionsResponse{
		TriggerFile: trigger,
		TokenFile:   token,
		ExpiryTime:  expiry,
		Steps: []string{
			"1. SSH into the server",
			"2. Create the trigger file: touch " + trigger,
			"3. Reload this page, then read the token: cat " + token,
			"4. Enter the token here with your new password",
			"5. The token expires after " + expiry + " and works once",
			"6. Two-factor sign-in and passkeys are removed; enrol them again after signing in",
		},
	})
}
