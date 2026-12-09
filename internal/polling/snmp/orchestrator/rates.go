package orchestrator

import (
	"context"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/ipsla"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/sysinfo"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/sla"
)

// ratingSink persists every observation through the embedded Sink. For
// if_table it also rates the interface counters against the target's
// previous poll and stores the rates; for ip_sla it stores each operation's
// new results.
type ratingSink struct {
	*sink.Sink

	rater     *ifrate.Rater
	tracker   *sla.Tracker
	metrics   MetricsStore
	anomalies AnomalyObserver
}

// AnomalyObserver receives what the SNMP anomaly rules read, after it is
// stored: the identity and uptime, each interface table with the rates just
// computed from it, host resources and spanning tree.
type AnomalyObserver interface {
	ObserveSysInfo(ctx context.Context, obs sysinfo.Observation)
	ObserveIfTable(ctx context.Context, obs iftable.Observation, rates []ifrate.Rate)
	ObserveHostResources(ctx context.Context, obs hostresources.Observation)
	ObserveSTP(ctx context.Context, obs stp.Observation)
}

type noAnomalies struct{}

func (noAnomalies) ObserveSysInfo(context.Context, sysinfo.Observation)                {}
func (noAnomalies) ObserveIfTable(context.Context, iftable.Observation, []ifrate.Rate) {}
func (noAnomalies) ObserveHostResources(context.Context, hostresources.Observation)    {}
func (noAnomalies) ObserveSTP(context.Context, stp.Observation)                        {}

// PublishSysInfo implements [sysinfo.Publisher].
func (s ratingSink) PublishSysInfo(ctx context.Context, obs sysinfo.Observation) error {
	if err := s.Sink.PublishSysInfo(ctx, obs); err != nil {
		return err
	}
	s.anomalies.ObserveSysInfo(ctx, obs)
	return nil
}

// PublishHostResources implements [hostresources.Publisher].
func (s ratingSink) PublishHostResources(ctx context.Context, obs hostresources.Observation) error {
	if err := s.Sink.PublishHostResources(ctx, obs); err != nil {
		return err
	}
	s.anomalies.ObserveHostResources(ctx, obs)
	return nil
}

// PublishSTP implements [stp.Publisher].
func (s ratingSink) PublishSTP(ctx context.Context, obs stp.Observation) error {
	if err := s.Sink.PublishSTP(ctx, obs); err != nil {
		return err
	}
	s.anomalies.ObserveSTP(ctx, obs)
	return nil
}

// PublishIfTable implements [iftable.Publisher].
func (s ratingSink) PublishIfTable(ctx context.Context, obs iftable.Observation) error {
	if err := s.Sink.PublishIfTable(ctx, obs); err != nil {
		return err
	}
	rates := s.rater.Observe(obs.RateSnapshot())
	if err := s.metrics.RecordInterfaceRates(ctx, rates); err != nil {
		return fmt.Errorf("orchestrator: record interface rates: %w", err)
	}
	s.anomalies.ObserveIfTable(ctx, obs, rates)
	return nil
}

// PublishIPSLA implements [ipsla.Publisher].
func (s ratingSink) PublishIPSLA(ctx context.Context, obs ipsla.Observation) error {
	if err := s.Sink.PublishIPSLA(ctx, obs); err != nil {
		return err
	}
	if err := s.metrics.RecordSLAResults(ctx, s.tracker.Observe(obs)); err != nil {
		return fmt.Errorf("orchestrator: record ip-sla results: %w", err)
	}
	return nil
}
