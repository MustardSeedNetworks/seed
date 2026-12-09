// Package orchestrator wires the thirteen SNMP collectors (sys_info,
// if_table, lldp, cdp, fdp, arp, fdb, routing, host_resources,
// bgp4_mib, stp, ip_sla, poe) into a single [engine.Engine] that the server lifecycle
// registry starts and stops.
//
// Build returns a configured [*snmp.Poller] with every default
// collector registered against a single [sink.Sink] persisting into
// snmp_observations; if_table counters are also rated, and new IP-SLA
// results recorded, into the metrics time series. The orchestrator does not own the SNMP client
// factory — callers inject one ([snmp.ClientFactory]) so production
// can plug in a real gosnmp dialer while tests pass a fake.
package orchestrator

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/arp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/bgp4"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/cdp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/fdb"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/fdp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/ipsla"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/lldp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/poe"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/routing"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/sysinfo"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
	"github.com/MustardSeedNetworks/seed/internal/scheduler"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/sla"
)

// MetricsStore persists the time series the poller derives: interface rates
// and IP-SLA results.
type MetricsStore interface {
	ifrate.Store
	sla.Store
}

// Config holds the dependencies the orchestrator needs to build a
// fully wired Poller. Logger and Now are optional — nil values fall
// back to [slog.Default] and [time.Now].UTC respectively.
type Config struct {
	Targets       snmp.PollerStorage
	Observations  sink.ObservationsStore
	Metrics       MetricsStore
	Scheduler     *scheduler.Scheduler
	ClientFactory snmp.ClientFactory
	Logger        *slog.Logger
	Now           func() time.Time

	// Credentials and Decrypter resolve each target's stored secrets at poll
	// time. Both are required: a poller without them cannot authenticate, and
	// polling unauthenticated is a security failure rather than a degraded mode.
	Credentials snmp.CredentialStore
	Decrypter   snmp.SecretDecrypter

	// Licensed reports whether the licence covers a collector, by name. An
	// unlicensed collector is not registered, so a chain that names it never
	// runs it. Required: which collectors are for sale is the licence's
	// decision, and defaulting to all of them is how a gate goes missing.
	Licensed func(collector string) bool

	// Anomalies receives the observations the SNMP anomaly rules read. Nil
	// raises none.
	Anomalies AnomalyObserver
}

// Build returns a *snmp.Poller with the licensed default collectors
// registered against a sink that persists into snmp_observations.
// The returned Poller satisfies [engine.Engine] so the server
// registers it directly with the engine registry.
//
// Returns an error if any required Config field is unset.
func Build(cfg Config) (*snmp.Poller, error) {
	if cfg.Targets == nil {
		return nil, errors.New("orchestrator: Targets required")
	}
	if cfg.Observations == nil {
		return nil, errors.New("orchestrator: Observations required")
	}
	if cfg.Metrics == nil {
		return nil, errors.New("orchestrator: Metrics required")
	}
	if cfg.Scheduler == nil {
		return nil, errors.New("orchestrator: Scheduler required")
	}
	if cfg.ClientFactory == nil {
		return nil, errors.New("orchestrator: ClientFactory required")
	}
	if cfg.Credentials == nil {
		return nil, errors.New("orchestrator: Credentials required")
	}
	if cfg.Decrypter == nil {
		return nil, errors.New("orchestrator: Decrypter required")
	}
	if cfg.Licensed == nil {
		return nil, errors.New("orchestrator: Licensed required")
	}

	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	now := cfg.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	persistSink := ratingSink{
		Sink:      sink.New(cfg.Observations, logger, now),
		rater:     ifrate.NewRater(),
		tracker:   sla.NewTracker(),
		metrics:   cfg.Metrics,
		anomalies: cfg.Anomalies,
	}
	if persistSink.anomalies == nil {
		persistSink.anomalies = noAnomalies{}
	}
	poller := snmp.NewPoller(cfg.Targets, cfg.Scheduler, logger)

	resolver, err := snmp.NewCredentialResolver(cfg.Credentials, cfg.Decrypter)
	if err != nil {
		return nil, fmt.Errorf("orchestrator: %w", err)
	}
	poller.SetCredentialResolver(resolver)

	for _, collector := range Collectors(cfg.ClientFactory, persistSink, now) {
		if cfg.Licensed(collector.Name()) {
			poller.RegisterCollector(collector)
		}
	}

	return poller, nil
}

// Publisher receives every collector's observations. [sink.Sink] is the
// production implementation; the NIAC acceptance suite counts them instead.
type Publisher interface {
	estatePublisher
	monitoringPublisher
}

// estatePublisher receives what seed draws the estate from: each device,
// its interfaces, its neighbours, the addresses and MACs it has learned, and
// its routes.
type estatePublisher interface {
	sysinfo.Publisher
	iftable.Publisher
	lldp.Publisher
	cdp.Publisher
	arp.Publisher
	fdb.Publisher
	routing.Publisher
}

// monitoringPublisher receives what seed watches a device's health through:
// its resources, BGP peers, spanning tree, IP-SLA operations and the power it
// sources.
type monitoringPublisher interface {
	hostresources.Publisher
	bgp4.Publisher
	stp.Publisher
	ipsla.Publisher
	poe.Publisher
}

// Collectors returns the thirteen collectors a poller runs, in registration
// order. cdp and fdp share a Publisher (CDP), distinguished downstream by
// Observation.TablePrefix.
func Collectors(factory snmp.ClientFactory, publisher Publisher, now func() time.Time) []snmp.Collector {
	return []snmp.Collector{
		sysinfo.New(factory, publisher, now),
		iftable.New(factory, publisher, now),
		lldp.New(factory, publisher, now),
		cdp.New(factory, publisher, now),
		fdp.New(factory, publisher, now),
		arp.New(factory, publisher, now),
		fdb.New(factory, publisher, now),
		routing.New(factory, publisher, now),
		hostresources.New(factory, publisher, now),
		bgp4.New(factory, publisher, now),
		stp.New(factory, publisher, now),
		ipsla.New(factory, publisher, now),
		poe.New(factory, publisher, now),
	}
}
