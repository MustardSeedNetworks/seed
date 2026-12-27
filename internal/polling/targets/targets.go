// Package targets is the polling-targets CRUD use-case (ADR-0020, WS-A7): the
// /api/v1/polling-targets endpoints' application service over a narrow Repository
// port, so the transport layer depends on a use-case instead of reaching into the
// database directly. The Repository is satisfied by an adapter in the composition
// root over the polling-target repository.
package targets

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

var (
	// ErrNotFound is returned when no polling target matches the id.
	ErrNotFound = errors.New("targets: polling target not found")
	// ErrInvalidAddress is an address that Seed cannot poll.
	ErrInvalidAddress = errors.New("targets: not an IP address or a host name")
	// ErrUnavailable is returned when the store is not wired (handler → 503).
	ErrUnavailable = errors.New("targets: store unavailable")
)

// ValidationError carries a user-input validation message from the repository
// (the handler maps it to 400 with the message verbatim).
type ValidationError struct{ Msg string }

func (e ValidationError) Error() string { return e.Msg }

// LimitError is returned when a create would take a client past the number of
// polling targets its licence allows (the estate_polling boundary, seed#2327).
// The handler maps it to 422 with the upgrade hint.
type LimitError struct{ Limit int }

func (e LimitError) Error() string {
	return fmt.Sprintf("targets: the licence allows %d polling targets", e.Limit)
}

// AddressTakenError is returned when a person has already added a target for the address.
// The handler maps it to 409.
type AddressTakenError struct{ Name string }

func (e AddressTakenError) Error() string {
	return fmt.Sprintf("targets: %q already polls this address", e.Name)
}

// Repository is the persistence surface the use-case needs. It mirrors the
// polling-target repository; the adapter satisfies it over
// database.PollingTargetRepository and surfaces ErrUnavailable when no DB is wired.
type Repository interface {
	ListAll(ctx context.Context, clientID string) ([]*polling.Target, error)
	Get(ctx context.Context, clientID, id string) (*polling.Target, error)
	Create(ctx context.Context, t *polling.Target) error
	Update(ctx context.Context, clientID string, t *polling.Target) error
	Delete(ctx context.Context, clientID, id string) error
	SetNetwork(ctx context.Context, clientID, address, mac string, network polling.Network) (bool, error)
	ForgetNetwork(ctx context.Context, clientID, id string) error
}

// Service is the polling-targets CRUD use-case.
type Service struct {
	repo Repository

	// limit reports how many targets a client may hold, read on every create
	// so an activated or expired licence applies without a restart; 0 is
	// unlimited. It counts one client's targets, which is the whole install
	// below Pro: multi_client is a Pro feature, and Pro is unlimited.
	limit func() int

	// createMu serialises what adds an address. The limit check and the address
	// checks read the list before writing, and are only sound while nothing
	// else is doing the same read.
	createMu sync.Mutex
}

// NewService builds the use-case over its Repository port and licence limit.
func NewService(repo Repository, limit func() int) *Service {
	return &Service{repo: repo, limit: limit}
}

// ListAll returns every polling target owned by clientID, enabled or not.
// There is no "all clients" spelling: the scheduler reads its own seam on the
// repository, and a management caller only ever sees its own tenant.
func (s *Service) ListAll(ctx context.Context, clientID string) ([]*polling.Target, error) {
	return s.repo.ListAll(ctx, clientID)
}

// Get returns one target, mapping the repository's not-found to ErrNotFound.
func (s *Service) Get(ctx context.Context, clientID, id string) (*polling.Target, error) {
	t, err := s.repo.Get(ctx, clientID, id)
	return t, mapNotFound(err)
}

