// Package auth verifies passwords and admits requests that carry a session.
//
// auth.go carries the Manager itself and credential verification, the HTTP
// session middleware lives in middleware.go, and password generation in
// password_generate.go. Sessions themselves are roots pkg/session's.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"sync"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ErrInvalidCredentials is returned when username/password is incorrect.
var ErrInvalidCredentials = errors.New("invalid credentials")

// ErrStoreUnreadable is returned when the user store could not answer whether
// the account is locked or what its password is. The password was not checked,
// so callers refuse the request without counting a wrong password.
var ErrStoreUnreadable = errors.New("user store could not be read")

// SetupModePlaceholder is a placeholder hash used during initial setup.
// This allows the server to start and show the wizard before a real password is set.
// It is not a valid password record and will fail any authentication attempt.
const SetupModePlaceholder = "$setup$pending$"

// UserStore provides user lookup and management operations.
// Implementations can use database, config file, or other storage backends.
type UserStore interface {
	// GetPasswordHash returns the password hash for a user, or
	// users.ErrUserNotFound or users.ErrUserInactive when there is none to
	// check. Any other error means the store could not be read.
	GetPasswordHash(ctx context.Context, username string) (string, error)
	// GetTokenVersion returns the current token version for a user.
	GetTokenVersion(ctx context.Context, username string) (int, error)
	// GetClientID returns the id of the client that owns a user.
	GetClientID(ctx context.Context, username string) (string, error)
	// RecordLoginSuccess records a successful login.
	RecordLoginSuccess(ctx context.Context, username string) error
	// RecordLoginFailure records a failed login attempt. An error means the
	// attempt was not saved; it still counts toward the lock IsLocked reports.
	RecordLoginFailure(ctx context.Context, username string) error
	// IsLocked checks if a user account is locked.
	IsLocked(ctx context.Context, username string) (bool, error)
}

// Manager handles authentication operations.
type Manager struct {
	mu           sync.RWMutex // Protects passwordHash and username (fixes #520)
	passwordHash string
	username     string
	userStore    UserStore // Optional database-backed user store
}

// NewManager creates a new authentication manager.
func NewManager(username, passwordHash string) *Manager {
	return &Manager{passwordHash: passwordHash, username: username}
}

// SetUserStore sets the database-backed user store for authentication.
// When set, the manager will use the database for user lookups instead of in-memory.
func (m *Manager) SetUserStore(store UserStore) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.userStore = store
	logging.GetLogger().Info("UserStore set for authentication", "hasStore", store != nil)
}

// HasUserStore reports whether a user store is wired.
func (m *Manager) HasUserStore() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.userStore != nil
}

// Epoch is the session epoch of account: its stored token version, which every
// password change, factor change, deactivation and role change moves. It
// returns 0, which no session matches, when the account does not exist, the
// store cannot be read, or no store is wired.
func (m *Manager) Epoch(account string) uint64 {
	m.mu.RLock()
	userStore := m.userStore
	m.mu.RUnlock()
	if userStore == nil {
		return 0
	}
	version, err := userStore.GetTokenVersion(context.Background(), account)
	if err != nil || version <= 0 {
		return 0
	}
	return uint64(version)
}

// VerifyPasswordOnly checks the username/password pair without starting
// a session. It is the first half of a two-factor login flow: callers
// check this, then probe TOTP enrolment, then either begin a second
// factor or start the session.
//
// Success records a login success on the UserStore; failure records a
// login failure. Wave 3 (#85).
func (m *Manager) VerifyPasswordOnly(ctx context.Context, username, password string) error {
	return m.verifyPassword(ctx, username, password, true)
}

// VerifyStepUpPassword re-checks a signed-in user's password before an action
// that changes the host (roots pkg/stepup). A wrong password counts
// toward that user's lock exactly as a failed sign-in does; a right one does
// not clear the count, because a step-up is not a completed sign-in and
// clearing it would let step-ups forgive concurrent wrong guesses at the
// sign-in page.
func (m *Manager) VerifyStepUpPassword(ctx context.Context, username, password string) error {
	return m.verifyPassword(ctx, username, password, false)
}

