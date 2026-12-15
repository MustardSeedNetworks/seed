package app

// scrape.go wires the composition root to the Prometheus export use-case
// (ADR-0020). The adapter implements scrape.Repository over the probe and
// alert repositories, resolving the database lazily; a nil database yields
// scrape.ErrUnavailable, which the export reports as a failed source.

import (
	"context"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/scrape"
)

// NewScrape builds the Prometheus export use-case over a lazy database accessor.
func NewScrape(persist func() *Persistence) *scrape.Service {
	return scrape.NewService(scrapeRepo{db: lazyHandle(persist)})
}

type scrapeRepo struct {
	db func() *database.DB
}

func (a scrapeRepo) ProbeStatuses(ctx context.Context, clientID string) ([]scrape.ProbeStatus, error) {
	db := a.db()
	if db == nil {
		return nil, scrape.ErrUnavailable
	}
	return db.Probes().ProbeStatuses(ctx, clientID)
}

func (a scrapeRepo) OpenAlertCounts(ctx context.Context) ([]scrape.AlertCount, error) {
	db := a.db()
	if db == nil {
		return nil, scrape.ErrUnavailable
	}
	return db.Alerts().OpenAlertCounts(ctx)
}
