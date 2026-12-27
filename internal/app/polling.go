package app

// polling.go wires the composition root to the polling-targets CRUD use-case
// (ADR-0020, WS-A7). The adapter implements the targets.Repository port over the
// polling-target repository, resolving the database lazily; a nil database yields
// targets.ErrUnavailable so the handler degrades to 503 rather than panicking.

import (
	"context"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/polling/targets"
)

// NewPollingTargets builds the polling-targets CRUD use-case over a lazy database
// accessor and the licence's target limit (0 is unlimited).
func NewPollingTargets(persist func() *Persistence, limit func() int) *targets.Service {
	return targets.NewService(pollingTargetRepo{db: lazyHandle(persist)}, limit)
}

// pollingTargetRepo implements targets.Repository over the polling-target
// repository. A nil database makes every call return targets.ErrUnavailable.
type pollingTargetRepo struct {
	db func() *database.DB
}

func (a pollingTargetRepo) repo() (*database.PollingTargetRepository, error) {
	db := a.db()
	if db == nil {
		return nil, targets.ErrUnavailable
	}
	return db.PollingTargets(), nil
}

func (a pollingTargetRepo) ListAll(ctx context.Context, clientID string) ([]*polling.Target, error) {
	repo, err := a.repo()
	if err != nil {
		return nil, err
	}
	return repo.ListAll(ctx, clientID)
}

func (a pollingTargetRepo) Get(
	ctx context.Context, clientID, id string,
) (*polling.Target, error) {
	repo, err := a.repo()
	if err != nil {
		return nil, err
	}
	return repo.Get(ctx, clientID, id)
}

func (a pollingTargetRepo) Create(ctx context.Context, t *polling.Target) error {
	repo, err := a.repo()
	if err != nil {
		return err
	}
	return repo.Create(ctx, t)
}

func (a pollingTargetRepo) Update(ctx context.Context, clientID string, t *polling.Target) error {
	repo, err := a.repo()
	if err != nil {
		return err
	}
	return repo.Update(ctx, clientID, t)
}

func (a pollingTargetRepo) Delete(ctx context.Context, clientID, id string) error {
	repo, err := a.repo()
	if err != nil {
		return err
	}
	return repo.Delete(ctx, clientID, id)
}

func (a pollingTargetRepo) SetNetwork(
	ctx context.Context, clientID, address, mac string, network polling.Network,
) (bool, error) {
	repo, err := a.repo()
	if err != nil {
		return false, err
	}
	return repo.SetNetwork(ctx, clientID, address, mac, network)
}

func (a pollingTargetRepo) ForgetNetwork(ctx context.Context, clientID, id string) error {
	repo, err := a.repo()
	if err != nil {
		return err
	}
	return repo.ForgetNetwork(ctx, clientID, id)
}
