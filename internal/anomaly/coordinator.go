package anomaly

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"
)

// AlertSink receives the instance transitions that drive alerts: an instance
// of a type with [Def.RaisesAlert] opening, and instances clearing. The
// Coordinator calls it only after the store write, so an alert never refers to
// an instance the store does not hold. Implemented by internal/anomaly/alertbridge.
type AlertSink interface {
	// Raise is called when an instance opens, and again on each later
	// detection and flush until it succeeds. Once it has, recurrence and
	// escalation do not call it, nor do instances restored by Load, whose alert
	// was raised before the restart.
	Raise(ctx context.Context, def Def, rec Record) error
	// Escalate is called when an open instance's severity changes, by a new
	// detection's severity or by recurrence escalation, with the instance as
	// it now stands. Not called for the instance's opening.
	Escalate(ctx context.Context, def Def, rec Record) error
	// Resolve is called with every instance id that cleared, of any type;
	// an id that never raised an alert is ignored.
	Resolve(ctx context.Context, ids []string, at time.Time) error
}

// Coordinator couples the in-memory Engine to a persistent Store (ADR-0021).
// Material state changes — a newly detected anomaly or a severity escalation —
// are written through to the Store immediately, so durable events survive a
// restart. High-frequency recurrence (lastSeen/count) is NOT written per
// observation; it is accumulated and persisted by Flush on a periodic tick, so a
// scan burst costs one batched write, not one per detection. Resolution (Prune)
// is written through. The pure Engine is unchanged and remains usable
// standalone; the Coordinator is the long-lived, persisted instance.
type Coordinator struct {
	engine *Engine
	store  Store

	mu    sync.Mutex
	dirty map[instanceKey]struct{}
	sink  AlertSink
	// unraised holds the open instances whose Raise failed, which the next
	// detection or flush retries. A flush does too because some producers
	// report a condition only when it starts (#4096).
	unraised map[instanceKey]struct{}
}

// NewCoordinator wraps engine with write-through persistence to store. Each
// persisted instance is tagged with the Source carried on its detection
// (ADR-0029), so one shared Coordinator serves every producer.
func NewCoordinator(engine *Engine, store Store) *Coordinator {
	return &Coordinator{
		engine:   engine,
		store:    store,
		dirty:    make(map[instanceKey]struct{}),
		unraised: make(map[instanceKey]struct{}),
	}
}

// SetAlertSink routes instance transitions to sink. Call it before observation
// begins; nil disconnects it.
func (c *Coordinator) SetAlertSink(sink AlertSink) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sink = sink
}

func (c *Coordinator) alertSink() AlertSink {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sink
}

// Observe folds a detection into the engine and persists per the write cadence:
// write-through on a material change, deferred (marked for the next Flush) on
// mere recurrence. A Store error after a successful in-memory update is returned
// but does not roll back the engine — the next Flush re-persists the instance.
// A newly opened instance of a type that raises alerts, or a change in its
// severity, is handed to the sink.
func (c *Coordinator) Observe(ctx context.Context, d Detection, at time.Time) error {
	res, err := c.engine.observe(d, at)
	if err != nil {
		return err
	}
	c.mu.Lock()
	_, unraised := c.unraised[res.key]
	if !res.material {
		c.dirty[res.key] = struct{}{}
	}
	c.mu.Unlock()
	if !res.material && !unraised {
		return nil
	}
	recs := c.engine.recordsForKeys([]instanceKey{res.key})
	if res.material {
		err = c.store.Upsert(ctx, recs)
	}
	return errors.Join(err, c.notify(ctx, res.key, recs, res.created || unraised))
}

// Flush persists every instance touched by recurrence since the last Flush — the
// batched write path for the high-frequency lastSeen/count updates — and raises
// the alerts that could not be raised before. It is a no-op when nothing is
// pending.
func (c *Coordinator) Flush(ctx context.Context) error {
	c.mu.Lock()
	keys := make([]instanceKey, 0, len(c.dirty))
	for k := range c.dirty {
		keys = append(keys, k)
	}
	c.dirty = make(map[instanceKey]struct{})
	unraised := slices.Collect(maps.Keys(c.unraised))
	c.mu.Unlock()

	var err error
	if recs := c.engine.recordsForKeys(keys); len(recs) > 0 {
		err = c.store.Upsert(ctx, recs)
	}
	for _, k := range unraised {
		err = errors.Join(err, c.notify(ctx, k, c.engine.recordsForKeys([]instanceKey{k}), true))
	}
	return err
}

// notify hands key's instance to the sink if its type raises alerts: to open
// its alert when raise is set, else to follow a change in severity.
func (c *Coordinator) notify(ctx context.Context, key instanceKey, recs []Record, raise bool) error {
	sink := c.alertSink()
	if sink == nil {
		return nil
	}
	var errs []error
	for _, r := range recs {
		def, ok := c.engine.catalog.Lookup(r.Anomaly.DefKey)
		switch {
		case !ok || !def.RaisesAlert:
		case raise:
			err := sink.Raise(ctx, def, r)
			c.markRaised(key, err == nil)
			errs = append(errs, err)
		default:
			errs = append(errs, sink.Escalate(ctx, def, r))
		}
	}
	return errors.Join(errs...)
}

