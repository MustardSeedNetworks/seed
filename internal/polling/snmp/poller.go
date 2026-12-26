package snmp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/engine"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/scheduler"
)

// ErrCollectorNotRegistered is returned when a target's collector
// chain references a collector that no implementation has registered
// for. The chain entry is skipped (logged warn) but the rest of the
// chain runs.
var ErrCollectorNotRegistered = errors.New("collector not registered")

// ErrNotRunning is returned by PollNow when the poller has not started: below
// Starter the engine is never registered, and without a keyring it is never
// built.
var ErrNotRunning = errors.New("snmp poller is not running")

// ErrResting is returned by PollNow for a target that is not to be asked now.
var ErrResting = errors.New("the polling target rests")

// PollerStorage is the narrowed surface the Poller needs from the
// database layer. Tests inject a fake.
type PollerStorage interface {
	// ListEnabled is the scheduler's own read: enabled targets across every
	// client. It is deliberately separate from the management seam, which
	// cannot cross a tenant boundary — the poller runs on behalf of the
	// system, not of a caller, and that difference is now in the method name
	// rather than in an empty-string argument.
	ListEnabled(ctx context.Context) ([]*polling.Target, error)
	UpdateLastPoll(ctx context.Context, clientID, id, status, errMsg string) error
}

// pollerScheduler is the narrowed scheduler surface for tests.
type pollerScheduler interface {
	Register(j scheduler.Job)
	Unregister(id string) bool
	Start(ctx context.Context)
	Stop()
}

// Poller orchestrates per-target SNMP polling. On Start it loads
// every enabled target, registers one scheduler.Job per target,
// and the scheduler dispatches the per-target collector chain at
// each target's configured cadence.
type Poller struct {
	logger      *slog.Logger
	storage     PollerStorage
	scheduler   pollerScheduler
	credentials *CredentialResolver

	mu         sync.RWMutex
	collectors map[string]Collector

	// rests reports whether a target is not to be asked now, from memory; nil if none does.
	rests func(*polling.Target) bool

	pollsMu sync.Mutex
	polls   map[*poll]struct{} // those under way

	runMu   sync.Mutex
	started bool
	stopped bool
	// registered mirrors what the scheduler holds, keyed by job ID, so
	// Reload can diff the table against the live set instead of
	// re-registering everything on every API change.
	registered map[string]*targetJob

	statusMu      sync.Mutex
	lastChainAt   time.Time
	lastChainErr  string
	inflightCount int
}

// NewPoller returns an unstarted Poller. Pass nil logger to use
// [slog.Default].
//
// A poller built without SetCredentialResolver cannot authenticate and will
// refuse every target rather than polling it unauthenticated.
func NewPoller(storage PollerStorage, sched pollerScheduler, logger *slog.Logger) *Poller {
	if logger == nil {
		logger = slog.Default()
	}
	return &Poller{
		logger:     logger,
		storage:    storage,
		scheduler:  sched,
		collectors: make(map[string]Collector),
		polls:      make(map[*poll]struct{}),
	}
}

// SetRests sets what reports whether a target is not to be asked now. It is called before
// each poll. When its answer may have changed, call EndResting.
func (p *Poller) SetRests(rests func(*polling.Target) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rests = rests
}

func (p *Poller) resting(target *polling.Target) bool {
	p.mu.RLock()
	rests := p.rests
	p.mu.RUnlock()
	return rests != nil && rests(target)
}

// poll is one run of a target's collector chain.
type poll struct {
	target *polling.Target
	cancel context.CancelFunc
}

// begin notes a poll of target, which endPolls can end from now on.
func (p *Poller) begin(ctx context.Context, target *polling.Target) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	underWay := &poll{target: target, cancel: cancel}
	p.pollsMu.Lock()
	defer p.pollsMu.Unlock()
	p.polls[underWay] = struct{}{}
	return ctx, func() {
		p.pollsMu.Lock()
		defer p.pollsMu.Unlock()
		delete(p.polls, underWay)
		cancel()
	}
}

// endPolls ends the polls under way of the targets that which reports.
func (p *Poller) endPolls(which func(*polling.Target) bool) {
	p.pollsMu.Lock()
	defer p.pollsMu.Unlock()
	for underWay := range p.polls {
		if which(underWay.target) {
			underWay.cancel()
		}
	}
}

// EndResting ends the polls under way of targets that rest. It needs no storage, so that
// they end even if that does not answer.
func (p *Poller) EndResting() { p.endPolls(p.resting) }

