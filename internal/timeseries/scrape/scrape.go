// SPDX-License-Identifier: BUSL-1.1

// Package scrape is the Prometheus export use-case: it turns what Seed already
// measures into metric families for GET /api/v1/metrics.
//
// Only operator-configured things carry labels: probes, polling targets and
// the interfaces those targets report. What Seed discovers on the network is
// exported as a count, never one series per device, so the series count is
// bounded by configuration and not by whoever joins the LAN.
//
// Each source is read independently. A source that fails reports
// seed_scrape_source_up 0 and contributes no samples, so one unavailable
// store does not blank the whole scrape.
package scrape

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifstats"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/promtext"
)

// ErrUnavailable is returned when no store is wired.
var ErrUnavailable = errors.New("scrape: store unavailable")

// Source names, the values of seed_scrape_source_up's source label.
const (
	SourceProbes     = "probes"
	SourceDevices    = "devices"
	SourceInterfaces = "interfaces"
	SourceAlerts     = "alerts"
)

const (
	bitsPerOctet = 8
	msPerSecond  = 1000
)

func sources() []string {
	return []string{SourceProbes, SourceDevices, SourceInterfaces, SourceAlerts}
}

// alertSeverities are every severity an alert carries, so each has a sample
// even at zero.
func alertSeverities() []string {
	return []string{alerts.SeverityInfo, alerts.SeverityWarning, alerts.SeverityError, alerts.SeverityCritical}
}

// ProbeStatus is one enabled probe and its most recent run. LastRun is zero
// when it has not run yet.
type ProbeStatus struct {
	ProbeID   string
	Kind      string
	Name      string
	LastRun   time.Time
	Success   bool
	LatencyMs float64
	Error     string
}

// AlertCount is how many unresolved alerts share a severity and
// acknowledgement.
type AlertCount struct {
	Severity     string
	Acknowledged bool
	N            int64
}

// Repository reads the two sources no existing use-case serves.
type Repository interface {
	// ProbeStatuses lists clientID's enabled probes with their latest result.
	ProbeStatuses(ctx context.Context, clientID string) ([]ProbeStatus, error)
	// OpenAlertCounts counts unresolved alerts by severity and acknowledgement.
	OpenAlertCounts(ctx context.Context) ([]AlertCount, error)
}

// Service reads the scrape-only sources.
type Service struct {
	repo Repository
}

// NewService builds the use-case over repo.
func NewService(repo Repository) *Service { return &Service{repo: repo} }

// ProbeStatuses lists clientID's enabled probes with their latest result.
func (s *Service) ProbeStatuses(ctx context.Context, clientID string) ([]ProbeStatus, error) {
	return s.repo.ProbeStatuses(ctx, clientID)
}

// OpenAlertCounts counts unresolved alerts by severity and acknowledgement.
func (s *Service) OpenAlertCounts(ctx context.Context) ([]AlertCount, error) {
	return s.repo.OpenAlertCounts(ctx)
}

// Input is one scrape's worth of readings.
type Input struct {
	Probes            []ProbeStatus
	Targets           []*polling.Target
	Interfaces        []ifstats.Interface
	OpenAlerts        []AlertCount
	DiscoveredDevices int
	// LinkUp is the carrier of the interface Seed is attached through; nil
	// while it is unknown.
	LinkUp *bool
	// Failed names the sources that could not be read.
	Failed []string
}

// Build renders in as metric families, in a fixed order.
func Build(in Input) []promtext.Family {
	failed := func(src string) bool { return slices.Contains(in.Failed, src) }
	var fams []promtext.Family
	fams = append(fams, sourceFamily(failed))
	fams = append(fams, linkFamilies(in)...)
	if !failed(SourceProbes) {
		fams = append(fams, probeFamilies(in.Probes)...)
	}
	if !failed(SourceDevices) {
		fams = append(fams, deviceFamilies(in.Targets)...)
	}
	if !failed(SourceInterfaces) {
		fams = append(fams, interfaceFamilies(in.Interfaces)...)
	}
	if !failed(SourceAlerts) {
		fams = append(fams, alertFamily(in.OpenAlerts))
	}
	return fams
}

func sourceFamily(failed func(string) bool) promtext.Family {
	f := gauge("seed_scrape_source_up", "1 when the source was read for this scrape, 0 when it failed.")
	for _, src := range sources() {
		f.Samples = append(f.Samples, sample(boolValue(!failed(src)), "source", src))
	}
	return f
}

func linkFamilies(in Input) []promtext.Family {
	link := gauge("seed_link_up", "1 when the interface Seed is attached through has carrier. Absent while unknown.")
	if in.LinkUp != nil {
		link.Samples = []promtext.Sample{{Value: boolValue(*in.LinkUp)}}
	}
	devices := gauge("seed_discovered_devices", "Devices the network discovery currently knows about.")
	devices.Samples = []promtext.Sample{{Value: float64(in.DiscoveredDevices)}}
	return []promtext.Family{link, devices}
}

