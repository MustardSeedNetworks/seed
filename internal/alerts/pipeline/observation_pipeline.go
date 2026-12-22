package pipeline

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// degradedTickMultiplier is how many scan intervals can elapse
// before a pipeline's Status() reports degraded. Two ticks gives
// the loop one missed tick of grace before paging.
const degradedTickMultiplier = 2

// ObservationPipelineName is the engine identifier.
const ObservationPipelineName = "alert-observation-pipeline"

// observationHighWaterKey is the settings key holding the latest
// ObservedAt the observation pipeline has already processed.
const observationHighWaterKey = "alerts.observation.high_water"

// observationReader is the narrowed surface this pipeline needs.
type observationReader interface {
	List(ctx context.Context, opts observation.ListOptions) ([]*observation.SNMPObservation, error)
	LatestPerTarget(ctx context.Context, kind string) ([]*observation.SNMPObservation, error)
}

// ObservationPipeline consumes the snmp_observations stream, detects
// per-entity state transitions (interface oper up→down, BGP peer
// leaving established, filesystem crossing usage thresholds, spanning-tree
// root and topology changes, routes withdrawn or moved, IP-SLA operations
// failing or crossing their threshold, PoE ports that stop delivering
// power), and emits alerts via the existing alertWriter.
//
// State is tracked in memory per pipeline instance. Restarts lose
// the prior state, so the next observation after a restart re-fires
// an alert if the entity is still in the bad state — bounded by the
// shared suppression window from listener_pipeline.go.
type ObservationPipeline struct {
	obs         observationReader
	alerts      alertWriter
	settings    settingsKV
	logger      *slog.Logger
	now         func() time.Time
	interval    time.Duration
	suppression time.Duration
	replay      bool

	// replayed closes once the start-up replay has finished, failed or
	// been cancelled, or at Start when replay is off.
	replayed   chan struct{}
	replayOnce sync.Once

	mu       sync.Mutex
	started  bool
	stopped  bool
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	suppress SuppressionStore

	// Per-scan status, updated under mu for engine.Reporter.
	lastTickAt time.Time
	lastError  string

	// Previous-state caches. Keyed by entity identifier
	// ("target/ifindex" or "target/peer-ip", etc.). Updated after
	// every observation; the diff drives the alert.
	ifaceState map[string]int            // (target, ifindex) -> last ifOperStatus
	bgpState   map[string]int            // (target, peerAddr) -> last PeerState
	stpState   map[string]stpSnapshot    // target -> last spanning-tree view
	routeState map[string]routeSnapshot  // target -> last routing table
	slaState   map[string]map[int]slaRun // target -> each IP-SLA operation's last run
	poeState   map[string]int            // (target, group, port) -> last pethPsePortDetectionStatus
}

// ObservationConfig wires the pipeline.
type ObservationConfig struct {
	Observations observationReader
	Alerts       alertWriter
	Settings     settingsKV
	Logger       *slog.Logger
	Now          func() time.Time
	Interval     time.Duration
	Suppression  time.Duration

	// Suppressions is the persistence backend; see ListenerConfig.
	Suppressions SuppressionStore

	// DisableReplay skips priming the state caches from each
	// target's latest observations at Start (#1381), so every
	// entity starts with no previous state.
	DisableReplay bool
}

