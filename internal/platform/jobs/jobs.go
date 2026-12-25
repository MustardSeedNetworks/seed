// Package jobs is seed's unified async job runner (ADR-0005).
//
// Every long-running operation — speedtest, iperf, discovery scan, vuln scan,
// survey, traceroute, pipeline — used to reinvent run/status/cancel/progress as
// its own pair of endpoints. This package collapses them into one model: a Job
// of some Kind, advanced through a fixed lifecycle by a registered Handler, with
// uniform cancellation, progress, and result capture. The HTTP surface
// (POST /jobs, GET /jobs/{id}, DELETE /jobs/{id}, the single SSE stream) and the
// refactor of the real long-ops into job kinds are layered on separately; this
// is the in-memory core.
//
// Lifecycle:
//
//	queued ──▶ running ──▶ succeeded   (handler returned nil error)
//	                  └──▶ failed      (handler returned an error or panicked)
//	                  └──▶ cancelled   (Cancel or shutdown, handler observed ctx)
//
// Semantics:
//   - Bounded concurrency with a hard cap. Submit rejects with ErrAtCapacity
//     once the cap of active (queued or running) jobs is reached — appliance
//     backpressure, never an unbounded queue. ErrAtCapacity is the 503 signal.
//   - Cancellation via context: Cancel cancels the job's context; a well-behaved
//     Handler observes ctx.Done() and returns, landing the job in cancelled.
//   - Progress reporting: a Handler calls its report callback with a fraction in
//     [0,1]; the value is clamped and visible through Get. A DetailedHandler
//     also reports a structured Detail (what it is doing and what it has
//     measured so far). Both are published on the job's running topic at most
//     every progressPublishInterval, and neither is persisted.
//   - Result capture: a Handler's return value becomes Job.Result on success.
//   - Panic isolation: a panicking Handler fails just that job (recovered and
//     logged) without crashing the runner.
//   - State-change facts: every transition publishes a JobEvent on the events
//     bus, so the frontend can follow one job/event stream.
//   - Retention: terminal jobs are kept in memory until Cleanup removes those
//     older than the configured retention window (driven by the scheduler).
//
// Durability is optional via Config.Store (Phase 5c): when set, the runner
// write-throughs each state transition and reads through on a Get miss, and
// Recover reconciles jobs left in-flight by a previous process at startup. With
// no store the runner is in-memory only — the correct fail-cleanly v1 (ADR-0005).
package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/platform/events"
)

// progressPublishInterval is the shortest gap between two progress events of
// one job, so a handler reporting on every sample cannot flood the stream.
const progressPublishInterval = 250 * time.Millisecond

// defaultMaxConcurrent bounds in-flight jobs when Config leaves it unset. Sized
// for an appliance: enough parallelism for independent scans, low enough that
// overload is rejected rather than thrashing.
const defaultMaxConcurrent = 8

// State is a point in a job's lifecycle.
type State string

// The five lifecycle states (ADR-0005). queued and running are active; the rest
// are terminal.
const (
	StateQueued    State = "queued"
	StateRunning   State = "running"
	StateSucceeded State = "succeeded"
	StateFailed    State = "failed"
	StateCancelled State = "cancelled"
)

// Sentinel errors returned by the runner. Callers match with [errors.Is]; the
// HTTP layer maps ErrAtCapacity to 503, ErrNotFound to 404, ErrUnknownKind to
// 400, ErrClosed to 503.
var (
	ErrAtCapacity  = errors.New("jobs: runner at capacity")
	ErrUnknownKind = errors.New("jobs: unknown job kind")
	ErrNotFound    = errors.New("jobs: job not found")
	ErrClosed      = errors.New("jobs: runner closed")
	errPanic       = errors.New("jobs: handler panicked")
)

// Topic returns the events-bus topic a state change is published on, e.g.
// "job.running". Subscribers register per state.
func Topic(s State) string { return "job." + string(s) }

// States returns the five lifecycle states in canonical order. A consumer that
// must observe every transition — an SSE bridge, an audit sink — subscribes to
// Topic(s) for each, rather than hardcoding the set at the call site.
func States() []State {
	return []State{StateQueued, StateRunning, StateSucceeded, StateFailed, StateCancelled}
}

