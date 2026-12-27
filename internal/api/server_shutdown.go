package api

// server_shutdown.go contains the graceful shutdown path, the periodic data
// retention goroutine, and the link-state-change broadcaster that runs while
// the server is alive.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/retention"
)

// onLinkStateChange handles link up/down events.
func (s *Server) onLinkStateChange(event netif.LinkEvent) {
	logging.GetLogger().
		Info("Link state change", "interface", event.Interface, "state", event.State)

	switch event.State {
	case netif.LinkStateUp:
		s.rescanAfterLinkUp(event)

		// Notify clients with linkState message (SSE primary, WebSocket for backwards compat)
		linkStateMsg := Message{
			Type: "linkState",
			Payload: map[string]any{
				jsonKeyInterface: event.Interface,
				"state":          "up",
				jsonKeyTimestamp: event.Timestamp.Format(time.RFC3339),
			},
		}
		s.sseHub().Broadcast(linkStateMsg)

		// Also broadcast link card update immediately to trigger frontend auto-run tests.
		// The frontend listens for card_update messages on the "link" card to detect
		// link-up transitions and run speedtest/iperf tests.
		// Multi-interface support (#754): Include interface in broadcast.
		if linkData := s.collectLinkData(); linkData != nil {
			s.sseHub().BroadcastCardUpdateForInterface("link", linkData, event.Interface)
		}
	case netif.LinkStateDown:
		s.discoveryService().LinkDown(event.Interface, event.Change)

		// Link went down - notify clients
		logging.GetLogger().Info("Link down - notifying clients")
		linkStateMsg := Message{
			Type: "linkState",
			Payload: map[string]any{
				jsonKeyInterface: event.Interface,
				"state":          "down",
				jsonKeyTimestamp: event.Timestamp.Format(time.RFC3339),
			},
		}
		s.sseHub().Broadcast(linkStateMsg)

		// Also broadcast link card update for proper state tracking.
		// Frontend uses this to track DOWN state for detecting DOWN→UP transitions.
		// Multi-interface support (#754): Include interface in broadcast.
		if linkData := s.collectLinkData(); linkData != nil {
			s.sseHub().BroadcastCardUpdateForInterface("link", linkData, event.Interface)
		}
	case netif.LinkStateUnknown:
		// Unknown state - log but don't take action
		logging.GetLogger().Warn("Link state unknown", "interface", event.Interface)
	}
}

// rescanAfterLinkUp re-enumerates the network a newly-connected link leads to. A computer
// that slept, or whose interface has another address range, can have a new one without the
// link going down.
//
// This used to call discoveryService().Reload(), which stopped and restarted
// device discovery -- and device discovery owns the LLDP/CDP/EDP packet
// captures, so the pcap handles were closed and reopened at exactly the moment
// they were needed. A switch advertises LLDP the instant a port comes up; a
// handle that is closed during that window misses the frame and waits out the
// full transmit interval, 30 seconds for LLDP and 60 for CDP, before it sees
// the neighbour it was plugged into (#323).
//
// The capture does not need restarting: a pcap handle stays valid across a
// carrier transition and simply delivers nothing while the link is down. What
// genuinely does need redoing is the active scan, because the link may lead to
// a different network than it did before -- so that is what happens now, and
// the passive captures are left alone.
func (s *Server) rescanAfterLinkUp(event netif.LinkEvent) {
	logging.GetLogger().Info("Rescanning, as the network may be another; passive capture was never stopped")

	go func() {
		s.startListeners()
		if err := s.discoveryService().LinkUp(context.Background(), event.Interface, event.Change); err != nil {
			// One that has started since the link came up is on the right network.
			if errors.Is(err, enumerate.ErrScanInProgress) {
				logging.GetLogger().Debug("Link up - another scan has just started")
				return
			}
			logging.GetLogger().Log(context.Background(), enumerate.ScanFailureLevel(err),
				"Link up - rescan failed", "error", err)
		}
	}()
}

// Shutdown gracefully shuts down the server (fixes #515, #524, #2748).
//
// The order is the point. Everything stopServices tears down — the engines,
// the job substrate — is something a request still in a
// handler may be using, so the HTTP server is drained first and the teardown
// runs against a server with no live requests left on it.
func (s *Server) Shutdown(ctx context.Context) error {
	logging.GetLogger().InfoContext(ctx, "Shutting down server...")
	if s.updates != nil {
		s.updates.runs.onIdle(nil)
	}

	// A server that has only just begun to serve may still be starting its work.
	// stopServices would miss what starts after it.
	stopPart(ctx, "work that is still starting", noError(s.startNoMoreWork))

	// The SSE hub goes first, ahead of the drain rather than with the rest of
	// the teardown: an SSE handler parks on its client channel until the hub
	// closes it, so with one browser tab open the drain below would otherwise
	// wait out its whole deadline (#2553 made those routes actually stream).
	logging.GetLogger().InfoContext(ctx, "Stopping SSE hub...")
	if hub := s.sseHub(); hub != nil {
		hub.Shutdown()
	}

	drainErr := s.drainHTTP(ctx)

	s.stopServices(ctx)

	return drainErr
}

