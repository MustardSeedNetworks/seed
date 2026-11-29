package api

// handlers_setup.go holds the first-run setup endpoints: setup status and
// the operator-initiated creation of the bootstrap admin.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// SetupStatusResponse represents the setup status response.
type SetupStatusResponse struct {
	NeedsSetup        bool   `json:"needsSetup"`
	SuggestedPassword string `json:"suggestedPassword,omitempty"`
	Username          string `json:"username"` // Fixes #768 - provide username from config
	// SetupTokenFile is where the operator reads the setup code setup/complete
	// requires. The code itself is never returned here.
	SetupTokenFile string `json:"setupTokenFile,omitempty"`
}

// setupRequired reports whether the local admin has not been created yet.
func (s *Server) setupRequired() bool {
	s.config.RLock()
	defer s.config.RUnlock()
	return auth.IsDefaultPasswordHash(s.config.Auth.DefaultPasswordHash)
}

// handleSetupStatus checks if initial setup is required (fixes #544 - split from handlers.go).
// While setup is pending it makes sure a setup code is outstanding, so an
// expired code is replaced by asking again rather than by a restart.
func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	needsSetup := s.setupRequired()

	s.config.RLock()
	resp := SetupStatusResponse{NeedsSetup: needsSetup, Username: s.config.Auth.DefaultUsername}
	s.config.RUnlock()

	if needsSetup {
		if suggested, err := setupcode.GeneratePassword(); err == nil {
			resp.SuggestedPassword = suggested
		}
		s.ensureSetupCode()
		if s.setupCodes != nil {
			if issued, live := s.setupCodes.Outstanding(); live {
				resp.SetupTokenFile = issued.Path
			}
		}
	}

	sendJSONResponse(w, logger, http.StatusOK, resp)
}

// SetupCompleteRequest represents the setup completion request.
type SetupCompleteRequest struct {
	Password   string `json:"password"   validate:"required,min=8"`
	SetupToken string `json:"setupToken" validate:"required"` // the setup code from the 0600 file
}

// SetupCompleteResponse acknowledges that the admin password is set.
type SetupCompleteResponse struct {
	Status string `json:"status" jsonschema:"enum=success"`
}

// errAlreadyClaimed is the claim's answer when another request finished
// setup first.
var errAlreadyClaimed = errors.New("setup already completed")

// handleSetupComplete sets the bootstrap admin's password. The setup code is
// checked first, in constant time, and only a caller holding it reaches the
// password policy and the Argon2 hash, so an unauthenticated peer cannot make
// the daemon hash anything. A rejected password leaves the code valid.
func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	clientIP := s.getClientIP(r)

	if r.Method != http.MethodPost {
		sendErrorResponseWithDetails(w, logger, http.StatusMethodNotAllowed, ErrCodeMethodNotAllowed,
			localizer.T("errors.api.methodNotAllowed"), "")
		return
	}
	if !s.setupRequired() {
		logger.WarnContext(r.Context(), "Setup complete attempted after initial setup already done",
			"client_ip", clientIP, "event", "auth.setup.blocked")
		sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeForbidden,
			"Setup has already been completed. Use authenticated password change instead.", "")
		return
	}
	var req SetupCompleteRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeAuth, logger, localizer) {
		return
	}
	if s.setupCodes == nil {
		sendErrorResponseWithDetails(w, logger, http.StatusServiceUnavailable, ErrCodeServiceUnavail,
			"Setup is unavailable: the setup code could not be written. Check the daemon log.", "")
		return
	}

	err := s.setupCodes.Redeem(r.Context(), req.SetupToken, func(ctx context.Context) error {
		return s.claimAdmin(ctx, clientIP, req.Password)
	})
	if errors.Is(err, setupcode.ErrLeftover) {
		logger.WarnContext(r.Context(), "Setup completed but the setup code file was not removed", "error", err)
		err = nil
	}
	if err != nil {
		s.respondSetupFailure(w, r, err)
		return
	}

	logger.InfoContext(r.Context(), "Initial setup completed - admin password set",
		"client_ip", clientIP, "event", "password_change", "result", "accepted", "setup", true)
	sendJSONResponse(w, logger, http.StatusOK, SetupCompleteResponse{Status: statusSuccess})
}

// respondSetupFailure maps a failed redeem to its response.
func (s *Server) respondSetupFailure(w http.ResponseWriter, r *http.Request, err error) {
	logger := logging.FromContext(r.Context())
	clientIP := s.getClientIP(r)
	var rej *passwordpolicy.Rejection
	switch {
	case errors.As(err, &rej):
		s.writePasswordRejection(w, r, "setup", rej)
	case isHashBusy(err):
		writeHashBusy(w, r)
	case errors.Is(err, setupcode.ErrExpired):
		logger.WarnContext(r.Context(), "Setup complete attempted with an expired code", "client_ip", clientIP,
			"event", "auth.setup.code_expired")
		sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeSetupExpired,
			"The setup code has expired. Reload this page for a new code, then copy it from the file.", "")
	case errors.Is(err, setupcode.ErrMismatch), errors.Is(err, setupcode.ErrNoCode):
		logger.WarnContext(r.Context(), "Setup complete attempted with an invalid code", "client_ip", clientIP,
			"event", "auth.setup.invalid_token")
		sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeForbidden,
			"Invalid setup code. Copy it from the file named on this page and try again.", "")
	case errors.Is(err, errAlreadyClaimed):
		sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeForbidden,
			"Setup has already been completed. Use authenticated password change instead.", "")
	default:
		logger.ErrorContext(r.Context(), "Setup failed", "error", err)
		sendErrorResponseWithDetails(w, logger, http.StatusInternalServerError, ErrCodeInternal,
			i18n.FromRequest(r).T("errors.config.failedToSave"), "")
	}
}