// Job is an immutable snapshot of a unit of work. Get and JobEvent hand out
// copies; mutating one never affects the runner's state.
type Job struct {
	ID   string
	Kind string
	// ClientID is the client that owns the job, or empty for a job no client
	// owns; see VisibleTo.
	ClientID string
	State    State
	Progress float64 // fraction in [0,1]
	Result   any     // set on success; nil otherwise
	// Err, ErrCode and ErrHint are set only when State is failed: what
	// happened, its closed-set code (roots apierr, ADR-0006) and the
	// operator's next step. The cause behind them is logged, never stored.
	Err     string
	ErrCode string
	ErrHint string
	// Detail is a running job's structured progress, as its kind reports it:
	// for example the phase it is in and the value it is measuring. Nil when
	// the kind reports none, and cleared when the job ends: the result is
	// what remains. Not persisted.
	Detail any
}

// VisibleTo reports whether a job is clientID's to see or cancel: a job no
// client owns is everyone's, an owned one only its client's. A caller with no
// client ("") sees only unowned jobs.
func (j Job) VisibleTo(clientID string) bool {
	return j.ClientID == "" || j.ClientID == clientID
}

// JobEvent is the domain fact published on every state change. It carries a
// snapshot of the job as of that transition.
type JobEvent struct {
	Job Job
}

// Topic routes the event by the job's new state, e.g. "job.succeeded".
func (e JobEvent) Topic() string { return Topic(e.Job.State) }

// Store is the durable backing for jobs (ADR-0005, Phase 5c). The Runner
// write-throughs a snapshot on every state transition and falls back to it on a
// Get miss, so a job survives a restart. nil disables persistence — the
// in-memory map stays the source of truth for active jobs (the fail-cleanly v1).
// Progress ticks are deliberately not persisted (too frequent); only state
// changes are. Implementations must be safe for concurrent use.
type Store interface {
	// Save persists the current snapshot of j (upsert by ID). Best-effort from
	// the Runner's perspective: a Save error is logged, never fails the job.
	Save(ctx context.Context, j Job) error
	// Load returns the persisted job and whether it exists for clientID, see
	// Job.VisibleTo.
	Load(ctx context.Context, clientID, id string) (Job, bool, error)
	// MarkInterrupted transitions every persisted non-terminal job (queued or
	// running) to failed — called once at startup via Recover, since a restart's
	// lost handler goroutines can't resume them. Returns the count transitioned.
	MarkInterrupted(ctx context.Context) (int, error)
	// LatestSucceeded returns the most recently completed succeeded job of kind
	// that clientID may see (its own, or one no client owns), and whether one
	// exists.
	LatestSucceeded(ctx context.Context, kind, clientID string) (Job, bool, error)
}

// Handler executes one job of a kind. It receives a context cancelled when the
// job is cancelled or the runner shuts down, the submit-time params, and a
// report callback for progress in [0,1]. Its return value becomes Job.Result; a
// non-nil error fails the job. A well-behaved handler returns promptly once ctx
// is done.
type Handler func(ctx context.Context, params any, report func(float64)) (any, error)

// DetailedHandler is a Handler that also reports a structured Detail through
// detail, for a kind whose progress a fraction cannot say (a speed test's
// phase and the rate it is measuring). Register it with RegisterDetailed.
type DetailedHandler func(
	ctx context.Context, params any, report func(float64), detail func(any),
) (any, error)

// Config tunes a Runner. The zero value is valid: an 8-job cap, zero
// retention (terminal jobs are eligible for Cleanup immediately), and no
// persistence.
type Config struct {
	// MaxConcurrent caps active (queued or running) jobs. <= 0 uses the default.
	MaxConcurrent int
	// Retention is how long a terminal job is kept before Cleanup may remove it.
	Retention time.Duration
	// Store, when non-nil, durably backs the runner: snapshots are written
	// through on each state transition and read on a Get miss. nil keeps the
	// in-memory-only fail-cleanly behavior.
	Store Store
	// Hold, when non-nil, is asked before a job of kind is accepted. An error
	// refuses the job and is returned from Submit; otherwise release is called
	// once the job reaches a terminal state. The daemon uses it to hold the
	// update run lock for the runs an update must not interrupt.
	Hold func(kind string) (release func(), err error)
}

// Runner schedules and tracks jobs. The zero value is not usable; call New. A
// Runner is safe for concurrent use.
type Runner struct {
	bus       *events.Bus
	logger    *slog.Logger
	store     Store // nil when persistence is disabled
	hold      func(kind string) (func(), error)
	cap       int
	retention time.Duration

	mu       sync.Mutex
	handlers map[string]DetailedHandler
	jobs     map[string]*entry
	active   int
	closed   bool
	wg       sync.WaitGroup
}