// markRaised records whether key's alert was raised.
func (c *Coordinator) markRaised(key instanceKey, raised bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if raised {
		delete(c.unraised, key)
	} else {
		c.unraised[key] = struct{}{}
	}
}

// Prune clears the given source's instances idle since cutoff and marks exactly
// those resolved in the store as of cutoff (the idle boundary). Returns the
// number cleared. This is the TTL-on-silence resolution path; ResolveSubject is
// the explicit fast-path. Source-scoped because resolution windows differ per
// producer (ADR-0029 §3) — a shared engine must not resolve one source's
// instances on another source's cadence.
func (c *Coordinator) Prune(ctx context.Context, source Source, cutoff time.Time) (int, error) {
	keys := c.engine.pruneKeysForSource(source, cutoff)
	return len(keys), c.resolveKeys(ctx, keys, cutoff)
}

// PruneRestored clears the instances Load restored before cutoff that no source
// has observed since, and marks them resolved as of cutoff. It is for the ones
// no producer can close: its engine is not licensed any more, its radio is
// gone, or the device never came back. Returns the number cleared.
func (c *Coordinator) PruneRestored(ctx context.Context, cutoff time.Time) (int, error) {
	keys := c.engine.pruneRestoredKeys(cutoff)
	return len(keys), c.resolveKeys(ctx, keys, cutoff)
}

// KeepRestored exempts the open instance of def on subject from PruneRestored.
// It is for a producer that takes up a restored instance and will itself report
// when it ends, but does not observe it again while it lasts.
func (c *Coordinator) KeepRestored(def string, subject SubjectRef) {
	c.engine.keepRestored(instanceKey{def: def, kind: subject.Kind, id: subject.ID})
}

// ResolveSubject clears every live instance for subject (across all defs) and
// marks exactly those resolved in the store as of `at`. It is the explicit
// recovery fast-path (ADR-0025 §3): a source that observes a subject return to
// health resolves its anomalies at once, instead of waiting for Prune's
// TTL-on-silence. Returns the number cleared; a subject with no active instances
// is a no-op.
func (c *Coordinator) ResolveSubject(ctx context.Context, subject SubjectRef, at time.Time) (int, error) {
	keys := c.engine.clearSubject(subject)
	return len(keys), c.resolveKeys(ctx, keys, at)
}

// ResolveInstance is ResolveSubject for one def: it clears the live instance
// of def on subject, if there is one, and leaves the subject's other defs
// open. A source that raises several defs on one subject, such as an address
// that is both duplicated and badly masked, recovers each on its own. Returns
// whether an instance was cleared.
func (c *Coordinator) ResolveInstance(ctx context.Context, def string, subject SubjectRef, at time.Time) (bool, error) {
	keys := c.engine.clearInstance(instanceKey{def: def, kind: subject.Kind, id: subject.ID})
	return len(keys) > 0, c.resolveKeys(ctx, keys, at)
}

// resolveKeys marks already-cleared instance keys resolved in the store as of
// `at`, resolves their alerts, and drops any pending dirty marks, so a later
// Flush cannot resurrect a resolved row. Every cleared id goes to the sink, not
// only those of types that raise alerts: an alert raised before a type stopped
// raising them still resolves. Shared by Prune (idle boundary) and ResolveSubject (explicit
// recovery). A no-op when keys is empty.
func (c *Coordinator) resolveKeys(ctx context.Context, keys []instanceKey, at time.Time) error {
	if len(keys) == 0 {
		return nil
	}
	ids := make([]string, len(keys))
	for i, k := range keys {
		ids[i] = k.recordID()
	}
	c.mu.Lock()
	for _, k := range keys {
		delete(c.dirty, k)
		delete(c.unraised, k)
	}
	sink := c.sink
	c.mu.Unlock()
	err := c.store.MarkResolved(ctx, ids, at)
	if sink != nil {
		err = errors.Join(err, sink.Resolve(ctx, ids, at))
	}
	return err
}

// Load seeds the engine from the store's active (unresolved) instances (ADR-0021
// load-on-start). Call once before observation begins; returns the number
// restored. A store error is returned without mutating the engine.
func (c *Coordinator) Load(ctx context.Context) (int, error) {
	recs, err := c.store.LoadActive(ctx)
	if err != nil {
		return 0, err
	}
	return c.engine.Restore(recs), nil
}

// OpenOf returns the open instances of def, including those Load restored.
func (c *Coordinator) OpenOf(def string) []Anomaly {
	return slices.DeleteFunc(c.engine.Snapshot(), func(a Anomaly) bool { return a.DefKey != def })
}

// Engine returns the underlying in-memory engine for read-only projection
// (Snapshot) by consumers that also read live state.
func (c *Coordinator) Engine() *Engine { return c.engine }