// SetCredentialResolver supplies the resolver used to decrypt each target's
// credentials at poll time. Without it every poll fails closed.
func (p *Poller) SetCredentialResolver(r *CredentialResolver) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.credentials = r
}

// RegisterCollector adds a Collector. Replaces any prior collector
// registered with the same Name.
func (p *Poller) RegisterCollector(c Collector) {
	if c == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.collectors[c.Name()] = c
}

// Name returns "snmp-poller". Implements [engine.Engine] so the
// poller registers in the lifecycle registry alongside the probe +
// retention engines.
func (*Poller) Name() string { return "snmp-poller" }

// Status implements [engine.Reporter]. The poller doesn't have a
// single "tick" — collectors run per-target on independent schedules
// — so LastTickAt reports the most recent chain completion across
// all targets, and Inflight reports how many chains are in flight
// right now. State is "stopped" after Stop(), otherwise always "ok"
// (degraded would need a per-target SLA the registry doesn't track).
func (p *Poller) Status() engine.Status {
	p.statusMu.Lock()
	lastAt := p.lastChainAt
	lastErr := p.lastChainErr
	inflight := p.inflightCount
	p.statusMu.Unlock()

	p.runMu.Lock()
	stopped := p.stopped
	p.runMu.Unlock()

	s := engine.Status{
		LastTickAt: lastAt,
		LastError:  lastErr,
		Inflight:   inflight,
	}
	if stopped {
		s.State = engine.StateStopped
	} else {
		s.State = engine.StateOK
	}
	return s
}

// recordChainStart bumps the inflight counter when a target's
// collector chain kicks off.
func (p *Poller) recordChainStart() {
	p.statusMu.Lock()
	defer p.statusMu.Unlock()
	p.inflightCount++
}

// recordChainEnd decrements inflight and, unless the chain was abandoned,
// stamps its completion time + error.
func (p *Poller) recordChainEnd(ctx context.Context, err error) {
	p.statusMu.Lock()
	defer p.statusMu.Unlock()
	p.inflightCount--
	if abandoned(ctx, err) {
		return
	}
	p.lastChainAt = time.Now().UTC()
	if err != nil {
		p.lastChainErr = err.Error()
		return
	}
	p.lastChainErr = ""
}

// Start loads all enabled polling_targets and registers one job
// per target with the scheduler. Idempotent.
func (p *Poller) Start(ctx context.Context) error {
	p.runMu.Lock()
	defer p.runMu.Unlock()

	if p.started {
		return nil
	}

	targets, err := p.storage.ListEnabled(ctx)
	if err != nil {
		return err
	}

	p.registered = make(map[string]*targetJob, len(targets))
	for _, t := range targets {
		p.registerLocked(t)
	}

	p.scheduler.Start(ctx)
	p.started = true
	p.logger.InfoContext(ctx, "snmp poller started",
		"targets", len(p.registered),
		"collectors", len(p.collectors),
	)
	return nil
}

// Reload re-reads the enabled targets and brings the scheduler in line:
// targets that appeared are registered, targets that disappeared or were
// disabled are unregistered, and targets whose polling identity changed
// (address, version, credentials, interval, chain) are re-registered so
// the next run uses the new values. Before this, the poller read the
// table once at Start and an operator who added a target through the API
// waited for a restart that nothing told them was needed (seed#2452).
// A poller that has not started has nothing to reconcile.
func (p *Poller) Reload(ctx context.Context) error {
	p.runMu.Lock()
	defer p.runMu.Unlock()

	if !p.started {
		return nil
	}

	targets, err := p.storage.ListEnabled(ctx)
	if err != nil {
		return err
	}

	desired := make(map[string]*polling.Target, len(targets))
	for _, t := range targets {
		desired[targetJobID(t.ID)] = t
	}

	added, removed, changed := 0, 0, 0
	for id, current := range p.registered {
		want, ok := desired[id]
		switch {
		case !ok:
			p.unregisterLocked(id)
			removed++
		case pollingIdentityChanged(current.target, want):
			p.unregisterLocked(id)
			p.registerLocked(want)
			changed++
		}
	}
	for id, t := range desired {
		if _, ok := p.registered[id]; !ok {
			p.registerLocked(t)
			added++
		}
	}

	p.logger.InfoContext(ctx, "snmp poller reloaded targets",
		"registered", len(p.registered), "added", added, "removed", removed, "changed", changed)
	return nil
}

