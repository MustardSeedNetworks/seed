// Package users holds the user-management application (use-case) layer
// (ADR-0020, ADR-0024). It owns the user-CRUD orchestration that previously
// lived in the api.Server identity handlers — listing, creating, getting,
// updating passwords, updating roles, deactivating, and deleting users —
// behind a narrow consumer-defined Repository port over the concrete database.
// Handlers keep transport concerns: request decode, authorization, response
// shaping, and error-to-status mapping. The adapter satisfying the port lives
// in the composition root (internal/app) and resolves the database lazily, so a
// nil database degrades every method to ErrUnavailable (the pre-strangle 503)
// rather than panicking.
//
// The package also owns the user entity and its domain sentinels (ErrUserExists,
// ErrUserNotFound, ErrLastAdmin): the database returns them and the use-case
// passes them through verbatim, so handlers map them to 409/404 without
// importing the database (seed#2750).
package users

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// User is a local or SSO account as the user store holds it.
type User struct {
	ID             int64
	Username       string
	PasswordHash   string
	Role           string
	IsActive       bool
	LastLogin      *time.Time
	FailedAttempts int
	LockedUntil    *time.Time
	TokenVersion   int
	AuthProvider   string // 'local' (password, maybe a linked identity) | 'oidc' (created at sign-in)
	OIDCIssuer     string // issuer of the sign-in identity; empty when none is linked
	ExternalID     string // the identity's 'sub' claim; set exactly when OIDCIssuer is
	Email          string // display only; never used to match an identity
	DisplayName    string // optional human name returned by the IdP
	ClientID       string // owning tenant; the session's client claim is minted from this
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Sentinel errors, mapped by handlers to the pre-strangle HTTP responses.
var (
	// ErrUnavailable signals the user store is not wired (handlers map it to
	// 503, the pre-strangle degraded behavior).
	ErrUnavailable = errors.New("user store not available")
)

// Domain sentinels the user store returns; the use-case passes them through.
var (
	ErrUserNotFound = errors.New("user not found")
	ErrUserExists   = errors.New("user already exists")
	// ErrUserInactive means the account is deactivated: it has no password to
	// check and no session epoch, so it signs in by no path.
	ErrUserInactive = errors.New("user is deactivated")
	// ErrSessionEnded means the session a change was asked for from is no
	// longer in force, or its user's role has changed (see [WithCaller]), so
	// nothing was written.
	ErrSessionEnded = errors.New("the session that asked for the change has ended")
	ErrInvalidRole  = errors.New("invalid role")
	ErrLastAdmin    = errors.New("cannot demote, deactivate or delete the last active admin")
	// ErrInvalidDashboard wraps the reason a dashboard layout was refused.
	ErrInvalidDashboard = errors.New("invalid dashboard layout")
)

// MaxDashboardWidgets bounds a saved layout. The UI catalog is far smaller;
// the bound only stops a client from storing an unbounded list.
const MaxDashboardWidgets = 32

// dashboardWidgetID is the shape of a widget id. The catalog itself is the
// UI's: the store keeps ids, and the dashboard skips one it no longer knows.
var dashboardWidgetID = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,31}$`)

// ValidateDashboard checks a layout's shape: at most MaxDashboardWidgets ids,
// each well formed and none repeated. Order is the layout, so it is kept.
// A reason names widgets by position, never by id: it reaches the error log,
// and the caller already holds the layout it sent.
func ValidateDashboard(widgets []string) error {
	if len(widgets) > MaxDashboardWidgets {
		return fmt.Errorf("%w: %d widgets, at most %d", ErrInvalidDashboard, len(widgets), MaxDashboardWidgets)
	}
	seen := make(map[string]int, len(widgets))
	for i, id := range widgets {
		if !dashboardWidgetID.MatchString(id) {
			return fmt.Errorf("%w: widget %d is not a widget name", ErrInvalidDashboard, i+1)
		}
		if first, ok := seen[id]; ok {
			return fmt.Errorf("%w: widget %d repeats widget %d", ErrInvalidDashboard, i+1, first)
		}
		seen[id] = i + 1
	}
	return nil
}

// Change is what an administrator changes about an account. The zero value of
// each field leaves that part as it is.
type Change struct {
	PasswordHash string
	// RemoveFactors removes the authenticator app and every passkey.
	RemoveFactors bool
	// RevokeTokens revokes the API tokens. An administrator's reset sets it,
	// since it may be taking the account back from the person who made them.
	// Deactivating revokes them whatever it says.
	RevokeTokens bool
	Role         string
	Active       *bool
}

// EndsSessions reports whether the change signs the user out everywhere.
func (c Change) EndsSessions() bool {
	return c.PasswordHash != "" || c.RemoveFactors || c.Deactivates()
}

// Deactivates reports whether the change deactivates the account.
func (c Change) Deactivates() bool { return c.Active != nil && !*c.Active }

// EndsAdministration reports whether an active administrator is no longer one
// after the change.
func (c Change) EndsAdministration() bool {
	return c.Deactivates() || (c.Role != "" && c.Role != roles.Admin)
}

// PasswordWriter sets a user's password hash; both writes end the user's
// sessions.
type PasswordWriter interface {
	// UpdatePassword keeps the user's API tokens unless revokeTokens is set.
	UpdatePassword(ctx context.Context, username, hash string, revokeTokens bool) error
	// RecoverPassword also clears a failed-login lock and revokes the user's
	// API tokens, for a completed passkey recovery only: whoever recovers an
	// account may be taking it back from the person who made them.
	RecoverPassword(ctx context.Context, username, hash string) error
}

// Repository is the user-store surface the use-case drives, defined at the
// consumer (ADR-0020) and satisfied by an adapter over *database.DB in
// internal/app. Available reports whether a user store is wired (resolved per
// call so the use-case can degrade gracefully); the remaining methods are only
// invoked once availability is confirmed.
type Repository interface {
	Available() bool
	List(ctx context.Context) ([]*User, error)
	Create(ctx context.Context, username, hash, role string) (*User, error)
	Get(ctx context.Context, username string) (*User, error)
	PasswordWriter
	// Change makes every part of change or none, and returns the factors it
	// removed. It refuses with ErrLastAdmin to demote or deactivate the last
	// active administrator.
	Change(ctx context.Context, username string, change Change) (mfa.Factors, error)
	Delete(ctx context.Context, username string) error
	// GetDashboard returns the user's saved widget ids and whether they have
	// ever saved a layout.
	GetDashboard(ctx context.Context, username string) ([]string, bool, error)
	SetDashboard(ctx context.Context, username string, widgets []string) error
}

// Service is the user-management use-case.
type Service struct {
	repo Repository
}

// NewService builds the use-case over its narrow repository dependency.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// List returns all users. Returns ErrUnavailable when the store is not wired.
func (s *Service) List(ctx context.Context) ([]*User, error) {
	if !s.repo.Available() {
		return nil, ErrUnavailable
	}
	return s.repo.List(ctx)
}

// Create inserts a new user. Returns ErrUnavailable when the store is not
// wired; domain errors (ErrUserExists) pass through verbatim.
func (s *Service) Create(ctx context.Context, username, hash, role string) (*User, error) {
	if !s.repo.Available() {
		return nil, ErrUnavailable
	}
	return s.repo.Create(ctx, username, hash, role)
}

// Get returns a user by username. Returns ErrUnavailable when the store is not
// wired; ErrUserNotFound passes through verbatim.
func (s *Service) Get(ctx context.Context, username string) (*User, error) {
	if !s.repo.Available() {
		return nil, ErrUnavailable
	}
	return s.repo.Get(ctx, username)
}

// UpdatePassword persists a new password hash for the given user, and revokes
// their API tokens in the same write when revokeTokens is set. Returns
// ErrUnavailable when the store is not wired; domain errors pass through.
func (s *Service) UpdatePassword(ctx context.Context, username, hash string, revokeTokens bool) error {
	if !s.repo.Available() {
		return ErrUnavailable
	}
	return s.repo.UpdatePassword(ctx, username, hash, revokeTokens)
}

// RecoverPassword persists the password a completed passkey recovery set,
// clears the account's failed-login lock and revokes its API tokens. Returns ErrUnavailable when the
// store is not wired.
func (s *Service) RecoverPassword(ctx context.Context, username, hash string) error {
	if !s.repo.Available() {
		return ErrUnavailable
	}
	return s.repo.RecoverPassword(ctx, username, hash)
}

// Change makes every part of change or none, and returns the factors it
// removed. Returns ErrUnavailable when the store is not wired; ErrUserNotFound,
// ErrInvalidRole and ErrLastAdmin pass through.
func (s *Service) Change(ctx context.Context, username string, change Change) (mfa.Factors, error) {
	if !s.repo.Available() {
		return mfa.Factors{}, ErrUnavailable
	}
	return s.repo.Change(ctx, username, change)
}

// Delete removes the user. Returns ErrUnavailable when the store is not wired;
// ErrUserNotFound and ErrLastAdmin pass through verbatim.
func (s *Service) Delete(ctx context.Context, username string) error {
	if !s.repo.Available() {
		return ErrUnavailable
	}
	return s.repo.Delete(ctx, username)
}

// GetDashboard returns the user's own dashboard layout and whether they have
// ever saved one, so the UI can tell "no layout yet" (show the default) from
// "saved an empty dashboard". Returns ErrUnavailable when the
// store is not wired; ErrUserNotFound passes through.
func (s *Service) GetDashboard(ctx context.Context, username string) ([]string, bool, error) {
	if !s.repo.Available() {
		return nil, false, ErrUnavailable
	}
	return s.repo.GetDashboard(ctx, username)
}

// SetDashboard replaces the user's dashboard layout after ValidateDashboard.
// Returns ErrUnavailable when the store is not wired, a wrapped
// ErrInvalidDashboard for a malformed layout, and ErrUserNotFound verbatim.
func (s *Service) SetDashboard(ctx context.Context, username string, widgets []string) error {
	if err := ValidateDashboard(widgets); err != nil {
		return err
	}
	if !s.repo.Available() {
		return ErrUnavailable
	}
	return s.repo.SetDashboard(ctx, username, widgets)
}