// NewObservationPipeline returns an unstarted pipeline.
func NewObservationPipeline(cfg ObservationConfig) (*ObservationPipeline, error) {
	if cfg.Observations == nil {
		return nil, errors.New("alerts: observation Observations required")
	}
	if cfg.Alerts == nil {
		return nil, errors.New("alerts: observation Alerts writer required")
	}
	if cfg.Settings == nil {
		return nil, errors.New("alerts: observation Settings required")
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.Now == nil {
		cfg.Now = func() time.Time { return time.Now().UTC() }
	}
	if cfg.Interval <= 0 {
		cfg.Interval = defaultInterval
	}
	if cfg.Interval < minInterval {
		cfg.Interval = minInterval
	}
	if cfg.Suppression <= 0 {
		cfg.Suppression = defaultSuppression
	}
	suppress := cfg.Suppressions
	if suppress == nil {
		suppress = newInMemorySuppressionStore()
	}
	return &ObservationPipeline{
		obs:         cfg.Observations,
		alerts:      cfg.Alerts,
		settings:    cfg.Settings,
		logger:      cfg.Logger,
		now:         cfg.Now,
		interval:    cfg.Interval,
		suppression: cfg.Suppression,
		suppress:    suppress,
		replay:      !cfg.DisableReplay,
		replayed:    make(chan struct{}),
		ifaceState:  make(map[string]int),
		bgpState:    make(map[string]int),
		stpState:    make(map[string]stpSnapshot),
		routeState:  make(map[string]routeSnapshot),
		slaState:    make(map[string]map[int]slaRun),
		poeState:    make(map[string]int),
	}, nil
}

// Name implements [engine.Engine].
func (*ObservationPipeline) Name() string { return ObservationPipelineName }

// Status implements [engine.Reporter]. State derives from how long
// it has been since the last scan completed: "ok" within
// degradedTickMultiplier*interval, "degraded" beyond that, and
// "stopped" after Stop has been called.
func (p *ObservationPipeline) Status() engine.Status {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := engine.Status{
		LastTickAt: p.lastTickAt,
		LastError:  p.lastError,
	}
	switch {
	case p.stopped:
		s.State = engine.StateStopped
	case p.lastTickAt.IsZero():
		s.State = engine.StateOK
	case p.now().Sub(p.lastTickAt) > degradedTickMultiplier*p.interval:
		s.State = engine.StateDegraded
	default:
		s.State = engine.StateOK
	}
	return s
}

// Start kicks off the scan loop. Idempotent.
//
// The loop first primes the per-entity state caches from every target's
// latest observation of each kind (#1381). Without this, a restart would
// re-fire every "interface down" alert on the first scan because the state
// cache starts empty and any non-up reading looks like a transition. The
// replay runs in the loop, not here, so start-up does not wait on the
// database (D-SEED-164); [ObservationPipeline.ReplayPending] reports it.
func (p *ObservationPipeline) Start(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.started {
		return nil
	}
	if !p.replay {
		p.finishReplay()
	}
	loopCtx, cancel := context.WithCancel(ctx)
	p.cancel = cancel
	p.started = true
	p.wg.Add(1)
	go p.loop(loopCtx)
	p.logger.InfoContext(ctx, "observation alert pipeline started",
		"interval", p.interval, "replay", p.replay)
	return nil
}

// ReplayPending reports whether the pipeline is running but has not yet
// primed its state, so its first scan is still to come.
func (p *ObservationPipeline) ReplayPending() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.started {
		return false
	}
	select {
	case <-p.replayed:
		return false
	default:
		return true
	}
}

// Replayed is closed once the start-up replay has finished, failed or
// been cancelled.
func (p *ObservationPipeline) Replayed() <-chan struct{} { return p.replayed }

func (p *ObservationPipeline) finishReplay() {
	p.replayOnce.Do(func() { close(p.replayed) })
}

// primeOnce runs the start-up replay the first time the loop starts.
// Replay errors are non-fatal: the worst case is a few spurious alerts on
// the first scan, which suppression then absorbs.
func (p *ObservationPipeline) primeOnce(ctx context.Context) {
	p.replayOnce.Do(func() {
		defer close(p.replayed)
		began := p.now()
		primed, err := p.primeFromHistory(ctx)
		if err != nil {
			p.logger.WarnContext(ctx, "observation pipeline state replay failed",
				"error", err, "primed", primed)
			return
		}
		p.logger.InfoContext(ctx, "observation pipeline state replayed",
			"primed", primed, "took", p.now().Sub(began))
	})
}