// startNoMoreWork waits for a startWork that is running, and keeps later ones from
// starting anything.
func (s *Server) startNoMoreWork() {
	s.working.Lock()
	defer s.working.Unlock()
	s.stopping = true
}

// drainTimeout is how long requests in flight get to finish. It leaves the rest
// of the stop's time to the teardown.
const drainTimeout = 3 * time.Second

// drainHTTP waits for the in-flight requests to finish, bounded by ctx and
// [drainTimeout], and closes whatever outlives it. Before the listener is bound there is nothing
// to drain.
func (s *Server) drainHTTP(ctx context.Context) error {
	serving := s.serving.Load()
	if serving == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, drainTimeout)
	defer cancel()
	logging.GetLogger().InfoContext(ctx, "Draining in-flight requests...")
	if err := serving.Drain(ctx); err != nil {
		return fmt.Errorf("drain http server: %w", err)
	}
	return nil
}

// stopServices tears down everything the handlers depend on. It runs after the
// drain and never returns early: a drain that timed out must not leave the
// background goroutines behind it running. Each part has
// a bound of its own ([engine.StopWithin]): one that hangs is left behind, and
// the parts after it still stop.
func (s *Server) stopServices(ctx context.Context) {
	stopPart(ctx, "Wi-Fi helper", s.stopWiFiHelper)

	// Before what it could start again.
	if s.choice.stop != nil {
		stopPart(ctx, "watch for the chosen interface", noError(s.choice.stop))
	}

	if s.tftp.sessions != nil {
		stopPart(ctx, "TFTP sessions", noError(s.tftp.sessions.Close))
	}

	if mon := s.linkMonitor(); mon != nil {
		stopPart(ctx, "link monitor", noError(mon.Stop))
	}

	if disc := s.discoveryService(); disc != nil {
		stopPart(ctx, "discovery service", noError(disc.Stop))
	}

	if devices := s.deviceDiscovery(); devices != nil {
		stopPart(ctx, "watch for the network", noError(devices.StopFollowing))
	}

	if monitor := s.dhcpMonitor(); monitor != nil {
		stopPart(ctx, "DHCP times", noError(monitor.Stop))
	}

	if rogue := s.rogueDetector(); rogue != nil {
		stopPart(ctx, "rogue DHCP detector", rogue.Stop)
	}

	// Stop every engine registered with the lifecycle registry
	// (probe, retention, snmp-poller, listeners, …) in reverse
	// registration order. Registry.Stop continues past per-engine
	// errors so a stuck engine doesn't prevent the others from
	// winding down. Stage A3.5d unified what was previously two
	// ad-hoc Stop blocks (probe + retention) into one registry
	// drive.
	if reg := s.engines; reg != nil {
		logging.GetLogger().InfoContext(ctx, "Stopping engines...")
		if stopErr := reg.Stop(ctx); stopErr != nil {
			logging.GetLogger().WarnContext(ctx, "engine registry stop returned error", "error", stopErr)
		}
	}

	if s.alertDelivery != nil {
		stopCtx, cancel := context.WithTimeout(ctx, engine.StopTimeout)
		logging.GetLogger().InfoContext(ctx, "Stopping alert webhook delivery...")
		s.alertDelivery.Stop(stopCtx)
		cancel()
	}

	s.drainJobSubstrate(ctx)

	if tester := s.gatewayTester(); tester != nil {
		stopPart(ctx, "gateway tester", noError(tester.Close))
	}

	if s.health != nil {
		stopPart(ctx, "host health sampler", s.health.Close)
	}

	stopPart(ctx, "CSRF manager", noError(s.csrfManager().Stop))

	s.stopMaintenance(ctx)
}

// CloseDatabase closes the database connection (#755). It comes last in a
// stop: the maintenance loop (#848) and the background components, which stop
// after Shutdown, still write to the database as they end.
func (s *Server) CloseDatabase(ctx context.Context) {
	if s.persistence() == nil {
		return
	}
	logging.GetLogger().InfoContext(ctx, "Closing database connection...")
	if err := s.persist.Close(); err != nil {
		logging.GetLogger().ErrorContext(ctx, "Error closing database", "error", err)
	}
}

