// SPDX-License-Identifier: BUSL-1.1

package api

// handlers_metrics.go serves GET /api/v1/metrics, the Prometheus text export
// of what Seed already measures (internal/timeseries/scrape). It sits under
// /api/v1 so a scraper authenticates with a personal-access token; any role
// may read it, as any role may read the JSON these numbers come from. It is
// licensed with the REST API (rest_api, Pro): minting the token a scraper
// needs is Pro already, and a session cookie on a lower tier does not open it.
// Nothing it exports is outside what the same caller can already GET.

import (
	"context"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/promtext"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/scrape"
)

// metricsScrapeTimeout bounds one scrape's store reads, under Prometheus's
// default 10 s scrape timeout.
const metricsScrapeTimeout = 8 * time.Second

// metricsRoutes registers the Prometheus export. The path is a literal, not a
// const, so the route-consumer gate sees it.
func (s *Server) metricsRoutes() []route.Route {
	return []route.Route{{
		Path:    APIVersionPrefix + "/metrics",
		Handler: s.handleMetrics,
		Methods: []string{http.MethodGet},
		Feature: "rest_api",
		Auth:    true,
	}}
}

// handleMetrics serves GET /api/v1/metrics.
func (s *Server) handleMetrics(w http.ResponseWriter, r *http.Request) {
	clientID, ok := s.callerClient(w, r)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), metricsScrapeTimeout)
	defer cancel()

	in := s.scrapeInput(ctx, clientID)
	for _, src := range in.Failed {
		logging.FromContext(ctx).WarnContext(ctx, "Metrics source unavailable for this scrape",
			"source", src, "event", "metrics.source_failed")
	}
	w.Header().Set("Content-Type", promtext.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	if err := promtext.Write(w, scrape.Build(in)); err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The metrics could not be rendered."))
	}
}

// scrapeInput reads every source. A failed read is recorded on the input
// rather than failing the scrape, so Prometheus still sees what was read.
func (s *Server) scrapeInput(ctx context.Context, clientID string) scrape.Input {
	var in scrape.Input
	fail := func(src string, err error) {
		in.Failed = append(in.Failed, src)
		logging.FromContext(ctx).DebugContext(ctx, "metrics source read failed", "source", src, "error", err)
	}

	var err error
	if in.Probes, err = s.scrape.ProbeStatuses(ctx, clientID); err != nil {
		fail(scrape.SourceProbes, err)
	}
	if in.Targets, err = s.pollingTargets.ListAll(ctx, clientID); err != nil {
		fail(scrape.SourceDevices, err)
	}
	in.Targets = awake(in.Targets, s.targetRest) // the others are neither up nor down
	if in.Interfaces, err = s.interfaceStats.List(ctx); err != nil {
		fail(scrape.SourceInterfaces, err)
	}
	if in.OpenAlerts, err = s.scrape.OpenAlertCounts(ctx); err != nil {
		fail(scrape.SourceAlerts, err)
	}
	if d := s.deviceDiscovery(); d != nil {
		in.DiscoveredDevices = d.Count()
	}
	if lm := s.linkMonitor(); lm != nil {
		if state := lm.GetState(); state != netif.LinkStateUnknown {
			up := state == netif.LinkStateUp
			in.LinkUp = &up
		}
	}
	return in
}