// entry is a job's mutable state behind the runner's mutex. The job snapshot,
// its cancel func, and bookkeeping all live here; nothing outside this file
// touches it without holding Runner.mu.
type entry struct {
	job         Job
	cancel      context.CancelFunc
	release     func()    // ends the job's Hold; a no-op without one
	cancelled   bool      // a cancel was requested (vs. a plain handler error)
	completedAt time.Time // when it reached a terminal state; zero while active
	published   time.Time // when its last progress event went out
	trailing    bool      // a progress event is scheduled for the end of the interval
}

// New returns a runner that publishes state changes to bus and logs handler
// panics to logger. bus and logger must be non-nil.
func New(bus *events.Bus, logger *slog.Logger, cfg Config) *Runner {
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = defaultMaxConcurrent
	}
	return &Runner{
		bus:       bus,
		logger:    logger,
		store:     cfg.Store,
		hold:      cfg.Hold,
		cap:       cfg.MaxConcurrent,
		retention: cfg.Retention,
		handlers:  make(map[string]DetailedHandler),
		jobs:      make(map[string]*entry),
	}
}

// Register binds a handler to a job kind. It must be called before Submit of
// that kind (typically at boot). Re-registering a kind, an empty kind, or a nil
// handler is an error.
func (r *Runner) Register(kind string, h Handler) error {
	if h == nil {
		return errors.New("jobs: nil handler")
	}
	return r.RegisterDetailed(kind, func(
		ctx context.Context, params any, report func(float64), _ func(any),
	) (any, error) {
		return h(ctx, params, report)
	})
}

// RegisterDetailed binds a handler that reports a structured Detail to a job
// kind, on the same terms as Register.
func (r *Runner) RegisterDetailed(kind string, h DetailedHandler) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return ErrClosed
	}
	if kind == "" {
		return errors.New("jobs: empty kind")
	}
	if h == nil {
		return errors.New("jobs: nil handler")
	}
	if _, dup := r.handlers[kind]; dup {
		return fmt.Errorf("jobs: kind %q already registered", kind)
	}
	r.handlers[kind] = h
	return nil
}

// Kinds returns every registered job kind, sorted.
func (r *Runner) Kinds() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Sorted(maps.Keys(r.handlers))
}

// Submit enqueues a job of kind with params that no client owns and returns
// its id; see SubmitFor.
func (r *Runner) Submit(kind string, params any) (string, error) {
	return r.SubmitFor("", kind, params)
}

// SubmitFor enqueues a job of kind with params, owned by clientID, and returns
// its id. It rejects with ErrUnknownKind if no handler is registered,
// ErrAtCapacity if the concurrency cap is reached, ErrClosed after shutdown,
// or the error Config.Hold refused the kind with. The job runs
// asynchronously.
func (r *Runner) SubmitFor(clientID, kind string, params any) (string, error) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return "", ErrClosed
	}
	h, ok := r.handlers[kind]
	if !ok {
		r.mu.Unlock()
		return "", fmt.Errorf("%w: %q", ErrUnknownKind, kind)
	}
	if r.active >= r.cap {
		r.mu.Unlock()
		return "", ErrAtCapacity
	}
	release := func() {}
	if r.hold != nil {
		held, err := r.hold(kind)
		if err != nil {
			r.mu.Unlock()
			return "", err
		}
		release = held
	}

	id := uuid.New().String()
	ctx, cancel := context.WithCancel(context.Background())
	e := &entry{
		job:     Job{ID: id, Kind: kind, ClientID: clientID, State: StateQueued},
		cancel:  cancel,
		release: release,
	}
	r.jobs[id] = e
	r.active++
	r.wg.Add(1)
	snap := e.job
	r.mu.Unlock()

	r.bus.Publish(JobEvent{Job: snap})
	r.persist(snap)
	go r.execute(ctx, e, h, params)
	return id, nil
}

// Get returns a snapshot of a job that no client owns; see GetFor.
func (r *Runner) Get(id string) (Job, bool) {
	return r.GetFor("", id)
}

// GetFor returns a snapshot of the job and whether it exists. Another client's
// job is answered as one that does not, see Job.VisibleTo. Active and recently
// terminal jobs are served from memory; on a miss it falls back to the durable
// store (if configured), so a job that completed before the last restart, or
// was evicted by Cleanup but not yet by retention, is still retrievable.
func (r *Runner) GetFor(clientID, id string) (Job, bool) {
	r.mu.Lock()
	e, ok := r.jobs[id]
	if ok {
		snap := e.job
		r.mu.Unlock()
		if !snap.VisibleTo(clientID) {
			return Job{}, false
		}
		return snap, true
	}
	r.mu.Unlock()

	if r.store == nil {
		return Job{}, false
	}
	j, found, err := r.store.Load(context.Background(), clientID, id)
	if err != nil {
		r.logger.ErrorContext(context.Background(), "load job from store", "job", id, "err", err)
		return Job{}, false
	}
	return j, found
}

