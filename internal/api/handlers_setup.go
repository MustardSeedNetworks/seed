package api

// handlers_setup.go holds the first-run setup endpoints: setup status and
// the operator-initiated creation of the bootstrap admin.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/logsafe"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/foundation/pkg/securedir"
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
	// Username is the configured admin: the wizard's default while setup is
	// pending, the claimed name afterwards.
	Username string `json:"username"`
	// SetupCodeStep is how an administrator on the host reads the setup code
	// setup/complete requires: the file and the exact command for this host.
	// The code itself is never returned here.
	SetupCodeStep *securedir.HostStep `json:"setupCodeStep,omitempty"`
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
				step := securedir.ReadStep(issued.Path)
				resp.SetupCodeStep = &step
			}
		}
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// SetupCompleteRequest represents the setup completion request.
type SetupCompleteRequest struct {
	Username   string `json:"username"   validate:"required"`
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

// usernameError carries a refused admin name out of the redeem callback.
type usernameError struct{ err error }

func (e usernameError) Error() string { return e.err.Error() }
func (e usernameError) Unwrap() error { return e.err }

// handleSetupComplete creates the bootstrap admin under the name the operator
// chose. The setup code is checked first, in constant time, and only a caller
// holding it reaches the username rule, the password policy and the Argon2
// hash, so an unauthenticated peer cannot make the daemon hash anything. A
// refused name or password leaves the code valid.
func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)
	clientIP := s.proxies.ClientIP(r)

	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, r)
		return
	}
	if !s.setupRequired() {
		logger.WarnContext(r.Context(), "Setup complete attempted after initial setup already done",
			"client_ip", clientIP, "event", "auth.setup.blocked")
		writeErr(w, r, errSetupDone())
		return
	}
	var req SetupCompleteRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeAuth, logger, localizer) {
		return
	}
	if s.setupCodes == nil {
		writeErr(w, r, apierr.New(
			apierr.Unavailable,
			"Setup is unavailable: the service could not write the one-time setup code.",
			"The service log from startup names why. Fix it and restart the service, or claim the install from a shell with `seed setup --generate-password`.",
		))
		return
	}

	err := s.setupCodes.Redeem(r.Context(), req.SetupToken, func(ctx context.Context) error {
		if nameErr := users.ValidateUsername(req.Username); nameErr != nil {
			return usernameError{nameErr}
		}
		return s.claimAdmin(ctx, clientIP, req.Username, req.Password)
	})
	if errors.Is(err, setupcode.ErrLeftover) {
		logger.WarnContext(r.Context(), "Setup completed but the setup code file was not removed", "error", err)
		err = nil
	}
	if err != nil {
		s.respondSetupFailure(w, r, err)
		return
	}

	logger.InfoContext(
		r.Context(),
		"Initial setup completed - admin account created",
		"username",
		logsafe.String(req.Username),
		"client_ip",
		clientIP,
		"event",
		"password_change",
		"result",
		"accepted",
		"setup",
		true,
	)
	apierr.WriteJSON(w, r, logger, http.StatusOK, SetupCompleteResponse{Status: statusSuccess})
}

// errSetupDone refuses a second claim: the install already has its admin.
func errSetupDone() *apierr.Error {
	return apierr.New(apierr.Conflict, "Setup has already been completed.",
		"Sign in with the admin account and change the password under Settings > Users.")
}

