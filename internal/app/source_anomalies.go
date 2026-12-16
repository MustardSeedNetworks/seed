package app

// source_anomalies.go wires the read side of a device anomaly source: one
// source's slice of the unified anomaly store (ADR-0021), with the
// catalog-static fields re-derived from the shared engine (ADR-0029), as the
// health and Wi-Fi readers do for their sources.

import (
	"context"
	"errors"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

// ErrAnomalyStoreUnavailable is returned when the database is not open.
var ErrAnomalyStoreUnavailable = errors.New("anomaly store unavailable")

// SourceAnomalies reads the active anomalies one source raised.
type SourceAnomalies struct {
	source anomaly.Source
	store  func() *database.AnomalyRepository
	engine func() *anomaly.Engine
}

// NewSourceAnomalies builds the reader of source over lazy accessors for the
// database and the shared engine.
func NewSourceAnomalies(
	source anomaly.Source, persist func() *Persistence, anomalyEngine func() *anomaly.Engine,
) SourceAnomalies {
	return SourceAnomalies{
		source: source,
		store:  lazyRepo(lazyHandle(persist), (*database.DB).Anomalies),
		engine: anomalyEngine,
	}
}

// Active returns the source's unresolved anomalies, most urgent first.
func (a SourceAnomalies) Active(ctx context.Context) ([]anomaly.Anomaly, error) {
	store := a.store()
	if store == nil {
		return nil, ErrAnomalyStoreUnavailable
	}
	list, err := store.ActiveBySource(ctx, a.source)
	if err != nil {
		return nil, err
	}
	return enrichAnomalies(a.engine(), list), nil
}