// claimAdmin is the claiming write setupcode.Redeem runs while it holds the
// code: policy, hash, the user store, then the config file. Every failure is
// returned, so the code is spent only when the admin really exists. The user
// store write comes first and is idempotent (create, or reset an existing
// admin), so a config save that fails can be retried with the same code.
func (s *Server) claimAdmin(ctx context.Context, client, password string) error {
	if !s.setupRequired() {
		return errAlreadyClaimed
	}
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
	return nil
}

// storeAdmin creates the bootstrap admin, or, when the user store already has
// one (a config reset over a kept database), replaces its password and clears
// its second factors and sessions in one write: the new owner proved control
// of the host and must not inherit the old owner's factors. With no user store
// the config hash is the only copy.
func (s *Server) storeAdmin(ctx context.Context, username, hash string) error {
	_, err := s.identityUsers.Create(ctx, username, hash, roles.Admin)
	switch {
	case err == nil, errors.Is(err, users.ErrUnavailable):
		return nil
	case errors.Is(err, users.ErrUserExists):
		if resetErr := s.identityMFA.ResetCredentials(ctx, username, hash); resetErr != nil {
			return fmt.Errorf("reset existing admin: %w", resetErr)
		}
		s.passkeyCeremonies.Clear()
		return nil
	default:
		return fmt.Errorf("create admin: %w", err)
	}
}

// passwordRejection is the 400 body for a password the policy refused. error
// is localized; reason is the stable machine value the UI keys on.
type passwordRejection struct {
	Error       string `json:"error"`
	Reason      string `json:"reason"                jsonschema:"enum=too_short,enum=too_long,enum=weak,enum=breached"`
	Score       int    `json:"score"`
	BreachCount int    `json:"breachCount,omitempty"`
}

// checkPassword runs the shared password policy on a password about to be
// stored. A refusal is a *passwordpolicy.Rejection.
func (s *Server) checkPassword(ctx context.Context, username, password string) error {
	result, err := auth.CheckPassword(ctx, password, []string{username})
	if result.BreachErr != nil {
		logging.FromContext(ctx).WarnContext(ctx,
			"HIBP breach check failed; password not checked against the corpus",
			"error", result.BreachErr, "event", "auth.password.hibp_unreachable")
	}
	return err
}

// enforcePassword is checkPassword for a handler that has nothing to redeem
// first: it writes the 400 itself. source labels the audit log (recovery,
// user_create, user_change, admin_reset). Returns true when the password may
// be stored.
func (s *Server) enforcePassword(
	w http.ResponseWriter, r *http.Request, source, username, password string,
) bool {
	err := s.checkPassword(r.Context(), username, password)
	if err == nil {
		return true
	}
	var rej *passwordpolicy.Rejection
	if !errors.As(err, &rej) {
		logger := logging.FromContext(r.Context())
		logger.ErrorContext(r.Context(), "Password policy failed", "error", err)
		sendErrorResponseWithDetails(w, logger, http.StatusInternalServerError, ErrCodeInternal,
			i18n.FromRequest(r).T("errors.api.internalError"), "")
		return false
	}
	s.writePasswordRejection(w, r, source, rej)
	return false
}

// writePasswordRejection writes the 400 for a refused password and logs it.
func (s *Server) writePasswordRejection(
	w http.ResponseWriter, r *http.Request, source string, rej *passwordpolicy.Rejection,
) {
	ctx := r.Context()
	logger := logging.FromContext(ctx)
	reason, key, data := rejectionText(rej)
	logger.WarnContext(ctx, "Password change rejected by policy",
		"client_ip", s.getClientIP(r),
		"event", "password_change",
		"result", "rejected",
		"reject_reason", reason,
		"source", source,
		"score", rej.Score,
		"breach_count", rej.BreachCount)

	sendJSONResponse(w, logger, http.StatusBadRequest, passwordRejection{
		Error:       i18n.FromRequest(r).TWithData(key, data),
		Reason:      reason,
		Score:       rej.Score,
		BreachCount: rej.BreachCount,
	})
}

// rejectionText maps a policy rejection to its wire reason and i18n key.
func rejectionText(rej *passwordpolicy.Rejection) (string, string, map[string]any) {
	switch {
	case errors.Is(rej, passwordpolicy.ErrTooShort):
		return "too_short", "errors.password.tooShort", map[string]any{"min": passwordpolicy.MinLength}
	case errors.Is(rej, passwordpolicy.ErrTooLong):
		return "too_long", "errors.password.tooLong", map[string]any{"max": fndpw.MaxBytes}
	case errors.Is(rej, passwordpolicy.ErrBreached):
		return "breached", "errors.password.breached", nil
	default:
		return "weak", "errors.password.weak", nil
	}
}