// LatestSucceeded returns the most recently completed succeeded job of kind
// that clientID may see: the last result a card shows before it runs again.
// With a store it reads the store, which holds every job the memory does and
// those before the last restart; without one it scans memory.
func (r *Runner) LatestSucceeded(kind, clientID string) (Job, bool) {
	if r.store != nil {
		j, found, err := r.store.LatestSucceeded(context.Background(), kind, clientID)
		if err != nil {
			r.logger.ErrorContext(context.Background(), "load latest job from store",
				"kind", logsafe.String(kind), "err", logsafe.Err(err))
			return Job{}, false
		}
		return j, found
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var (
		latest *entry
		found  bool
	)
	for _, e := range r.jobs {
		if e.job.Kind != kind || e.job.State != StateSucceeded || !e.job.VisibleTo(clientID) {
			continue
		}
		if !found || e.completedAt.After(latest.completedAt) {
			latest, found = e, true
		}
	}
	if !found {
		return Job{}, false
	}
	return latest.job, true
}

// Cancel requests cancellation of a job, cancelling its context so a
// well-behaved handler unwinds into the cancelled state. It is idempotent:
// cancelling a terminal or already-cancelling job is a no-op. An unknown id
// returns ErrNotFound.
func (r *Runner) Cancel(id string) error {
	r.mu.Lock()
	e, ok := r.jobs[id]
	if !ok {
		r.mu.Unlock()
		return ErrNotFound
	}
	if e.job.State.Terminal() {
		r.mu.Unlock()
		return nil
	}
	e.cancelled = true
	cancel := e.cancel
	r.mu.Unlock()

	cancel()
	return nil
}

// Cleanup removes terminal jobs whose age exceeds the retention window and
// returns the count removed. It is intended to be driven by the scheduler on a
// retention tick; active jobs are never removed.
func (r *Runner) Cleanup() int {
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	removed := 0
	for id, e := range r.jobs {
		if e.job.State.Terminal() && now.Sub(e.completedAt) >= r.retention {
			delete(r.jobs, id)
			removed++
		}
	}
	return removed
}

// Close stops accepting new jobs, cancels every in-flight job, and waits for
// their handlers to return. It returns nil once drained, or ctx.Err() if ctx is
// cancelled first. Close is idempotent.
func (r *Runner) Close(ctx context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	cancels := make([]context.CancelFunc, 0, len(r.jobs))
	for _, e := range r.jobs {
		if !e.job.State.Terminal() {
			e.cancelled = true
			cancels = append(cancels, e.cancel)
		}
	}
	r.mu.Unlock()

	for _, cancel := range cancels {
		cancel()
	}

	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// execute runs a job's handler to completion and records the terminal state.
func (r *Runner) execute(ctx context.Context, e *entry, h DetailedHandler, params any) {
	defer r.wg.Done()
	defer e.release()
	defer e.cancel()

	r.transition(e, func(j *Job) { j.State = StateRunning })

	report := func(p float64) { r.progress(e, func(j *Job) { j.Progress = clamp(p) }) }
	detail := func(d any) { r.progress(e, func(j *Job) { j.Detail = d }) }

	result, err := safeRun(ctx, r.logger, h, params, report, detail)
	r.finish(e, result, err)
}

// progress applies a progress update to a running job and publishes it. Within
// progressPublishInterval of the last progress event it schedules one event for
// the end of the interval instead, carrying whatever the job reports by then,
// so the latest update always goes out and the stream never floods.
func (r *Runner) progress(e *entry, mutate func(*Job)) {
	r.mu.Lock()
	if e.job.State != StateRunning {
		r.mu.Unlock()
		return
	}
	mutate(&e.job)
	wait := progressPublishInterval - time.Since(e.published)
	if wait > 0 {
		if !e.trailing {
			e.trailing = true
			time.AfterFunc(wait, func() { r.publishProgress(e) })
		}
		r.mu.Unlock()
		return
	}
	e.published = time.Now()
	snap := e.job
	r.mu.Unlock()

	r.bus.Publish(JobEvent{Job: snap})
}

// publishProgress sends a job's scheduled progress event, unless the job has
// ended in the meantime: its terminal event already carries the final state.
// It publishes under the lock, since it runs on a timer: the job could end in
// between, and its terminal event has to be the last one.
func (r *Runner) publishProgress(e *entry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	e.trailing = false
	if e.job.State != StateRunning {
		return
	}
	e.published = time.Now()
	r.bus.Publish(JobEvent{Job: e.job})
}

// finish records a job's terminal state, frees its slot, and publishes the fact.
func (r *Runner) finish(e *entry, result any, err error) {
	r.mu.Lock()
	switch {
	case err == nil:
		e.job.State = StateSucceeded
		e.job.Result = result
		e.job.Progress = 1
	case e.cancelled:
		e.job.State = StateCancelled
	default:
		f := r.failure(e.job, err)
		e.job.State = StateFailed
		e.job.Err, e.job.ErrCode, e.job.ErrHint = f.Message, string(f.Code), f.Hint
	}
	e.job.Detail = nil
	e.completedAt = time.Now()
	r.active--
	snap := e.job
	r.mu.Unlock()

	r.bus.Publish(JobEvent{Job: snap})
	r.persist(snap)
}

// failure is what a failed job tells the operator, and the one place its
// cause is logged. A handler that returns an *apierr.Error has already said
// what happened and what to do; an operating-system condition (no raw-socket
// privilege, interface gone, no route) gets its classified next step. Any
// other error keeps its text: job kinds refuse their parameters with plain
// errors written for the operator ("target must be a unicast IP address"),
// and dropping that text would hide the reason. Those kinds move to
// *apierr.Error one by one; until then the hint names the job ID to quote.
func (r *Runner) failure(j Job, err error) *apierr.Error {
	f := classify.Cause(err)
	if f == nil {
		f = apierr.Wrap(err, apierr.Internal,
			"The "+j.Kind+" job failed: "+err.Error()+".",
			"Correct what the message names and start it again. If it fails again, report it with job ID "+
				j.ID+"; the service log has the cause.")
	}
	level := slog.LevelWarn
	if f.Code.HTTPStatus() >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	r.logger.Log(context.Background(), level, "job failed",
		"event", "job.failed", "job", j.ID, "kind", logsafe.String(j.Kind),
		"code", string(f.Code), "error", logsafe.Err(err))
	return f
}

// transition mutates a job's state under the lock and publishes the new fact.
func (r *Runner) transition(e *entry, mutate func(*Job)) {
	r.mu.Lock()
	mutate(&e.job)
	snap := e.job
	r.mu.Unlock()

	r.bus.Publish(JobEvent{Job: snap})
	r.persist(snap)
}

// persist write-throughs a snapshot to the durable store, if one is configured.
// It is best-effort: a store error is logged, never propagated — the in-memory
// runner stays authoritative for the live job, so a transient persistence
// failure never stalls or fails execution. Called outside the lock (after the
// bus publish) so it never extends the critical section.
func (r *Runner) persist(snap Job) {
	if r.store == nil {
		return
	}
	if err := r.store.Save(context.Background(), snap); err != nil {
		r.logger.ErrorContext(context.Background(), "persist job snapshot",
			"job", snap.ID, "state", snap.State, "err", err)
	}
}

// Recover reconciles the durable store with reality at startup: any persisted
// job still marked queued or running is from a previous process whose handler
// goroutine is gone, so it can never complete — MarkInterrupted transitions it
// to failed. It returns the number of jobs reconciled. A no-op (0, nil) when no
// store is configured. Call once after Register, before serving.
func (r *Runner) Recover(ctx context.Context) (int, error) {
	if r.store == nil {
		return 0, nil
	}
	return r.store.MarkInterrupted(ctx)
}

// safeRun invokes a handler with panic recovery, converting a panic into a
// failing error so one bad job never crashes the runner. The recover stays
// local rather than under supervise: a job is one-shot, and its panic must
// become that job's failed state, not a restart of a worker.
func safeRun(
	ctx context.Context,
	logger *slog.Logger,
	h DetailedHandler,
	params any,
	report func(float64),
	detail func(any),
) (any, error) {
	var (
		result any
		err    error
	)
	func() {
		defer func() {
			if rec := recover(); rec != nil {
				logger.ErrorContext(ctx, "job handler panicked", "panic", rec, "stack", string(debug.Stack()))
				result = nil
				err = fmt.Errorf("%w: %v", errPanic, rec)
			}
		}()
		result, err = h(ctx, params, report, detail)
	}()
	return result, err
}

// Terminal reports whether s is a final state.
func (s State) Terminal() bool {
	switch s {
	case StateSucceeded, StateFailed, StateCancelled:
		return true
	case StateQueued, StateRunning:
		return false
	default:
		return false
	}
}

// clamp bounds a progress fraction to [0,1].
func clamp(p float64) float64 {
	switch {
	case p < 0:
		return 0
	case p > 1:
		return 1
	default:
		return p
	}
}