// Stop terminates the scan loop. Honors ctx deadline.
func (p *ObservationPipeline) Stop(ctx context.Context) error {
	p.mu.Lock()
	if !p.started {
		p.mu.Unlock()
		return nil
	}
	p.started = false
	p.stopped = true
	if p.cancel != nil {
		p.cancel()
	}
	p.mu.Unlock()

	doneCh := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(doneCh)
	}()
	select {
	case <-doneCh:
	case <-ctx.Done():
		return ctx.Err()
	}
	p.logger.InfoContext(ctx, "observation alert pipeline stopped")
	return nil
}

func (p *ObservationPipeline) loop(ctx context.Context) {
	defer p.wg.Done()
	p.primeOnce(ctx)
	if ctx.Err() != nil {
		return
	}
	t := time.NewTicker(p.interval)
	defer t.Stop()
	if err := p.ScanOnce(ctx); err != nil {
		p.logger.WarnContext(ctx, "observation alert scan failed", "error", err)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := p.ScanOnce(ctx); err != nil {
				p.logger.WarnContext(ctx, "observation alert scan failed", "error", err)
			}
		}
	}
}

// ScanOnce processes one batch across every observation kind that
// has a delta signal; future kinds extend the per-kind dispatch.
func (p *ObservationPipeline) ScanOnce(ctx context.Context) error {
	err := p.scanOnceInner(ctx)
	p.recordScan(err)
	return err
}

// recordScan stamps lastTickAt + lastError for engine.Reporter.
// Called from ScanOnce on every pass; held briefly under mu.
func (p *ObservationPipeline) recordScan(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.lastTickAt = p.now()
	if err != nil {
		p.lastError = err.Error()
		return
	}
	p.lastError = ""
}

func (p *ObservationPipeline) scanOnceInner(ctx context.Context) error {
	since, err := p.loadHighWater(ctx)
	if err != nil {
		return fmt.Errorf("load high-water: %w", err)
	}

	var maxObservedAt time.Time
	failed := false
	alertsEmitted := 0
	for _, kind := range observationKinds() {
		count, kindMax, kindErr := p.scanKind(ctx, kind, since)
		if kindErr != nil {
			p.logger.WarnContext(ctx, "observation alert kind failed",
				"kind", kind, "error", kindErr)
			failed = true
			continue
		}
		alertsEmitted += count
		if kindMax.After(maxObservedAt) {
			maxObservedAt = kindMax
		}
	}
	p.logger.DebugContext(ctx, "observation alert pass",
		"alerts", alertsEmitted, "max_observed_at", maxObservedAt)

	// A kind that failed to list may hold rows the empty ones do not.
	if maxObservedAt.IsZero() && !failed {
		maxObservedAt = observation.AfterEmptyScan(since, p.now())
	}
	if !maxObservedAt.IsZero() {
		if saveErr := p.saveHighWater(ctx, maxObservedAt); saveErr != nil {
			return fmt.Errorf("save high-water: %w", saveErr)
		}
	}
	return nil
}

// observationKinds enumerates the kinds with delta signals.
// Declared as a function (not a global) for lint compatibility +
// to keep adding kinds a one-line edit.
func observationKinds() []string {
	return []string{"if_table", "bgp4_mib", "stp", "routing", "ip_sla", "poe"}
}

// state map accessors keep the lock surface narrow.
func (p *ObservationPipeline) lookupIface(key string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ifaceState[key]
}

func (p *ObservationPipeline) recordIface(key string, oper int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.ifaceState[key] = oper
}

func (p *ObservationPipeline) lookupBGP(key string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.bgpState[key]
}

func (p *ObservationPipeline) recordBGP(key string, state int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.bgpState[key] = state
}

func (p *ObservationPipeline) loadHighWater(ctx context.Context) (time.Time, error) {
	raw, err := p.settings.GetWithDefault(ctx, observationHighWaterKey, "")
	if err != nil {
		return time.Time{}, err
	}
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse high-water %q: %w", raw, err)
	}
	return parsed, nil
}

func (p *ObservationPipeline) saveHighWater(ctx context.Context, t time.Time) error {
	return p.settings.Set(ctx, observationHighWaterKey, t.UTC().Format(time.RFC3339Nano))
}