// verifyPassword is the password check behind sign-in and step-up.
// recordSuccess clears the user's failure count on a match.
func (m *Manager) verifyPassword(ctx context.Context, username, password string, recordSuccess bool) error {
	m.mu.RLock()
	storedUsername := m.username
	storedPasswordHash := m.passwordHash
	userStore := m.userStore
	m.mu.RUnlock()

	if userStore != nil {
		return m.verifyPasswordWithStore(ctx, userStore, username, password, recordSuccess)
	}

	usernameMatch := subtle.ConstantTimeCompare(
		[]byte(username), []byte(storedUsername),
	) == 1
	passwordMatch, verifyErr := fndpw.Verify(storedPasswordHash, password)
	if verifyErr != nil || !usernameMatch || !passwordMatch {
		return ErrInvalidCredentials
	}
	return nil
}

// verifyPasswordWithStore is the UserStore-backed branch of
// verifyPassword. Kept separate so the function-length limits stay
// happy and the in-memory branch remains a single straight line.
func (m *Manager) verifyPasswordWithStore(
	ctx context.Context, userStore UserStore, username, password string, recordSuccess bool,
) error {
	locked, err := userStore.IsLocked(ctx, username)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrStoreUnreadable, err)
	}
	if locked {
		return ErrInvalidCredentials
	}

	dbHash, err := userStore.GetPasswordHash(ctx, username)
	if err != nil && !errors.Is(err, users.ErrUserNotFound) && !errors.Is(err, users.ErrUserInactive) {
		return fmt.Errorf("%w: %w", ErrStoreUnreadable, err)
	}
	if err != nil {
		recordFailure(ctx, userStore, username, false)
		return ErrInvalidCredentials
	}
	matched, verifyErr := fndpw.Verify(dbHash, password)
	if verifyErr != nil || !matched {
		recordFailure(ctx, userStore, username, true)
		return ErrInvalidCredentials
	}
	if !recordSuccess {
		return nil
	}
	if successErr := userStore.RecordLoginSuccess(ctx, username); successErr != nil {
		logging.GetLogger().WarnContext(ctx,
			"Failed to record login success", "username", username, "error", successErr)
	}
	return nil
}

// recordFailure counts a wrong password toward the account's lock. The caller
// hanging up must not stop that, so the write outlives the request. When it
// fails the store counts the attempt in memory instead (see
// UserStore.RecordLoginFailure); the refusal stays the ordinary one, because
// only a real account has a write that can fail and a different answer would
// say which names exist. known allows the name in the log.
func recordFailure(ctx context.Context, userStore UserStore, username string, known bool) {
	ctx = context.WithoutCancel(ctx)
	err := userStore.RecordLoginFailure(ctx, username)
	if err == nil {
		return
	}
	logger := logging.GetLogger()
	if known {
		logger = logger.With("username", username)
	}
	logger.ErrorContext(ctx, "A failed sign-in could not be saved; it counts toward the lock until Seed restarts",
		"event", "auth.failure_not_saved", "error", err)
}

// SetPasswordHash replaces the in-memory hash, the credential when no user
// store is wired. It does not write the user store: the caller already made
// that write and handled its error.
func (m *Manager) SetPasswordHash(hash string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.passwordHash = hash
}

// SetCredentials is SetPasswordHash for first-run setup, where the operator
// also chose the admin's name.
func (m *Manager) SetCredentials(username, hash string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.username = username
	m.passwordHash = hash
}

// IsDefaultPasswordHash reports whether hash marks an unclaimed install: empty
// or the setup placeholder. It does no hashing, so the unauthenticated
// setup-status and SSO paths that ask it cost nothing.
func IsDefaultPasswordHash(hash string) bool {
	return hash == "" || hash == SetupModePlaceholder
}

// legacyDefaultPassword is the password early releases shipped as the admin
// default. No install may keep it as a live credential.
const legacyDefaultPassword = "seed"

// IsLegacyDefaultHash reports whether hash verifies the old default password.
// It runs Argon2, so it is called once per stored hash at startup, never on a
// request path.
func IsLegacyDefaultHash(hash string) bool {
	matched, err := fndpw.Verify(hash, legacyDefaultPassword)
	return err == nil && matched
}