// stopPart stops one part of the server, for no longer than [engine.StopWithin]
// allows, and logs what went wrong.
func stopPart(ctx context.Context, name string, stop func() error) {
	logging.GetLogger().InfoContext(ctx, "Stopping "+name+"...")
	if err := engine.StopWithin(ctx, func(context.Context) error { return stop() }); err != nil {
		logging.GetLogger().WarnContext(ctx, "Failed to stop "+name, "error", err)
	}
}

func noError(stop func()) func() error {
	return func() error {
		stop()
		return nil
	}
}

// drainJobSubstrate gracefully closes the async job runner and the in-process
// event bus (ADR-0004 / ADR-0005). The runner publishes lifecycle transitions
// onto the bus, so it is closed first, then the bus. Each close is bounded by
// engine.StopTimeout so a wedged handler can't stall shutdown indefinitely.
//
// This teardown previously lived only in ServiceContainer.Stop(), which had no
// callers — so the runner goroutines and bus were never actually drained on a
// real shutdown. D1 restored the drain onto the live Shutdown path; this
// extracts it behind a single seam so the close ordering is unit-testable.
// Both fields may be nil (the lightweight test server never wires them), so
// each is nil-guarded.
func (s *Server) drainJobSubstrate(ctx context.Context) {
	if s.jobRunner != nil {
		logging.GetLogger().InfoContext(ctx, "Stopping job runner...")
		drainCtx, cancel := context.WithTimeout(ctx, engine.StopTimeout)
		if closeErr := s.jobRunner.Close(drainCtx); closeErr != nil {
			logging.GetLogger().WarnContext(ctx, "job runner close returned error", "error", closeErr)
		}
		cancel()
	}
	if s.bus != nil {
		logging.GetLogger().InfoContext(ctx, "Draining event bus...")
		drainCtx, cancel := context.WithTimeout(ctx, engine.StopTimeout)
		if closeErr := s.bus.Close(drainCtx); closeErr != nil {
			logging.GetLogger().WarnContext(ctx, "event bus close returned error", "error", closeErr)
		}
		cancel()
	}
}

// growthLimitInterval is how often the database's size cap follows the disk's
// free space.
const growthLimitInterval = time.Minute

// startMaintenance runs the maintenance loop until stopMaintenance. The loop
// gets its own context: one that re-read a Server field to learn of a stop
// missed it when it was busy at that moment, and never ended.
func (s *Server) startMaintenance(retentionDays int) {
	ctx, stop := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	s.stopMaintenanceLoop, s.maintenanceStopped = stop, stopped
	var running sync.WaitGroup
	running.Go(func() { s.runMaintenance(ctx, retentionDays) })
	running.Go(func() { s.cleanStoredAddresses(ctx) })
	go func() {
		defer close(stopped)
		running.Wait()
	}()
}

// stopMaintenance ends the maintenance loop and waits for it to return, so
// nothing it does can reach a closed database. The wait has its own bound: a
// drain that used up ctx must not turn it into no wait at all.
func (s *Server) stopMaintenance(ctx context.Context) {
	if s.stopMaintenanceLoop == nil {
		return
	}
	logging.GetLogger().InfoContext(ctx, "Stopping maintenance loop...")
	s.stopMaintenanceLoop()
	select {
	case <-s.maintenanceStopped:
	case <-time.After(engine.StopTimeout):
		logging.GetLogger().WarnContext(ctx, "maintenance loop still running after its stop timeout")
	}
}

func (s *Server) limitDatabaseGrowth(ctx context.Context) {
	if s.persistence() == nil {
		return
	}
	if err := app.LimitDatabaseGrowth(ctx, s.persistence()); err != nil && ctx.Err() == nil {
		logging.GetLogger().WarnContext(ctx, "Database size cap not updated", "error", err)
	}
}

// cleanStoredAddresses removes webhook addresses from the stored records at the
// start, beside the maintenance loop, since it can take minutes, and tries again
// every hour if that failed. Then it only notes which rows this release wrote:
// an older one, after an undone update, may write addresses again.
func (s *Server) cleanStoredAddresses(ctx context.Context) {
	if s.persistence() == nil {
		return
	}
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	step := app.CleanStoredAddresses
	run := func(ctx context.Context) bool {
		if err := step(ctx, s.persistence()); err != nil {
			if ctx.Err() == nil {
				logging.GetLogger().
					WarnContext(ctx, "Old webhook addresses not removed from the stored records", "error", err)
			}
			return false
		}
		step = app.MarkAddressesClean
		return true
	}
	cleaned := run(ctx)
	for {
		select {
		case <-ctx.Done():
			if cleaned {
				run(context.WithoutCancel(ctx))
			}
			return
		case <-ticker.C:
			cleaned = run(ctx) || cleaned
		}
	}
}

