// Package tokens holds the personal-access-token application (use-case) layer
// (ADR-0020, ADR-0024). It owns the PAT mint/list/revoke orchestration that
// previously lived in the api.Server identity handlers, behind narrow
// consumer-defined Store and LicenseGate ports. Handlers keep transport
// concerns: request decode, token-material generation, scope/authorization
// checks, response shaping, and error-to-status mapping.
//
// Per ADR-0024: the per-token scope cap (scope ≤ ownerRole) is an
// authorization decision resolved at the edge (callerRole) and validated in
// the handler — the use-case never performs authorization. Service.Mint only
// enforces the license gate (ErrMintingNotAllowed) and the store seam
// (ErrUnavailable). [sql.ErrNoRows] from Revoke passes through verbatim so the
// handler maps it to 404.
//
// Record is the token entity. It lives here rather than in internal/database
// (ADR-0024 amendment, seed#2750): the database imports this package and
// returns Record, so the PAT authentication seam in internal/api reaches the
// store through Service.Resolve without importing the database.
package tokens

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Record is the persisted form of a personal-access token. The plaintext
// token is never stored — only the SHA-256 hex digest in TokenHash. Prefix is
// the first 12 chars of the plaintext, kept so the UI can identify a token
// without revealing it.
type Record struct {
	ID            string
	OwnerUsername string
	Name          string
	TokenHash     string
	Prefix        string
	CreatedAt     time.Time
	LastUsedAt    time.Time
	RevokedAt     time.Time
	// Scope caps the effective role of requests made with this token.
	// Empty means inherit the owner's role (the default for tokens minted
	// before #1255). When set, the effective role is min(owner.role,
	// scope) at auth time so a less-privileged automation token can be
	// minted from an admin owner.
	Scope string
}

// Sentinel errors, mapped by handlers to the pre-strangle HTTP responses.
var (
	// ErrUnavailable signals the token store is not wired (handlers map it
	// to 503, the pre-strangle degraded behavior).
	ErrUnavailable = errors.New("token store not available")

	// ErrMintingNotAllowed signals the active license does not permit PAT
	// minting (handlers map it to a 422 licence refusal).
	ErrMintingNotAllowed = errors.New("API token minting requires the Pro tier")

	// ErrSessionEnded signals the session that asked for the token is no
	// longer in force (handlers map it to 401).
	ErrSessionEnded = errors.New("the session that asked for the API token has ended")
)

// Store is the token-storage surface the use-case drives, defined at the
// consumer (ADR-0020) and satisfied by an adapter over *database.APITokenRepository
// in internal/app. Available reports whether a store is wired.
type Store interface {
	Available() bool
	Insert(ctx context.Context, t Record) error
	// InsertForSession stores t only while its owner's session epoch is still
	// epoch, and otherwise returns ErrSessionEnded.
	InsertForSession(ctx context.Context, t Record, epoch uint64) error
	ListByOwner(ctx context.Context, owner string) ([]Record, error)
	Revoke(ctx context.Context, id, owner string) error
	FindActiveByHash(ctx context.Context, hash string) (Record, error)
	TouchLastUsed(ctx context.Context, id string) error
}

// LicenseGate is the license-feature surface the use-case drives. AllowsMinting
// reports whether the active license tier permits PAT minting.
type LicenseGate interface {
	AllowsMinting() bool
}

// Service is the personal-access-token use-case.
type Service struct {
	store Store
	gate  LicenseGate
}

// NewService builds the use-case over its narrow store and license-gate
// dependencies.
func NewService(store Store, gate LicenseGate) *Service {
	return &Service{store: store, gate: gate}
}

// MintingAllowed reports whether the active license permits minting, so a
// caller can refuse before spending anything on a mint that would fail.
func (s *Service) MintingAllowed() bool { return s.gate.AllowsMinting() }

// Mint persists a pre-built token record for an operator on the host, where no
// session is involved. The caller is responsible for
// token-material generation (id/secret/hash/prefix) and scope/authorization
// checks before calling Mint. Mint enforces the license gate and the store
// seam only. Returns ErrMintingNotAllowed when the license does not permit
// minting; ErrUnavailable when the store is not wired.
func (s *Service) Mint(ctx context.Context, rec Record) error {
	if err := s.mintable(); err != nil {
		return err
	}
	return s.store.Insert(ctx, rec)
}

// MintForSession is Mint for a request from a browser session. epoch is that
// session's; when the owner's has moved on, nothing is stored and it returns
// ErrSessionEnded.
func (s *Service) MintForSession(ctx context.Context, rec Record, epoch uint64) error {
	if err := s.mintable(); err != nil {
		return err
	}
	return s.store.InsertForSession(ctx, rec, epoch)
}

func (s *Service) mintable() error {
	if !s.gate.AllowsMinting() {
		return ErrMintingNotAllowed
	}
	if !s.store.Available() {
		return ErrUnavailable
	}
	return nil
}

// List returns the active tokens owned by the given user. Returns an empty
// slice (not ErrUnavailable) when the store is not wired — the pre-strangle
// list handler returned an empty array when repo was nil.
func (s *Service) List(ctx context.Context, owner string) ([]Record, error) {
	if !s.store.Available() {
		return []Record{}, nil
	}
	return s.store.ListByOwner(ctx, owner)
}

// Revoke removes the token identified by (id, owner). Returns ErrUnavailable
// when the store is not wired; [sql.ErrNoRows] passes through verbatim so the
// handler can map it to 404.
func (s *Service) Revoke(ctx context.Context, id, owner string) error {
	if !s.store.Available() {
		return ErrUnavailable
	}
	err := s.store.Revoke(ctx, id, owner)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return err
}

// Resolve returns the active token whose hash matches and stamps it as used,
// for the PAT authentication seam. ok is false when no store is wired or no
// active token matches. A failed stamp is logged and does not refuse the token.
func (s *Service) Resolve(ctx context.Context, hash string) (Record, bool) {
	if !s.store.Available() {
		return Record{}, false
	}
	rec, err := s.store.FindActiveByHash(ctx, hash)
	if err != nil {
		return Record{}, false
	}
	if touchErr := s.store.TouchLastUsed(ctx, rec.ID); touchErr != nil {
		logging.GetLogger().WarnContext(ctx, "failed to update api token last_used_at",
			"token_id", rec.ID, "error", touchErr)
	}
	return rec, true
}