func targetJobID(targetID string) string {
	return "snmp:" + targetID
}

func (p *Poller) registerLocked(t *polling.Target) {
	job := &targetJob{poller: p, target: t}
	p.scheduler.Register(job)
	p.registered[job.ID()] = job
}

// unregisterLocked also ends a poll that is under way: the target may be another device's
// address now.
func (p *Poller) unregisterLocked(id string) {
	p.scheduler.Unregister(id)
	job := p.registered[id]
	job.removed.Store(true)
	p.endPolls(func(target *polling.Target) bool { return target == job.target })
	delete(p.registered, id)
}

// pollingIdentityChanged reports whether an update to a target changes
// what, how or where the job polls. Name and status columns do not.
func pollingIdentityChanged(a, b *polling.Target) bool {
	return a.IPAddress != b.IPAddress ||
		a.SNMPVersion != b.SNMPVersion ||
		a.CredentialsID != b.CredentialsID ||
		a.PollIntervalSec != b.PollIntervalSec ||
		a.Found != b.Found || a.Network != b.Network ||
		a.Superseded != b.Superseded || a.Unmatchable != b.Unmatchable ||
		!slices.Equal(a.CollectorChain, b.CollectorChain)
}

// Stop unregisters all jobs and stops the scheduler.
func (p *Poller) Stop(ctx context.Context) error {
	p.runMu.Lock()
	defer p.runMu.Unlock()

	if !p.started {
		return nil
	}

	for id := range p.registered {
		p.scheduler.Unregister(id)
	}
	p.registered = nil
	p.scheduler.Stop()
	p.started = false
	p.stopped = true
	p.logger.InfoContext(ctx, "snmp poller stopped")
	return nil
}

// PollNow runs target's collector chain once, outside its schedule, and
// records the outcome exactly as a scheduled poll does. It is the operator's
// "Test target", so the target need not be enabled: testing a paused target
// before switching it on is the point. One that rests is refused with ErrResting.
func (p *Poller) PollNow(ctx context.Context, target *polling.Target) error {
	p.runMu.Lock()
	running := p.started
	p.runMu.Unlock()
	if !running {
		return ErrNotRunning
	}
	return p.Ask(ctx, target, func(ctx context.Context) error {
		p.runChain(ctx, target)
		return nil
	})
}

// Ask runs ask, which sends to target, unless target rests: then it returns ErrResting.
// The context of ask ends when target comes to rest. It needs no running poller.
func (p *Poller) Ask(ctx context.Context, target *polling.Target, ask func(context.Context) error) error {
	ctx, end := p.begin(ctx, target)
	defer end()
	if p.resting(target) {
		return ErrResting
	}
	return ask(ctx)
}

// runChain walks the target's collector chain. Each collector is
// invoked sequentially; failures are logged and the chain
// continues. After the chain runs, last_status / last_error /
// last_polled_at are recorded.
func (p *Poller) runChain(ctx context.Context, target *polling.Target) {
	p.recordChainStart()

	wt := wireTarget(target)
	var firstErr error
	defer func() { p.recordChainEnd(ctx, firstErr) }()
	answered := 0
	var failures []error

	// Resolve before running any collector. A target whose credentials cannot be
	// decrypted is misconfigured, and polling it unauthenticated would either
	// fail obscurely or reach a device on a default community.
	creds, credErr := p.credentialsForTarget(ctx, target)
	if credErr != nil {
		p.logger.ErrorContext(ctx, "snmp poller: credentials unresolved, skipping target",
			"target_id", target.ID, "error", credErr)
		firstErr = credErr
		p.recordPollOutcome(ctx, target, 0, []error{credErr})
		return
	}
	for _, name := range target.CollectorChain {
		p.mu.RLock()
		c, ok := p.collectors[name]
		p.mu.RUnlock()

		if !ok {
			p.logger.WarnContext(ctx, "snmp poller: collector not registered, skipping",
				"target_id", target.ID, "collector", name)
			if firstErr == nil {
				firstErr = ErrCollectorNotRegistered
			}
			failures = append(failures, fmt.Errorf("%s: %w", name, ErrCollectorNotRegistered))
			continue
		}

		if err := c.Collect(ctx, wt, creds); err != nil {
			p.logger.WarnContext(ctx, "snmp poller: collector failed",
				"target_id", target.ID, "collector", name, "error", err)
			if firstErr == nil {
				firstErr = err
			}
			failures = append(failures, err)
			continue
		}
		answered++
	}

	p.recordPollOutcome(ctx, target, answered, failures)
}