// unconfirmedAnomalyWindow is how long an anomaly restored at start stays open
// when nothing reports it again. Every source that still runs looks many times
// a day.
const unconfirmedAnomalyWindow = 24 * time.Hour

// resolveUnconfirmedAnomalies closes the anomalies that ended while Seed was
// stopped and that no source can report ended (#4373).
func (s *Server) resolveUnconfirmedAnomalies(ctx context.Context) {
	if s.anomalyCoord == nil {
		return
	}
	n, err := s.anomalyCoord.PruneRestored(ctx, time.Now().UTC().Add(-unconfirmedAnomalyWindow))
	if err != nil {
		logging.GetLogger().WarnContext(ctx, "resolving unconfirmed anomalies failed", "error", err)
	}
	if n > 0 {
		logging.GetLogger().InfoContext(ctx, "resolved anomalies not seen since the restart", "count", n)
	}
}

// runMaintenance runs the periodic background maintenance loop: jobs retention
// every tick (ADR-0005, Phase 5c) plus the data-retention policy (#755) when a
// positive window is configured. It returns when ctx ends (#848).
func (s *Server) runMaintenance(ctx context.Context, retentionDays int) {
	// Run cleanup every hour
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	growthTicker := time.NewTicker(growthLimitInterval)
	defer growthTicker.Stop()
	s.limitDatabaseGrowth(ctx)

	for {
		select {
		case <-ctx.Done():
			return
		case <-growthTicker.C:
			s.limitDatabaseGrowth(ctx)
		case <-ticker.C:
			// Jobs retention runs every tick, independent of the data-retention
			// policy: the in-memory runner map and the durable jobs table both
			// grow with every completed job (Phase 5c).
			var jobStore *app.JobStore
			if s.persistence() != nil {
				jobStore = app.NewJobStore(s.persistence())
			}
			sweepJobs(ctx, s.jobsRunner(), jobStore,
				time.Now().UTC().Add(-jobsRetention), logging.GetLogger())

			// Outbox retention (ADR-0017): prune delivered event rows so the
			// table does not grow without bound. Pending rows are never touched.
			s.sweepOutbox(ctx)

			s.warnIfDataDiskLow()
			s.resolveUnconfirmedAnomalies(ctx)

			// Data-retention policy (metrics/alerts/etc.) is only applied when
			// enabled; a zero window must never be interpreted as "delete all".
			if retentionDays <= 0 || s.persistence() == nil {
				continue
			}
			// Resolve the anomaly daily-rollup horizon per tick so an in-place
			// license upgrade takes effect on the next pass (ADR-0028 §4 reuses the
			// probe DailyDays horizon, same as the retention engine).
			tier := s.historyTier(ctx)
			result, err := app.RunDataRetention(ctx, s.persistence(),
				retentionDays, retention.HorizonsFor(tier).DailyDays)
			if err != nil {
				logging.GetLogger().ErrorContext(ctx, "Data retention cleanup failed", "error", err)
			}
			totalDeleted := result.MetricsDeleted + result.AlertsDeleted +
				result.SpeedTestsDeleted + result.AuditLogsDeleted +
				result.AnomaliesResolvedDeleted +
				result.MicroburstsDeleted + result.VoIPStreamsDeleted +
				result.SNMPObservationsDeleted + result.ListenerEventsDeleted +
				result.BluetoothDevicesDeleted
			if totalDeleted > 0 {
				logging.GetLogger().InfoContext(ctx, "Data retention cleanup completed",
					"metrics_deleted", result.MetricsDeleted,
					"alerts_deleted", result.AlertsDeleted,
					"speedtests_deleted", result.SpeedTestsDeleted,
					"audit_deleted", result.AuditLogsDeleted,
					"anomalies_resolved_deleted", result.AnomaliesResolvedDeleted,
					"microbursts_deleted", result.MicroburstsDeleted,
					"voip_streams_deleted", result.VoIPStreamsDeleted,
					"snmp_observations_deleted", result.SNMPObservationsDeleted,
					"listener_events_deleted", result.ListenerEventsDeleted,
					"bluetooth_devices_deleted", result.BluetoothDevicesDeleted,
					"duration", result.Duration)
			}
		}
	}
}

// warnIfDataDiskLow logs once a maintenance tick while the database's disk is
// low, so the operator hears of it before writes fail (D-SEED-160).
func (s *Server) warnIfDataDiskLow() {
	if s.persistence() == nil {
		return
	}
	d, err := app.CheckDataDisk(context.Background(), s.persistence())
	if err != nil {
		logging.GetLogger().Warn("Data disk check failed", "error", err)
		return
	}
	if d.Low {
		logging.GetLogger().Warn("Data disk is low on free space",
			"dir", d.Dir, "free_bytes", d.Free, "total_bytes", d.Total, "database_bytes", d.DBBytes)
	}
}