func probeFamilies(probes []ProbeStatus) []promtext.Family {
	up := gauge("seed_probe_up", "1 when the probe's most recent run succeeded.")
	latency := gauge("seed_probe_latency_seconds", "Latency of the probe's most recent successful run.")
	lastRun := gauge("seed_probe_last_run_timestamp_seconds", "When the probe last ran, as a Unix time.")
	for _, p := range probes {
		if p.LastRun.IsZero() {
			continue
		}
		labels := []string{"probe_id", p.ProbeID, "kind", p.Kind, "name", p.Name}
		up.Samples = append(up.Samples, sample(boolValue(p.Success), labels...))
		if p.Success {
			latency.Samples = append(latency.Samples, sample(p.LatencyMs/msPerSecond, labels...))
		}
		lastRun.Samples = append(lastRun.Samples, sample(unixSeconds(p.LastRun), labels...))
	}
	return []promtext.Family{up, latency, lastRun}
}

// deviceFamilies covers polling targets. A target that has never been polled,
// or is disabled, has no state to report.
func deviceFamilies(targets []*polling.Target) []promtext.Family {
	up := gauge("seed_device_up", "1 when the polling target's last poll succeeded, 0 when it failed.")
	lastOK := gauge(
		"seed_device_last_success_timestamp_seconds",
		"When the polling target last answered a poll, as a Unix time.",
	)
	// The poll time shows how old seed_device_up is: a stopped poller leaves
	// the last state in place.
	lastPoll := gauge(
		"seed_device_last_poll_timestamp_seconds",
		"When the polling target was last polled, as a Unix time.",
	)
	for _, t := range targets {
		if !t.Enabled || t.LastStatus == "" {
			continue
		}
		labels := []string{"target_id", t.ID, "name", t.Name}
		up.Samples = append(up.Samples, sample(boolValue(polling.Answered(t.LastStatus)), labels...))
		if !t.LastSuccessAt.IsZero() {
			lastOK.Samples = append(lastOK.Samples, sample(unixSeconds(t.LastSuccessAt), labels...))
		}
		if !t.LastPolledAt.IsZero() {
			lastPoll.Samples = append(lastPoll.Samples, sample(unixSeconds(t.LastPolledAt), labels...))
		}
	}
	return []promtext.Family{up, lastOK, lastPoll}
}

func interfaceFamilies(ifaces []ifstats.Interface) []promtext.Family {
	oper := gauge("seed_interface_oper_up", "1 when the polled interface's operational status is up.")
	rx := gauge("seed_interface_receive_bits_per_second", "Inbound rate at the last poll.")
	tx := gauge("seed_interface_transmit_bits_per_second", "Outbound rate at the last poll.")
	rxErr := gauge("seed_interface_receive_errors_per_second", "Inbound errors at the last poll.")
	txErr := gauge("seed_interface_transmit_errors_per_second", "Outbound errors at the last poll.")
	rxDrop := gauge("seed_interface_receive_discards_per_second", "Inbound discards at the last poll.")
	txDrop := gauge("seed_interface_transmit_discards_per_second", "Outbound discards at the last poll.")
	// The rates stay at their last poll's values if polling stops; this says
	// how old they are.
	ratedAt := gauge(
		"seed_interface_rates_timestamp_seconds",
		"When the interface's rates were last computed, as a Unix time.",
	)
	for _, i := range ifaces {
		labels := []string{
			"target_id", i.TargetID, "device", i.TargetName,
			"if_index", strconv.FormatUint(uint64(i.IfIndex), 10), "interface", i.Name,
		}
		oper.Samples = append(oper.Samples, sample(boolValue(i.OperStatus == ifstats.OperUp), labels...))
		r := i.Rates
		if r == nil {
			continue
		}
		// Octets are not rated on a poll where a 32-bit counter could wrap.
		if r.InOctets != nil {
			rx.Samples = append(rx.Samples, sample(*r.InOctets*bitsPerOctet, labels...))
		}
		if r.OutOctets != nil {
			tx.Samples = append(tx.Samples, sample(*r.OutOctets*bitsPerOctet, labels...))
		}
		ratedAt.Samples = append(ratedAt.Samples, sample(unixSeconds(r.At), labels...))
		rxErr.Samples = append(rxErr.Samples, sample(r.InErrors, labels...))
		txErr.Samples = append(txErr.Samples, sample(r.OutErrors, labels...))
		rxDrop.Samples = append(rxDrop.Samples, sample(r.InDiscards, labels...))
		txDrop.Samples = append(txDrop.Samples, sample(r.OutDiscards, labels...))
	}
	return []promtext.Family{oper, rx, tx, rxErr, txErr, rxDrop, txDrop, ratedAt}
}

func alertFamily(counts []AlertCount) promtext.Family {
	f := gauge("seed_alerts_open", "Unresolved alerts by severity; state is active or acknowledged.")
	for _, sev := range alertSeverities() {
		for _, acked := range []bool{false, true} {
			var n int64
			for _, c := range counts {
				if c.Severity == sev && c.Acknowledged == acked {
					n += c.N
				}
			}
			state := "active"
			if acked {
				state = "acknowledged"
			}
			f.Samples = append(f.Samples, sample(float64(n), "severity", sev, "state", state))
		}
	}
	return f
}

func gauge(name, help string) promtext.Family {
	return promtext.Family{Name: name, Help: help, Type: promtext.Gauge}
}

// sample builds a sample from alternating label names and values.
func sample(v float64, kv ...string) promtext.Sample {
	s := promtext.Sample{Value: v}
	for i := 0; i+1 < len(kv); i += 2 {
		s.Labels = append(s.Labels, promtext.Label{Name: kv[i], Value: kv[i+1]})
	}
	return s
}

func boolValue(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func unixSeconds(t time.Time) float64 {
	return float64(t.UnixNano()) / float64(time.Second)
}
