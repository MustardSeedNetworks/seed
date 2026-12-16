package api

import (
	"errors"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/health/monitoring"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// Health-monitoring transport (ADR-0020). The handler decodes the request, calls
// the internal/health/monitoring use-case via s.healthMonitoring, shapes the
// response, and maps monitoring.ErrUnavailable to 503. The legacy
// results/history/scores/sla/alerts read-path over the empty health_check_results
// table was deleted as dead code (ADR-0026); only the probe-backed anomaly read
// (ADR-0021/0025) remains.

// ProbeAnomaliesResponse is the active probe anomalies, optionally filtered to
// one endpoint, with the unfiltered active count.
type ProbeAnomaliesResponse struct {
	Timestamp   time.Time         `json:"timestamp"`
	Anomalies   []anomaly.Anomaly `json:"anomalies"`
	ActiveCount int               `json:"activeCount"`
}

// handleHealthCheckAnomalies returns the active anomalies from the unified store
// (ADR-0021), optionally filtered to one endpoint. The active-monitoring probe
// engine is the producer (source=probe, ADR-0025); the anomaly model carries
// evidence, count, and lifecycle.
func (s *Server) handleHealthCheckAnomalies(w http.ResponseWriter, r *http.Request) {
	result, err := s.healthMonitoring.Anomalies(r.Context(), r.URL.Query().Get("endpoint"))
	switch {
	case errors.Is(err, monitoring.ErrUnavailable):
		writeErr(w, r, errDBNotOpen("The health-check anomaly store is not open, so anomalies cannot be read."))
		return
	case err != nil:
		writeErr(w, r, internalErrMsg(r, err, "The health-check anomalies could not be read from the database."))
		return
	}

	anomalies := result.Anomalies
	if anomalies == nil {
		anomalies = []anomaly.Anomaly{}
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, ProbeAnomaliesResponse{
		Timestamp:   time.Now().UTC().Truncate(time.Second),
		Anomalies:   anomalies,
		ActiveCount: result.ActiveCount,
	})
}

// SNMPAnomaliesResponse is the active anomalies the SNMP poller's rules raised
// on polled devices: interface errors, FCS errors, discards, utilization,
// resources, restarts and spanning-tree changes.
type SNMPAnomaliesResponse struct {
	Timestamp   time.Time         `json:"timestamp"`
	Anomalies   []anomaly.Anomaly `json:"anomalies"`
	ActiveCount int               `json:"activeCount"`
}

// handleSNMPAnomalies serves GET /api/v1/telemetry/snmp/anomalies.
func (s *Server) handleSNMPAnomalies(w http.ResponseWriter, r *http.Request) {
	if anomalies, ok := activeAnomalies(w, r, s.snmpAnomalies); ok {
		apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, SNMPAnomaliesResponse{
			Timestamp:   time.Now().UTC().Truncate(time.Second),
			Anomalies:   anomalies,
			ActiveCount: len(anomalies),
		})
	}
}

// WiredAnomaliesResponse is the active anomalies Seed found on the wire
// itself: duplicate IP addresses and rogue DHCP servers.
type WiredAnomaliesResponse struct {
	Timestamp   time.Time         `json:"timestamp"`
	Anomalies   []anomaly.Anomaly `json:"anomalies"`
	ActiveCount int               `json:"activeCount"`
}

// handleWiredAnomalies serves GET /api/v1/telemetry/wired/anomalies.
func (s *Server) handleWiredAnomalies(w http.ResponseWriter, r *http.Request) {
	if anomalies, ok := activeAnomalies(w, r, s.wiredAnomalies); ok {
		apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, WiredAnomaliesResponse{
			Timestamp:   time.Now().UTC().Truncate(time.Second),
			Anomalies:   anomalies,
			ActiveCount: len(anomalies),
		})
	}
}

// activeAnomalies reads one source's active anomalies, writing the error
// response and reporting false when they cannot be read.
func activeAnomalies(w http.ResponseWriter, r *http.Request, reader app.SourceAnomalies) ([]anomaly.Anomaly, bool) {
	anomalies, err := reader.Active(r.Context())
	switch {
	case errors.Is(err, app.ErrAnomalyStoreUnavailable):
		writeErr(w, r, errDBNotOpen("The anomaly store is not open, so device anomalies cannot be read."))
		return nil, false
	case err != nil:
		writeErr(w, r, internalErrMsg(r, err, "The device anomalies could not be read from the database."))
		return nil, false
	}
	if anomalies == nil {
		anomalies = []anomaly.Anomaly{}
	}
	return anomalies, true
}