// recordPollOutcome writes last_status / last_error for a target from how many
// collectors answered and every failure. Shared by the normal chain exit and
// the credential-failure path, so an unpollable target surfaces its reason to
// the operator instead of just going quiet. last_error names every failed
// collector, not only the first, so a partial poll says what is missing.
func (p *Poller) recordPollOutcome(ctx context.Context, target *polling.Target, answered int, failures []error) {
	if abandoned(ctx, errors.Join(failures...)) {
		return
	}
	status := polling.StatusOK
	msgs := make([]string, len(failures))
	for i, f := range failures {
		msgs[i] = f.Error()
	}
	errMsg := strings.Join(msgs, "; ")
	switch {
	case len(failures) == 0:
	case answered > 0:
		status = polling.StatusPartial
	default:
		status = polling.StatusError
	}
	// A poll cut short by its deadline still has an outcome to record.
	ctx = context.WithoutCancel(ctx)
	if updErr := p.storage.UpdateLastPoll(ctx, target.ClientID, target.ID, status, errMsg); updErr != nil {
		p.logger.WarnContext(ctx, "snmp poller: update last_poll failed",
			"target_id", target.ID, "error", updErr)
	}
}

// abandoned reports whether a poll failed because its context was cancelled:
// the poller stopping, or the operator's "Test target" request going away.
// That failure says nothing about the device, so it is not the target's
// outcome (seed#3204). A deadline is: the device was too slow to answer.
func abandoned(ctx context.Context, pollErr error) bool {
	return pollErr != nil && errors.Is(ctx.Err(), context.Canceled)
}

// credentialsForTarget resolves the decrypted credentials for a polling target.
//
// With no resolver configured the poller cannot authenticate to anything, so it
// reports that rather than handing collectors empty credentials — which is what
// it used to do, silently.
func (p *Poller) credentialsForTarget(ctx context.Context, target *polling.Target) (ResolvedCredentials, error) {
	p.mu.RLock()
	resolver := p.credentials
	p.mu.RUnlock()

	if resolver == nil {
		return ResolvedCredentials{}, fmt.Errorf(
			"%w: no credential resolver configured", ErrCredentialsUnresolved)
	}
	return resolver.Resolve(ctx, target)
}

// wireTarget converts a polling.Target into the Target shape that
// Collectors consume.
func wireTarget(t *polling.Target) Target {
	return Target{
		ID:              t.ID,
		ClientID:        t.ClientID,
		Name:            t.Name,
		IPAddress:       t.IPAddress,
		SNMPVersion:     t.SNMPVersion,
		CredentialsID:   t.CredentialsID,
		PollIntervalSec: t.PollIntervalSec,
		CollectorChain:  t.CollectorChain,
		Enabled:         t.Enabled,
		LastPolledAt:    t.LastPolledAt,
		LastStatus:      t.LastStatus,
		LastError:       t.LastError,
	}
}

// targetJob is the scheduler.Job adapter for a single polling
// target. Implements scheduler.Job by reaching into the poller for
// dispatch.
type targetJob struct {
	poller  *Poller
	target  *polling.Target
	removed atomic.Bool // not to be polled any more

	// mu guards lastRun: the scheduler reads it from its tick loop while Run
	// writes it on the job's own goroutine.
	mu      sync.Mutex
	lastRun time.Time
}

// ID is the scheduler key for this target.
func (j *targetJob) ID() string {
	return targetJobID(j.target.ID)
}

// NextRun returns now on first call, then lastRun + interval.
func (j *targetJob) NextRun(now time.Time) time.Time {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.lastRun.IsZero() {
		return now
	}
	return j.lastRun.Add(time.Duration(j.target.PollIntervalSec) * time.Second)
}

// Run dispatches the target's collector chain, until the target is removed or rests. One
// that rests stays due, so that it is polled as soon as it does not.
func (j *targetJob) Run(ctx context.Context) error {
	ctx, end := j.poller.begin(ctx, j.target) // before the checks, so that none is missed
	defer end()
	if j.removed.Load() || j.poller.resting(j.target) {
		return nil
	}

	j.mu.Lock()
	j.lastRun = time.Now().UTC()
	j.mu.Unlock()
	j.poller.runChain(ctx, j.target)
	return nil
}