// respondSetupFailure maps a failed redeem to its response.
func (s *Server) respondSetupFailure(w http.ResponseWriter, r *http.Request, err error) {
	logger := logging.FromContext(r.Context())
	clientIP := s.proxies.ClientIP(r)
	var rej *passwordpolicy.Rejection
	var badName usernameError
	switch {
	case errors.As(err, &badName):
		writeErr(
			w,
			r,
			apierr.Invalid("username", "The username is not valid.", badName.Error()+". Correct it and resend."),
		)
	case errors.As(err, &rej):
		s.writePasswordRejection(w, r, "setup", rej)
	case isHashBusy(err):
		writeHashBusy(w, r)
	case errors.Is(err, setupcode.ErrExpired):
		logger.WarnContext(r.Context(), "Setup complete attempted with an expired code", "client_ip", clientIP,
			"event", "auth.setup.code_expired")
		writeErr(w, r, apierr.Wrap(err, apierr.Precondition,
			"The setup code has expired; each code lasts 15 minutes.",
			"Reload this page to get a new code, then run the command it shows again to read it."))
	case errors.Is(err, setupcode.ErrMismatch), errors.Is(err, setupcode.ErrNoCode):
		logger.WarnContext(r.Context(), "Setup complete attempted with an invalid code", "client_ip", clientIP,
			"event", "auth.setup.invalid_token")
		writeErr(w, r, apierr.New(apierr.PermissionDenied, "The setup code does not match.",
			"Run the command this page shows again and copy the code it prints; "+
				"the code changes every time the page issues a new one."))
	case errors.Is(err, errAlreadyClaimed):
		writeErr(w, r, errSetupDone())
	default:
		writeErr(w, r, osErr(r, err, "errors.setup.claimFailed"))
	}
}

// claimAdmin is the claiming write setupcode.Redeem runs while it holds the
// code: policy, hash, the user store, then the config file, which records the
// chosen name with the hash. Every failure is returned, so the code is spent
// only when the admin really exists. The user store write comes first and is
// idempotent (create, or reset an existing account to admin), so a config
// save that fails can be retried with the same code.
func (s *Server) claimAdmin(ctx context.Context, client, username, password string) error {
	if !s.setupRequired() {
		return errAlreadyClaimed
	}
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
	previousName, previousHash := s.config.Auth.DefaultUsername, s.config.Auth.DefaultPasswordHash
	s.config.Auth.DefaultUsername, s.config.Auth.DefaultPasswordHash = username, hash
	s.config.Unlock() // Save takes its own read lock (#783, #815).
	if err = s.config.Save(s.configPath); err != nil {
		s.config.Lock()
		s.config.Auth.DefaultUsername, s.config.Auth.DefaultPasswordHash = previousName, previousHash
		s.config.Unlock()
		return fmt.Errorf("save config: %w", err)
	}
	s.authManager().SetCredentials(username, hash)
	return nil
}

// storeAdmin creates the bootstrap admin, or, when the user store already has
// an account by that name (a config reset over a kept database), makes it an
// active admin with the new password and clears its second factors and
// sessions in one write: the new owner proved control of the host and must not
// inherit the old owner's factors. With no user store the config hash is the
// only copy.
func (s *Server) storeAdmin(ctx context.Context, username, hash string) error {
	_, err := s.identityUsers.Create(ctx, username, hash, roles.Admin)
	switch {
	case err == nil, errors.Is(err, users.ErrUnavailable):
		return nil
	case errors.Is(err, users.ErrUserExists):
		if resetErr := s.identityMFA.ClaimAdmin(ctx, username, hash); resetErr != nil {
			return fmt.Errorf("reset existing admin: %w", resetErr)
		}
		s.passkeyCeremonies.Clear()
		return nil
	default:
		return fmt.Errorf("create admin: %w", err)
	}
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
		writeErr(w, r, internalErr(r, err, "errors.password.checkFailed"))
		return false
	}
	s.writePasswordRejection(w, r, source, rej)
	return false
}

// writePasswordRejection writes the 400 for a refused password (invalid input
// on the password field, with how to pick one that passes) and logs why.
func (s *Server) writePasswordRejection(
	w http.ResponseWriter, r *http.Request, source string, rej *passwordpolicy.Rejection,
) {
	ctx := r.Context()
	logger := logging.FromContext(ctx)
	reason, key, data := rejectionText(rej)
	logger.WarnContext(ctx, "Password change rejected by policy",
		"client_ip", s.proxies.ClientIP(r),
		"event", "password_change",
		"result", "rejected",
		"reject_reason", reason,
		"source", source,
		"score", rej.Score,
		"breach_count", rej.BreachCount)

	loc := i18n.FromRequest(r)
	writeErr(w, r, apierr.Invalid("password", loc.TWithData(key, data), loc.TWithData(key+"Hint", data)))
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