// Create persists a new target, or returns a LimitError when the client
// already holds as many as its licence allows. A repository validation error
// (the "polling_targets:" prefix is the repo's user-input signal) is returned as
// a ValidationError; everything else propagates as-is.
func (s *Service) Create(ctx context.Context, t *polling.Target) error {
	s.createMu.Lock()
	defer s.createMu.Unlock()

	existing, err := s.repo.ListAll(ctx, t.ClientID)
	if err != nil {
		return err
	}
	if limitErr := s.checkLimit(len(existing)); limitErr != nil {
		return limitErr
	}
	if takenErr := checkAddress(existing, t); takenErr != nil {
		return takenErr
	}
	return s.create(ctx, t)
}

// checkAddress refuses a second target of a person for the address of t. Installs from
// before this check may have two, which both stay.
func checkAddress(existing []*polling.Target, t *polling.Target) error {
	for _, other := range existing {
		if other.ID != t.ID && !other.Found && other.IPAddress == t.IPAddress {
			return AddressTakenError{Name: other.Name}
		}
	}
	return nil
}

// checkLimit refuses a create when held targets already fill the licence.
func (s *Service) checkLimit(held int) error {
	if limit := s.limit(); limit > 0 && held >= limit {
		return LimitError{Limit: limit}
	}
	return nil
}

func (s *Service) create(ctx context.Context, t *polling.Target) error {
	if !validation.IsValidTargetHost(t.IPAddress) {
		return ErrInvalidAddress
	}
	err := s.repo.Create(ctx, t)
	if err != nil && strings.HasPrefix(err.Error(), "polling_targets:") {
		return ValidationError{Msg: err.Error()}
	}
	return err
}

// Update applies a full update and returns the freshly-read row so the caller
// sees the refreshed audit columns; on a re-read miss it returns the written
// value. Maps the repository's not-found to ErrNotFound. With another address
// the target becomes a person's own, so it is checked as in Create.
func (s *Service) Update(
	ctx context.Context, clientID string, t *polling.Target,
) (*polling.Target, error) {
	if !validation.IsValidTargetHost(t.IPAddress) {
		return nil, ErrInvalidAddress
	}
	s.createMu.Lock()
	defer s.createMu.Unlock()

	before, err := s.repo.Get(ctx, clientID, t.ID)
	if err != nil {
		return nil, mapNotFound(err)
	}
	if before.IPAddress != t.IPAddress {
		existing, listErr := s.repo.ListAll(ctx, clientID)
		if listErr != nil {
			return nil, listErr
		}
		if takenErr := checkAddress(existing, t); takenErr != nil {
			return nil, takenErr
		}
	}
	if err = mapNotFound(s.repo.Update(ctx, clientID, t)); err != nil {
		return nil, err
	}
	if current, getErr := s.repo.Get(ctx, clientID, t.ID); getErr == nil && current != nil {
		return current, nil
	}
	return t, nil
}

// Heard is a device that a scan heard, and its MAC address.
type Heard struct{ Address, MAC string }

// Promoted is what a scan changed: the targets it added, and how many from before targets
// had a network or whose router is a new one got this one.
type Promoted struct {
	Created   []*polling.Target
	Settled   int
	PastLimit int // how many addresses have no target because of the licence limit
}

