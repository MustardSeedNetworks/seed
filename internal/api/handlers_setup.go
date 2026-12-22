package api

// handlers_setup.go holds the first-run setup endpoints: setup status and
// the operator-initiated creation of the bootstrap admin.

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/roots/pkg/credstore"
	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"
	"github.com/MustardSeedNetworks/roots/pkg/passwordpolicy"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// setupComplete is setupRequired as the callout gate's predicate.
func (s *Server) setupComplete() (bool, error) {
	return !s.setupRequired(), nil
}

// setupRequired reports whether the local admin has not been created yet.
func (s *Server) setupRequired() bool {
	s.config.RLock()
	defer s.config.RUnlock()
	return auth.IsDefaultPasswordHash(s.config.Auth.DefaultPasswordHash)
}

// handleSetupStatus serves setupcode.Status: while setup is pending it makes
// sure a setup code is outstanding, so an expired code is replaced by asking
// again rather than by a restart, and says how to read it on the host. Once
// claimed it is only {"needsSetup":false}. A code that cannot be written is
// setupcode.Unavailable: a status with no step would leave the operator
// nothing to do.
func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	resp := setupcode.Status{NeedsSetup: s.setupRequired()}
	if resp.NeedsSetup {
		issued, err := s.setupCode()
		if err != nil {
			writeErr(w, r, setupcode.Unavailable("seed", err))
			return
		}
		resp = setupcode.PendingStatus(issued)
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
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
// holding it reaches the username rule, the update choice, the password policy
// and the Argon2 hash, so an unauthenticated peer cannot make the daemon hash
// anything. A refused name, update choice or password leaves the code valid.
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
	var req setupcode.CompleteRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeAuth, logger, localizer) {
		return
	}

	err := s.setupCodes.Redeem(r.Context(), req.Code, func(ctx context.Context) error {
		if nameErr := credstore.ValidateUsername(req.Username); nameErr != nil {
			return usernameError{nameErr}
		}
		if updatesErr := req.Updates.Validate(); updatesErr != nil {
			return updatesErr
		}
		// Saved before the claim: until it is saved a missing choice reads as
		// on, and the claim opens the update gate.
		if saveErr := update.SaveSetupChoice(s.updates.dir, req.Updates); saveErr != nil {
			return fmt.Errorf("save the update choice: %w", saveErr)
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
	s.recordAccountAudit(r, "auth.setup.completed", req.Username, nil, true)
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
	case errors.Is(err, setupcode.ErrUpdates):
		writeErr(w, r, apierr.Invalid("updates", "Choose whether Seed checks for updates.", `Send "on" or "off".`))
	case errors.As(err, &rej):
		s.writePasswordRejection(w, r, "setup", rej)
	case isHashBusy(err):
		writeHashBusy(w, r)
	case errors.Is(err, setupcode.ErrExpired):
		logger.WarnContext(r.Context(), "Setup complete attempted with an expired code", "client_ip", clientIP,
			"event", "auth.setup.code_expired")
		writeErr(w, r, apierr.Wrap(err, apierr.Precondition,
			"The setup code has expired; each code lasts 15 minutes.",
			"Reload this page to get a new code, then run the command it shows again to read it.").WithField("code"))
	case errors.Is(err, setupcode.ErrMismatch), errors.Is(err, setupcode.ErrNoCode):
		logger.WarnContext(r.Context(), "Setup complete attempted with an invalid code", "client_ip", clientIP,
			"event", "auth.setup.invalid_token")
		writeErr(w, r, apierr.New(apierr.PermissionDenied, "The setup code does not match.",
			"Run the command this page shows again and copy the code it prints; "+
				"the code changes every time the page issues a new one.").WithField("code"))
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
		s.passkeyGrants.Clear()
		return nil
	default:
		return fmt.Errorf("create admin: %w", err)
	}
}

// checkPassword runs the shared password policy on a password about to be
// stored. A refusal is a *passwordpolicy.Rejection.
func (s *Server) checkPassword(ctx context.Context, username, password string) error {
	result, err := auth.CheckPassword(ctx, password, []string{username}, s.setupComplete)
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
	return s.enforcePasswordOn(w, r, "password", source, username, password)
}

// enforcePasswordOn is enforcePassword with the refusal on field, for a form
// whose new password is not called password.
func (s *Server) enforcePasswordOn(
	w http.ResponseWriter, r *http.Request, field, source, username, password string,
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
	s.writePasswordRejectionOn(w, r, field, source, rej)
	return false
}

// writePasswordRejection writes the 400 for a refused password (invalid input
// on the password field, with how to pick one that passes) and logs why.
func (s *Server) writePasswordRejection(
	w http.ResponseWriter, r *http.Request, source string, rej *passwordpolicy.Rejection,
) {
	s.writePasswordRejectionOn(w, r, "password", source, rej)
}

func (s *Server) writePasswordRejectionOn(
	w http.ResponseWriter, r *http.Request, field, source string, rej *passwordpolicy.Rejection,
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
	writeErr(w, r, apierr.Invalid(field, loc.TWithData(key, data), loc.TWithData(key+"Hint", data)))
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
