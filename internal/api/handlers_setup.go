package api

// handlers_setup.go holds the first-run setup endpoints: setup status and
// the operator-initiated creation of the bootstrap admin.

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/foundation/pkg/setupcode"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// SetupStatusResponse represents the setup status response.
type SetupStatusResponse struct {
	NeedsSetup        bool   `json:"needsSetup"`
	SuggestedPassword string `json:"suggestedPassword,omitempty"`
	Username          string `json:"username"` // Fixes #768 - provide username from config
	// SetupTokenFile is where the operator reads the token setup/complete
	// requires. The token itself is never returned here.
	SetupTokenFile string `json:"setupTokenFile,omitempty"`
}

// setupRequired reports whether the local admin has not been created yet.
func (s *Server) setupRequired() bool {
	s.config.RLock()
	defer s.config.RUnlock()
	return auth.IsDefaultPasswordHash(s.config.Auth.DefaultPasswordHash)
}

// handleSetupStatus checks if initial setup is required (fixes #544 - split from handlers.go).
func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	// Check if using default password
	needsSetup := s.setupRequired()

	// Security fix #891: Check if setup mode has timed out
	if needsSetup && !s.setupModeStartTime.IsZero() {
		setupDuration := time.Since(s.setupModeStartTime)
		if setupDuration > setupModeTimeoutMin*time.Minute {
			logger.WarnContext(r.Context(), "Setup mode has expired", "event", "auth.setup.expired",
				"elapsed_minutes", setupDuration.Minutes())
			sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeSetupExpired,
				"Setup mode has expired. Please restart the server to try again.", "")
			return
		}
	}

	resp := SetupStatusResponse{
		NeedsSetup: needsSetup,
		Username:   s.config.Auth.DefaultUsername, // Fixes #768 - provide username from config
	}

	if needsSetup {
		suggestedPassword, err := setupcode.GeneratePassword()
		if err == nil {
			resp.SuggestedPassword = suggestedPassword
		}
		resp.SetupTokenFile = s.setupTokenManager().FilePath()
	}

	sendJSONResponse(w, logger, http.StatusOK, resp)
}

// SetupCompleteRequest represents the setup completion request.
type SetupCompleteRequest struct {
	Password   string `json:"password"   validate:"required,min=8"`
	SetupToken string `json:"setupToken" validate:"required"` // Security fix #724, #758
}

// SetupCompleteResponse acknowledges that the admin password is set.
type SetupCompleteResponse struct {
	Status string `json:"status" jsonschema:"enum=success"`
}

func ensurePostMethod(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) bool {
	if r.Method == http.MethodPost {
		return true
	}

	sendErrorResponseWithDetails(
		w,
		logger,
		http.StatusMethodNotAllowed,
		ErrCodeMethodNotAllowed,
		localizer.T("errors.api.methodNotAllowed"),
		"",
	) // fixes #694, #699
	return false
}

func (s *Server) ensureSetupCompletionAllowed(
	w http.ResponseWriter,
	logger *slog.Logger,
	_ *i18n.Localizer,
	clientIP string,
) bool {
	// Security: Only allow setup when password is still the default (fixes #758, #724)
	// This prevents unauthenticated password reset after initial setup
	if !auth.IsDefaultPasswordHash(s.config.Auth.DefaultPasswordHash) {
		logger.Warn("Setup complete attempted after initial setup already done",
			"client_ip", clientIP,
			"event", "auth.setup.blocked")
		sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeForbidden,
			"Setup has already been completed. Use authenticated password change instead.", "")
		return false
	}

	// Security fix #891: Check if setup mode has timed out
	if !s.setupModeStartTime.IsZero() {
		setupDuration := time.Since(s.setupModeStartTime)
		if setupDuration > setupModeTimeoutMin*time.Minute {
			logger.Warn("Setup completion attempted after timeout",
				"client_ip", clientIP,
				"elapsed_minutes", setupDuration.Minutes(),
				"event", "auth.setup.timeout_complete_blocked")
			sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeSetupExpired,
				"Setup mode has expired. Please restart the server to try again.", "")
			return false
		}
	}

	return true
}

func decodeSetupCompleteRequest(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) (SetupCompleteRequest, bool) {
	var req SetupCompleteRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeAuth, logger, localizer) {
		return SetupCompleteRequest{}, false
	}

	return req, true
}