// CreateMissing persists each candidate that a scan of network found and that has no
// target there yet, and returns what it changed. Candidates past the licence limit
// are not created, and the returned error carries the LimitError. A target from before
// targets had a network, or from before the network got another router, takes this one if
// its device is among heard.
//
// It exists because discovery promotes the devices a sweep found answering
// SNMP (seed#2692), and a sweep runs again every minute: the operation the
// promoter needs is "add what is not there", not "create". The read and the
// writes are taken under one lock, so that two sweeps do not both add a device.
//
// An address that already has a target of this network or one that a person
// added is left exactly as it is, enabled or not: disabling a target is how an
// operator says "do not poll this", and a promoter that re-enabled it would
// overrule them once a minute.
func (s *Service) CreateMissing(
	ctx context.Context, clientID string, network polling.Network, heard []Heard, candidates []*polling.Target,
) (Promoted, error) {
	s.createMu.Lock()
	defer s.createMu.Unlock()

	var promoted Promoted
	existing, settled, err := s.settle(ctx, clientID, network, heard)
	promoted.Settled = settled
	if err != nil {
		return promoted, err
	}

	var failed error
	pastLimit := map[string]bool{}
	for _, candidate := range candidates {
		if candidate == nil || covered(existing, candidate.IPAddress, network) {
			continue
		}
		if limitErr := s.checkLimit(len(existing)); limitErr != nil {
			if len(pastLimit) == 0 {
				failed = errors.Join(failed, limitErr)
			}
			pastLimit[candidate.IPAddress] = true
			promoted.PastLimit = len(pastLimit)
			continue
		}
		candidate.Found, candidate.Network, candidate.DeviceMAC = true, network, ""
		if i := slices.IndexFunc(heard, func(h Heard) bool { return h.Address == candidate.IPAddress }); i >= 0 {
			candidate.DeviceMAC = heard[i].MAC
		}
		if createErr := s.create(ctx, candidate); createErr != nil {
			// One unusable candidate must not cost the rest their
			// targets; the caller reports what could not be written.
			failed = errors.Join(failed, createErr)
			continue
		}
		existing = append(existing, candidate)
		promoted.Created = append(promoted.Created, candidate)
	}
	return promoted, failed
}

// settle gives the targets of the devices heard this network where they lack it, and returns
// all targets of the client and how many it was.
func (s *Service) settle(
	ctx context.Context, clientID string, network polling.Network, heard []Heard,
) ([]*polling.Target, int, error) {
	existing, err := s.repo.ListAll(ctx, clientID)
	if err != nil {
		return nil, 0, err
	}
	settled := 0
	for _, device := range heard {
		if !slices.ContainsFunc(existing, func(t *polling.Target) bool {
			return t.IPAddress == device.Address && t.Found && (t.Network == (polling.Network{}) ||
				t.DeviceMAC == device.MAC && t.Network.Prefix == network.Prefix && t.Network != network)
		}) {
			continue
		}
		took, setErr := s.repo.SetNetwork(ctx, clientID, device.Address, device.MAC, network)
		if setErr != nil {
			return nil, settled, setErr
		}
		if took {
			settled++
		}
	}
	if settled > 0 {
		existing, err = s.repo.ListAll(ctx, clientID)
	}
	return existing, settled, err
}

// covered reports whether one of existing polls address on network.
func covered(existing []*polling.Target, address string, network polling.Network) bool {
	return slices.ContainsFunc(existing, func(t *polling.Target) bool {
		return t.IPAddress == address && (!t.Found || t.Network == network)
	})
}

// AskEverywhere makes a target that a scan added a person's own, which is polled on every
// network. It is refused if a person's own has the address already.
func (s *Service) AskEverywhere(ctx context.Context, clientID, id string) (*polling.Target, error) {
	s.createMu.Lock()
	defer s.createMu.Unlock()

	target, err := s.repo.Get(ctx, clientID, id)
	if err != nil {
		return nil, mapNotFound(err)
	}
	existing, err := s.repo.ListAll(ctx, clientID)
	if err != nil {
		return nil, err
	}
	if takenErr := checkAddress(existing, target); takenErr != nil {
		return nil, takenErr
	}
	if err = s.repo.ForgetNetwork(ctx, clientID, id); err != nil {
		return nil, mapNotFound(err)
	}
	target, err = s.repo.Get(ctx, clientID, id)
	return target, mapNotFound(err)
}

// Delete removes a target, mapping the repository's not-found to ErrNotFound.
func (s *Service) Delete(ctx context.Context, clientID, id string) error {
	return mapNotFound(s.repo.Delete(ctx, clientID, id))
}

// mapNotFound normalizes the repository's not-found sentinel to ErrNotFound,
// leaving other errors (including ErrUnavailable from the adapter) untouched.
func mapNotFound(err error) error {
	if errors.Is(err, polling.ErrTargetNotFound) {
		return ErrNotFound
	}
	return err
}
