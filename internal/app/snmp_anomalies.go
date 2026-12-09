package app

// snmp_anomalies.go wires the read side of the SNMP anomaly source: the
// source=snmp slice of the unified anomaly store (ADR-0021), with the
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

// SNMPAnomalies reads the active anomalies the SNMP poller's rules raised.
type SNMPAnomalies struct {
	store  func() *database.AnomalyRepository
	engine func() *anomaly.Engine
}

// NewSNMPAnomalies builds the reader over lazy accessors for the database and
// the shared engine.
func NewSNMPAnomalies(persist func() *Persistence, anomalyEngine func() *anomaly.Engine) SNMPAnomalies {
	return SNMPAnomalies{
		store:  lazyRepo(lazyHandle(persist), (*database.DB).Anomalies),
		engine: anomalyEngine,
	}
}

// Active returns the unresolved source=snmp anomalies, most urgent first.
func (a SNMPAnomalies) Active(ctx context.Context) ([]anomaly.Anomaly, error) {
	store := a.store()
	if store == nil {
		return nil, ErrAnomalyStoreUnavailable
	}
	list, err := store.ActiveBySource(ctx, anomaly.SourceSNMP)
	if err != nil {
		return nil, err
	}
	return enrichAnomalies(a.engine(), list), nil
}
