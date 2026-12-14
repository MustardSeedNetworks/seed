// Package sso decides who an OpenID Connect sign-in admits (ADR-0020,
// ADR-0024, msn-owner-decisions §33). The handler owns the transport: the
// foundation pkg/oidc ceremony, cookies and session issuance. This package
// owns the policy:
//
//   - An identity is (issuer, subject). Email is display only and never
//     matches an account.
//   - A local account an administrator linked to the identity signs in with
//     its own role, whatever the groups say.
//   - Otherwise the user's groups are mapped to a role at every sign-in. A
//     first sign-in with a match creates the account; a sign-in without one
//     is refused, and an account created earlier has its sessions ended.
package sso

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

var (
	// ErrUnavailable means the user store is not wired.
	ErrUnavailable = errors.New("user store not available")
	// ErrNotAdmitted means none of the user's groups maps to a role.
	ErrNotAdmitted = errors.New("no group maps to a role")
	// ErrDisabled means the account exists and an administrator disabled it.
	ErrDisabled = errors.New("account is disabled")
	// ErrIdentityTaken means another account already holds the identity.
	ErrIdentityTaken = errors.New("identity is linked to another account")
	// ErrNotLocal means the account was created at sign-in; only a local
	// account can have an identity linked to it.
	ErrNotLocal = errors.New("only a local account can be linked")
	// ErrIncomplete means the identity lacks an issuer or a subject.
	ErrIncomplete = errors.New("identity needs an issuer and a subject")
)

// AuthProviderOIDC marks an account created at sign-in from the group map.
const AuthProviderOIDC = "oidc"

// Identity is a verified sign-in, as foundation pkg/oidc returns it.
type Identity struct {
	Issuer      string
	Subject     string
	Email       string
	DisplayName string
	Groups      []string
}

// Mapping grants Role to members of Group.
type Mapping struct {
	Group string
	Role  string
}

// Repository is the user store the policy runs against.
type Repository interface {
	Available() bool
	// FindByIdentity returns users.ErrUserNotFound when no account holds it.
	FindByIdentity(ctx context.Context, issuer, subject string) (*users.User, error)
	// CreateOIDCUser returns ErrIdentityTaken if the identity was linked
	// concurrently.
	CreateOIDCUser(ctx context.Context, username, role string, in Identity) (*users.User, error)
	RefreshProfile(ctx context.Context, username, email, displayName string) error
	// UpdateUserRole returns users.ErrLastAdmin rather than demote the last
	// active administrator.
	UpdateUserRole(ctx context.Context, username, role string) error
	IncrementTokenVersion(ctx context.Context, username string) error
	// LinkIdentity returns ErrIdentityTaken when another account holds it and
	// ErrNotLocal when username was created at sign-in.
	LinkIdentity(ctx context.Context, username, issuer, subject string) error
	UnlinkIdentity(ctx context.Context, username string) error
	// EndIssuerSessions ends the sessions of the accounts created under
	// issuer and reports how many there were.
	EndIssuerSessions(ctx context.Context, issuer string) (int64, error)
}

// Service applies the admission policy.
type Service struct {
	repo Repository
}

// NewService returns a Service over repo.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Admit returns the account in may sign in as, creating it or updating its
// role as the mapping says.
func (s *Service) Admit(ctx context.Context, in Identity, mapping []Mapping) (*users.User, error) {
	if !s.repo.Available() {
		return nil, ErrUnavailable
	}
	if in.Issuer == "" || in.Subject == "" {
		return nil, ErrIncomplete
	}
	role := MappedRole(in.Groups, mapping)

	user, err := s.repo.FindByIdentity(ctx, in.Issuer, in.Subject)
	if errors.Is(err, users.ErrUserNotFound) {
		if role == "" {
			return nil, ErrNotAdmitted
		}
		return s.repo.CreateOIDCUser(ctx, Username(in.Issuer, in.Subject), role, in)
	}
	if err != nil {
		return nil, err
	}
	if !user.IsActive {
		return nil, ErrDisabled
	}
	if err = s.repo.RefreshProfile(ctx, user.Username, in.Email, in.DisplayName); err != nil {
		return nil, err
	}
	user.Email, user.DisplayName = in.Email, in.DisplayName

	if user.AuthProvider != AuthProviderOIDC {
		return user, nil
	}
	if role == "" {
		if err = s.repo.IncrementTokenVersion(ctx, user.Username); err != nil {
			return nil, err
		}
		return nil, ErrNotAdmitted
	}
	if role != user.Role {
		if err = s.repo.UpdateUserRole(ctx, user.Username, role); err != nil {
			return nil, err
		}
		user.Role = role
	}
	return user, nil
}

// Link attaches an identity to a local account.
func (s *Service) Link(ctx context.Context, username, issuer, subject string) error {
	if !s.repo.Available() {
		return ErrUnavailable
	}
	if issuer == "" || subject == "" {
		return ErrIncomplete
	}
	return s.repo.LinkIdentity(ctx, username, issuer, subject)
}

// Unlink removes a local account's identity and ends its sessions, which may
// have been started through it.
func (s *Service) Unlink(ctx context.Context, username string) error {
	if !s.repo.Available() {
		return ErrUnavailable
	}
	if err := s.repo.UnlinkIdentity(ctx, username); err != nil {
		return err
	}
	return s.repo.IncrementTokenVersion(ctx, username)
}

// EndSessions makes every account created through issuer sign in again, so a
// change to how that provider admits people applies at once rather than when
// each session ends.
func (s *Service) EndSessions(ctx context.Context, issuer string) (int64, error) {
	if !s.repo.Available() {
		return 0, ErrUnavailable
	}
	return s.repo.EndIssuerSessions(ctx, issuer)
}

// MappedRole is the highest role any of groups maps to, or "" for none.
func MappedRole(groups []string, mapping []Mapping) string {
	best := ""
	for _, m := range mapping {
		if slices.Contains(groups, m.Group) && rank(m.Role) > rank(best) {
			best = m.Role
		}
	}
	return best
}

// rank orders roles by privilege; "" and an unknown role rank below viewer.
func rank(role string) int {
	return slices.Index([]string{roles.Viewer, roles.Operator, roles.Admin}, role)
}

// usernameHashBytes keeps oidc-<hex> inside the 64-character username limit
// while making a collision between two identities out of reach.
const usernameHashBytes = 16

// Username is the account name a sign-in creates: stable for the identity,
// and free of anything the user or the identity provider chose.
func Username(issuer, subject string) string {
	sum := sha256.Sum256([]byte(issuer + "\x00" + subject))
	return "oidc-" + hex.EncodeToString(sum[:usernameHashBytes])
}
