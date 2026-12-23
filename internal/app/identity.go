package app

// identity.go wires the composition root to the identity application
// (use-case) services (ADR-0020, ADR-0024): user management, single sign-on
// admission, and personal-access-token mint/list/revoke. The adapters below
// implement the narrow ports declared in internal/identity/{users,tokens,sso}
// over the concrete collaborators (the database, the token repository, and the
// license manager), so the API handlers depend on use-cases instead of reaching
// the service container directly. Collaborators are resolved through lazy
// accessors on each call so a later-set value (the api test harness) is honored,
// and a nil collaborator degrades the use-case to its ErrUnavailable behavior
// rather than panicking.

import (
	"context"
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// NewIdentityUsers builds the user-management use-case (ADR-0020) over a
// lazy accessor for the database. A nil database makes every method degrade
// to users.ErrUnavailable (the pre-strangle 503 path).
func NewIdentityUsers(persist func() *Persistence) *users.Service {
	return users.NewService(dbUsersAdapter{db: lazyHandle(persist)})
}

// NewIdentityTokens builds the PAT use-case (ADR-0020) over lazy accessors
// for the database (its api_tokens table) and the license manager. A nil
// database degrades every method to tokens.ErrUnavailable; a nil license manager permits minting
// (the pre-strangle dev/test behavior: builds without a license manager).
func NewIdentityTokens(
	persist func() *Persistence,
	mgr func() *license.Manager,
) *tokens.Service {
	return tokens.NewService(
		dbTokensAdapter{repo: lazyRepo(lazyHandle(persist), database.NewAPITokenRepository)},
		licenseTokenGate{mgr: mgr},
	)
}

// NewIdentitySSO builds the single sign-on admission use-case (ADR-0020) over
// a lazy accessor for the database. A nil database degrades to
// sso.ErrUnavailable.
func NewIdentitySSO(persist func() *Persistence) *sso.Service {
	return sso.NewService(dbSSOAdapter{db: lazyHandle(persist)})
}

// NewMFAStore builds the second-factor store the MFA handlers enrol and verify
// through, over lazy accessors for the database and the config, whose
// credential keyring seals TOTP secrets at rest. It reports unavailable while
// no database is wired.
func NewMFAStore(persist func() *Persistence, cfg func() *config.Config) mfa.Store {
	return dbMFAAdapter{db: lazyHandle(persist), cfg: cfg}
}

// ResolveClientID answers which client owns a user, for the PAT seam. It fails
// closed when there is no database: a request that cannot be attributed to a
// tenant is unauthenticated, not a request belonging to the default tenant.
func ResolveClientID(ctx context.Context, persist *Persistence, username string) (string, error) {
	db := persist.handle()
	if db == nil {
		return "", errors.New("client identity unavailable: no database")
	}
	return db.GetClientID(ctx, username)
}

// AuthUserStore is the login-path user store, plus the startup step that
// rebuilds the config file's admin when the users table has none.
type AuthUserStore interface {
	auth.UserStore
	RestoreBootstrapAdmin(ctx context.Context, username, passwordHash string) (bool, error)
}

// NewAuthUserStore builds the auth manager's user store over persist.
func NewAuthUserStore(persist *Persistence) AuthUserStore {
	return database.NewUserStoreAdapter(persist.handle())
}

// ── users adapter ────────────────────────────────────────────────────────────

// dbUsersAdapter implements users.Repository over *database.DB, resolving it
// lazily. Methods beyond Available are only invoked by the use-case once
// Available reports true, so they assume a non-nil database.
type dbUsersAdapter struct {
	db func() *database.DB
}

func (a dbUsersAdapter) Available() bool { return a.db() != nil }

func (a dbUsersAdapter) List(ctx context.Context) ([]*users.User, error) {
	return a.db().ListUsers(ctx)
}

func (a dbUsersAdapter) Create(ctx context.Context, username, hash, role string) (*users.User, error) {
	return a.db().CreateUser(ctx, username, hash, role)
}

func (a dbUsersAdapter) Get(ctx context.Context, username string) (*users.User, error) {
	return a.db().GetUser(ctx, username)
}

func (a dbUsersAdapter) UpdatePassword(ctx context.Context, username, hash string, revokeTokens bool) error {
	return a.db().UpdateUserPassword(ctx, username, hash, revokeTokens)
}

func (a dbUsersAdapter) RecoverPassword(ctx context.Context, username, hash string) error {
	return a.db().RecoverUserPassword(ctx, username, hash)
}

func (a dbUsersAdapter) UpdateRole(ctx context.Context, username, role string) error {
	return a.db().UpdateUserRole(ctx, username, role)
}

func (a dbUsersAdapter) SetActive(ctx context.Context, username string, active bool) error {
	if active {
		return a.db().ReactivateUser(ctx, username)
	}
	return a.db().DeactivateUser(ctx, username)
}

func (a dbUsersAdapter) Delete(ctx context.Context, username string) error {
	return a.db().DeleteUser(ctx, username)
}

func (a dbUsersAdapter) GetDashboard(ctx context.Context, username string) ([]string, bool, error) {
	return a.db().GetUserDashboard(ctx, username)
}

func (a dbUsersAdapter) SetDashboard(ctx context.Context, username string, widgets []string) error {
	return a.db().SetUserDashboard(ctx, username, widgets)
}

// ── tokens adapters ──────────────────────────────────────────────────────────

// dbTokensAdapter implements tokens.Store over *database.APITokenRepository,
// resolving it lazily.
type dbTokensAdapter struct {
	repo func() *database.APITokenRepository
}

func (a dbTokensAdapter) Available() bool { return a.repo() != nil }

func (a dbTokensAdapter) Insert(ctx context.Context, t tokens.Record) error {
	return a.repo().Insert(ctx, t)
}

func (a dbTokensAdapter) ListByOwner(ctx context.Context, owner string) ([]tokens.Record, error) {
	return a.repo().ListByOwner(ctx, owner)
}

func (a dbTokensAdapter) Revoke(ctx context.Context, id, owner string) error {
	return a.repo().Revoke(ctx, id, owner)
}

func (a dbTokensAdapter) FindActiveByHash(ctx context.Context, hash string) (tokens.Record, error) {
	return a.repo().FindActiveByHash(ctx, hash)
}

func (a dbTokensAdapter) TouchLastUsed(ctx context.Context, id string) error {
	return a.repo().TouchLastUsed(ctx, id)
}

// licenseTokenGate implements tokens.LicenseGate over *license.Manager,
// resolving it lazily. A nil manager permits minting — the pre-strangle dev/test
// behavior (builds without a license manager allow the feature so it stays usable).
type licenseTokenGate struct {
	mgr func() *license.Manager
}

func (g licenseTokenGate) AllowsMinting() bool {
	mgr := g.mgr()
	if mgr == nil {
		return true
	}
	return mgr.HasFeature("rest_api")
}

// ── SSO adapter ──────────────────────────────────────────────────────────────

// dbSSOAdapter implements sso.Repository over *database.DB, resolving it
// lazily.
type dbSSOAdapter struct {
	db func() *database.DB
}

func (a dbSSOAdapter) Available() bool { return a.db() != nil }

func (a dbSSOAdapter) FindByIdentity(ctx context.Context, issuer, subject string) (*users.User, error) {
	return a.db().FindByIdentity(ctx, issuer, subject)
}

func (a dbSSOAdapter) CreateOIDCUser(
	ctx context.Context,
	username, role string,
	in sso.Identity,
) (*users.User, error) {
	return a.db().CreateOIDCUser(ctx, username, role, in)
}

func (a dbSSOAdapter) RefreshProfile(ctx context.Context, username, email, displayName string) error {
	return a.db().RefreshProfile(ctx, username, email, displayName)
}

func (a dbSSOAdapter) UpdateUserRole(ctx context.Context, username, role string) error {
	return a.db().UpdateUserRole(ctx, username, role)
}

func (a dbSSOAdapter) IncrementTokenVersion(ctx context.Context, username string) error {
	return a.db().IncrementTokenVersion(ctx, username)
}

func (a dbSSOAdapter) LinkIdentity(ctx context.Context, username, issuer, subject string) error {
	return a.db().LinkIdentity(ctx, username, issuer, subject)
}

func (a dbSSOAdapter) UnlinkIdentity(ctx context.Context, username string) error {
	return a.db().UnlinkIdentity(ctx, username)
}

func (a dbSSOAdapter) EndIssuerSessions(ctx context.Context, issuer string) (int64, error) {
	return a.db().EndIssuerSessions(ctx, issuer)
}

// ── MFA adapter ──────────────────────────────────────────────────────────────

// dbMFAAdapter implements mfa.Store over *database.DB, resolving it lazily.
// The database only ever holds a TOTP secret as keyring ciphertext (ADR-0015).
type dbMFAAdapter struct {
	db  func() *database.DB
	cfg func() *config.Config
}

func (a dbMFAAdapter) Available() bool { return a.db() != nil }

func (a dbMFAAdapter) ClaimAdmin(ctx context.Context, username, hash string) error {
	return a.db().ClaimAdmin(ctx, username, hash)
}

func (a dbMFAAdapter) ResetSignIn(
	ctx context.Context, username string, reset mfa.SignInReset,
) (mfa.Factors, error) {
	return a.db().ResetSignIn(ctx, username, reset)
}

// EnrolTOTP also replaces a stored secret that cannot be opened: nobody can sign
// in with that one.
func (a dbMFAAdapter) EnrolTOTP(ctx context.Context, username, secret string) error {
	keyring, err := a.cfg().CredentialKeyring()
	if err != nil {
		return fmt.Errorf("seal totp secret: %w", err)
	}
	sealed, err := keyring.EncryptValue(secret)
	if err != nil {
		return fmt.Errorf("seal totp secret: %w", err)
	}
	stored, enabled, err := a.db().GetTOTP(ctx, username)
	if err != nil {
		return err
	}
	if enabled {
		if _, openErr := keyring.DecryptValue(stored); openErr != nil {
			return a.db().ReplaceTOTP(ctx, username, stored, sealed)
		}
	}
	return a.db().EnrolTOTP(ctx, username, sealed)
}

func (a dbMFAAdapter) DisableTOTP(ctx context.Context, username string) error {
	return a.db().DisableTOTP(ctx, username)
}

// GetTOTP reports TOTP as on, with an error, when it is on but the secret cannot
// be opened.
func (a dbMFAAdapter) GetTOTP(ctx context.Context, username string) (string, bool, error) {
	sealed, enabled, err := a.db().GetTOTP(ctx, username)
	if err != nil || !enabled {
		return "", false, err
	}
	keyring, err := a.cfg().CredentialKeyring()
	if err != nil {
		return "", true, fmt.Errorf("open totp secret: %w", err)
	}
	secret, err := keyring.DecryptValue(sealed)
	if err != nil {
		return "", true, fmt.Errorf("open totp secret: %w", err)
	}
	return secret, true, nil
}

func (a dbMFAAdapter) AddWebAuthnCredential(
	ctx context.Context, userID int64, cred mfa.WebAuthnCredential,
) (int64, error) {
	return a.db().AddWebAuthnCredential(ctx, userID, cred)
}

func (a dbMFAAdapter) ListWebAuthnCredentials(ctx context.Context, userID int64) ([]mfa.WebAuthnCredential, error) {
	return a.db().ListWebAuthnCredentials(ctx, userID)
}

func (a dbMFAAdapter) WebAuthnCredentialOwner(ctx context.Context, credentialID []byte) (string, error) {
	return a.db().WebAuthnCredentialOwner(ctx, credentialID)
}

func (a dbMFAAdapter) UpdateWebAuthnCredential(ctx context.Context, credentialID, record []byte) error {
	return a.db().UpdateWebAuthnCredential(ctx, credentialID, record)
}

func (a dbMFAAdapter) RenameWebAuthnCredential(
	ctx context.Context, userID int64, credentialID []byte, name string,
) error {
	return a.db().RenameWebAuthnCredential(ctx, userID, credentialID, name)
}

func (a dbMFAAdapter) DeleteWebAuthnCredential(ctx context.Context, userID int64, credentialID []byte) error {
	return a.db().DeleteWebAuthnCredential(ctx, userID, credentialID)
}

// ClearUnsealedTOTPSecrets erases the TOTP secrets that are not keyring
// ciphertext and returns the accounts that used one. It runs once at startup,
// before any sign-in.
func ClearUnsealedTOTPSecrets(ctx context.Context, persist *Persistence) ([]string, error) {
	db := persist.handle()
	if db == nil {
		return nil, nil
	}
	return db.ClearTOTPSecrets(ctx, config.IsEncrypted)
}

// RetireLegacyDefaultPasswords finds users whose stored hash still verifies
// the old default password and resets them to an unusable password, clearing
// their second factors and sessions in the same write. It runs once at startup
// (one Argon2 per user) and returns the usernames it retired.
func RetireLegacyDefaultPasswords(ctx context.Context, persist *Persistence) ([]string, error) {
	db := persist.handle()
	if db == nil {
		return nil, nil
	}
	all, err := db.ListUsers(ctx)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	var retired []string
	for _, u := range all {
		if !auth.IsLegacyDefaultHash(u.PasswordHash) {
			continue
		}
		if err = db.ResetCredentials(ctx, u.Username, auth.SetupModePlaceholder); err != nil {
			return retired, fmt.Errorf("retire %s: %w", u.Username, err)
		}
		retired = append(retired, u.Username)
	}
	return retired, nil
}