func (s *Server) ensureValidSetupToken(
	w http.ResponseWriter,
	logger *slog.Logger,
	clientIP string,
	token string,
) bool {
	// The token proves the caller can read the host's data directory, so a
	// network peer or a cross-site form cannot complete setup (#724, #758).
	if s.setupTokenManager().Validate(strings.TrimSpace(token)) {
		return true
	}

	logger.Warn("Setup complete attempted with invalid token",
		"client_ip", clientIP,
		"event", "auth.setup.invalid_token")
	sendErrorResponseWithDetails(w, logger, http.StatusForbidden, ErrCodeForbidden,
		"Invalid setup token. Copy it from "+s.setupTokenManager().FilePath()+" and try again.", "")
	return false
}

// handleSetupComplete completes initial setup by setting admin password (fixes #544 - split from handlers.go).
// Security fix #758, #724: Requires valid setup token and only allows when setup is actually needed.
func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	clientIP := s.getClientIP(r)

	if !ensurePostMethod(w, r, logger, localizer) {
		return
	}

	if !s.ensureSetupCompletionAllowed(w, logger, localizer, clientIP) {
		return
	}

	req, ok := decodeSetupCompleteRequest(w, r, logger, localizer)
	if !ok {
		return
	}

	if !s.ensureValidSetupToken(w, logger, clientIP, req.SetupToken) {
		return
	}

	username := s.config.Auth.DefaultUsername
	if !s.checkPassword(w, r, "setup", username, req.Password) {
		return
	}

	hash, err := fndpw.Hash(req.Password)
	if err != nil {
		sendErrorResponseWithDetails(w, logger, http.StatusInternalServerError, ErrCodeInternal,
			localizer.T("errors.api.internalError"), "")
		return
	}

	// Update config with new password hash
	// NOTE: Must unlock before Save() - Save() acquires RLock internally (fixes #783, #815)
	s.config.Lock()
	s.config.Auth.DefaultPasswordHash = hash
	s.config.Unlock() // Explicit unlock before Save() to prevent deadlock

	// Create the admin user, or update its password when it already exists.
	// With no user store the config hash below stays the only copy.
	if _, createErr := s.identityUsers.Create(r.Context(), username, hash, "admin"); createErr != nil &&
		!errors.Is(createErr, users.ErrUnavailable) {
		if updateErr := s.identityUsers.UpdatePassword(r.Context(), username, hash); updateErr != nil {
			logger.ErrorContext(r.Context(), "Failed to update user in database", "error", updateErr)
		}
	}

	// Update auth manager (also updates database via UserStore if set)
	s.authManager().UpdatePasswordHash(r.Context(), hash)

	// Save config to disk
	if saveErr := s.config.Save(s.configPath); saveErr != nil {
		logger.ErrorContext(r.Context(), "Failed to save config after setup", "error", saveErr)
		sendErrorResponseWithDetails(w, logger, http.StatusInternalServerError, ErrCodeInternal,
			localizer.T("errors.config.failedToSave"), "")
		return
	}

	if consumeErr := s.setupTokenManager().Consume(); consumeErr != nil {
		logger.WarnContext(r.Context(), "Failed to remove setup token file", "error", consumeErr)
	}

	// Security audit log: initial setup completed (fixes #697)
	logger.InfoContext(r.Context(), "Initial setup completed - admin password changed",
		"client_ip", clientIP,
		"event", "password_change",
		"result", "accepted",
		"setup", true)

	sendJSONResponse(w, logger, http.StatusOK, SetupCompleteResponse{Status: statusSuccess})
}

// passwordRejection is the 400 body for a password the policy refused. error
// is localized; reason is the stable machine value the UI keys on.
type passwordRejection struct {
	Error       string `json:"error"`
	Reason      string `json:"reason"                 jsonschema:"enum=too_short,enum=too_long,enum=weak,enum=breached"`
	Score       int    `json:"score"`
	BreachCount int    `json:"breach_count,omitempty"`
}

// checkPassword runs the shared password policy on a password about to be
// stored and writes the 400 when it is refused. source labels the audit log
// (setup, recovery, user_create, user_change, admin_reset). Returns true when
// the password may be stored.
func (s *Server) checkPassword(
	w http.ResponseWriter, r *http.Request, source, username, password string,
) bool {
	ctx := r.Context()
	logger := logging.FromContext(ctx)
	result, err := auth.CheckPassword(ctx, password, []string{username})
	if result.BreachErr != nil {
		logger.WarnContext(ctx, "HIBP breach check failed; password not checked against the corpus",
			"error", result.BreachErr, "event", "auth.password.hibp_unreachable")
	}
	if err == nil {
		return true
	}

	var rej *passwordpolicy.Rejection
	if !errors.As(err, &rej) {
		logger.ErrorContext(ctx, "Password policy failed", "error", err)
		sendErrorResponseWithDetails(w, logger, http.StatusInternalServerError, ErrCodeInternal,
			i18n.FromRequest(r).T("errors.api.internalError"), "")
		return false
	}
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
	return false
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
