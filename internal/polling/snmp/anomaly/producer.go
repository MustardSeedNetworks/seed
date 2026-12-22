package snmpanomaly

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/hostresources"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/iftable"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/stp"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/collectors/sysinfo"
	"github.com/MustardSeedNetworks/seed/internal/polling/snmp/sink"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/ifrate"
)

// EngineName is the producer's engine identifier, a Pro engine like the alert
// pipelines.
const EngineName = "snmp-anomaly"

var (
	errNilCoordinator = errors.New("snmpanomaly: nil coordinator")
	errNilHistory     = errors.New("snmpanomaly: nil history")
)

// History reads each target's latest stored poll of a collector kind.
type History interface {
	LatestPerTarget(ctx context.Context, kind string) ([]*observation.SNMPObservation, error)
}

const (
	flushInterval = 30 * time.Second
	// resolveWindow is how long an anomaly may go without being raised again
	// before it resolves. A condition still present is raised on every poll
	// (300 s by default), so six default polls keep it open; a restart or a
	// topology change, raised once, stays visible this long.
	resolveWindow = 30 * time.Minute
)

// Producer feeds the poller's observations through a [Detector] into the
// shared Coordinator under source=snmp. The poller calls its Observe methods
// as each collector publishes; until the engine registry starts it (a Pro
// engine, so a lower licence never does), they do nothing.
type Producer struct {
	detector *Detector
	coord    *anomaly.Coordinator
	history  History
	logger   *slog.Logger

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// New builds a producer over the server-owned Coordinator. history is the
// stored polls it learns, on Start, which ports were up before a restart.
func New(coord *anomaly.Coordinator, history History, logger *slog.Logger) (*Producer, error) {
	if coord == nil {
		return nil, errNilCoordinator
	}
	if history == nil {
		return nil, errNilHistory
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Producer{detector: NewDetector(), coord: coord, history: history, logger: logger}, nil
}

// Name implements engine.Engine.
func (*Producer) Name() string { return EngineName }

// Start implements engine.Engine. Idempotent.
func (p *Producer) Start(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running {
		return nil
	}
	p.primeSeenUp(ctx)
	loopCtx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.running = true
	p.wg.Add(1)
	go p.maintain(loopCtx)
	return nil
}

// primeSeenUp teaches the detector the ports that were up before this start,
// so one that went down across a restart still raises [DefInterfaceDown]: each
// target's latest stored poll, and every open instance the Coordinator
// restored. The open instance matters once the port has stayed down across
// polls: the latest poll then reads it down, and without the instance the
// detector would stop raising it and Prune would resolve a port still down.
// The poll that triggers detection is stored before it is observed, so this
// reads it at Start and never at detect time.
func (p *Producer) primeSeenUp(ctx context.Context) {
	for _, a := range p.coord.Engine().Snapshot() {
		if a.DefKey == DefInterfaceDown {
			p.detector.MarkSeenUp(a.Subject.ID)
		}
	}
	polls, err := p.history.LatestPerTarget(ctx, sink.KindIfTable)
	if err != nil {
		p.logger.WarnContext(ctx, "snmp anomaly: read stored interface polls failed", "error", err)
		return
	}
	for _, poll := range polls {
		var obs iftable.Observation
		if json.Unmarshal([]byte(poll.PayloadJSON), &obs) != nil {
			continue
		}
		for _, row := range obs.Rows {
			if row.IfOper == ifOperUp {
				p.detector.MarkSeenUp(InterfaceSubject(poll.TargetID, row).ID)
			}
		}
	}
}

// Stop implements engine.Engine: it stops the maintenance loop and flushes the
// last recurrence batch. Safe when never started.
func (p *Producer) Stop(ctx context.Context) error {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return nil
	}
	p.running = false
	p.cancel()
	p.mu.Unlock()
	p.wg.Wait()
	if err := p.coord.Flush(ctx); err != nil {
		p.logger.WarnContext(ctx, "snmp anomaly final flush failed", "error", err)
	}
	return nil
}

func (p *Producer) active() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.running
}

// ObserveSysInfo implements the poller's anomaly hook.
func (p *Producer) ObserveSysInfo(ctx context.Context, obs sysinfo.Observation) {
	if p.active() {
		p.observe(ctx, p.detector.SysInfo(obs), obs.ObservedAt)
	}
}

// ObserveIfTable implements the poller's anomaly hook. A port read up, or
// shut down on purpose, resolves its down instance at once rather than when
// Prune finds it silent.
func (p *Producer) ObserveIfTable(ctx context.Context, obs iftable.Observation, rates []ifrate.Rate) {
	if !p.active() {
		return
	}
	p.observe(ctx, p.detector.IfTable(obs, rates), obs.ObservedAt)
	for _, subject := range Recovered(obs) {
		if _, err := p.coord.ResolveInstance(ctx, DefInterfaceDown, subject, obs.ObservedAt.UTC()); err != nil {
			p.logger.WarnContext(ctx, "snmp anomaly persist (resolve) failed",
				"defKey", DefInterfaceDown, "subject", subject.ID, "error", err)
		}
	}
}

// ObserveHostResources implements the poller's anomaly hook.
func (p *Producer) ObserveHostResources(ctx context.Context, obs hostresources.Observation) {
	if p.active() {
		p.observe(ctx, p.detector.HostResources(obs), obs.ObservedAt)
	}
}

// ObserveSTP implements the poller's anomaly hook.
func (p *Producer) ObserveSTP(ctx context.Context, obs stp.Observation) {
	if p.active() {
		p.observe(ctx, p.detector.STP(obs), obs.ObservedAt)
	}
}

func (p *Producer) observe(ctx context.Context, dets []anomaly.Detection, at time.Time) {
	for _, d := range dets {
		d.Source = anomaly.SourceSNMP
		if err := p.coord.Observe(ctx, d, at.UTC()); err != nil {
			p.logger.WarnContext(ctx, "snmp anomaly persist (observe) failed",
				"defKey", d.DefKey, "subject", d.Subject.ID, "error", err)
		}
	}
}

func (p *Producer) maintain(ctx context.Context) {
	defer p.wg.Done()
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.flushAndPrune(ctx, time.Now().UTC())
		}
	}
}

func (p *Producer) flushAndPrune(ctx context.Context, now time.Time) {
	if err := p.coord.Flush(ctx); err != nil {
		p.logger.WarnContext(ctx, "snmp anomaly persist (flush) failed", "error", err)
	}
	if _, err := p.coord.Prune(ctx, anomaly.SourceSNMP, now.Add(-resolveWindow)); err != nil {
		p.logger.WarnContext(ctx, "snmp anomaly persist (prune) failed", "error", err)
	}
}
