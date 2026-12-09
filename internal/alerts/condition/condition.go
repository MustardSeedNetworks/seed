// Package condition raises an alert for a condition that holds over time — a
// duplicate IP address, a rogue DHCP server — once when it starts and resolves
// that alert when it ends, rather than one alert per sighting. The detectors
// own when a condition starts and ends; this package owns the alert.
package condition

import (
	"context"
	"fmt"
	"sync"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
)

// Writer stores a new alert and sets its ID: the alert write chain.
type Writer interface {
	Create(ctx context.Context, alert *alerts.Alert) error
}

// Ledger reads, rewrites and resolves stored alerts: the alert repository.
type Ledger interface {
	List(ctx context.Context, opts alerts.ListOptions) ([]*alerts.Alert, error)
	UpdateContent(ctx context.Context, id int64, title, message, metadata string) error
	Resolve(ctx context.Context, id int64) error
}

// Tracker holds the open alert of one rule for each subject, keyed by the
// alert's Source. The first call reads the rule's unresolved alerts back from
// the ledger, so a restart does not raise a second alert for a condition that
// still holds. The detectors start empty after a restart, so an alert whose
// condition ended while Seed was down is not resolved by them; it stays open
// until an operator resolves it.
type Tracker struct {
	rule   string
	writer Writer
	ledger Ledger

	mu     sync.Mutex
	primed bool
	open   map[string]int64
}

// NewTracker returns a Tracker for rule.
func NewTracker(rule string, writer Writer, ledger Ledger) *Tracker {
	return &Tracker{rule: rule, writer: writer, ledger: ledger, open: make(map[string]int64)}
}

// Raise stores alert under the tracker's rule unless one is already open for
// its Source.
func (t *Tracker) Raise(ctx context.Context, alert *alerts.Alert) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.prime(ctx); err != nil {
		return err
	}
	if _, open := t.open[alert.Source]; open {
		return nil
	}
	alert.Rule = t.rule
	if err := t.writer.Create(ctx, alert); err != nil {
		return fmt.Errorf("raise %s for %s: %w", t.rule, alert.Source, err)
	}
	t.open[alert.Source] = alert.ID
	return nil
}

// Update rewrites the title, message and evidence of the alert open for
// alert.Source, so a condition that grows or shrinks keeps one alert. It does
// nothing when none is open.
func (t *Tracker) Update(ctx context.Context, alert *alerts.Alert) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.prime(ctx); err != nil {
		return err
	}
	id, open := t.open[alert.Source]
	if !open {
		return nil
	}
	if err := t.ledger.UpdateContent(ctx, id, alert.Title, alert.Message, alert.Metadata); err != nil {
		return fmt.Errorf("update %s alert %d for %s: %w", t.rule, id, alert.Source, err)
	}
	return nil
}

// Clear resolves the alert open for source, if there is one. The alert is
// forgotten even when resolving fails, so an alert an operator deleted cannot
// fail every later pass.
func (t *Tracker) Clear(ctx context.Context, source string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := t.prime(ctx); err != nil {
		return err
	}
	id, open := t.open[source]
	if !open {
		return nil
	}
	delete(t.open, source)
	if err := t.ledger.Resolve(ctx, id); err != nil {
		return fmt.Errorf("resolve %s alert %d for %s: %w", t.rule, id, source, err)
	}
	return nil
}

// prime loads the rule's unresolved alerts once. Caller holds t.mu.
func (t *Tracker) prime(ctx context.Context) error {
	if t.primed {
		return nil
	}
	unresolved, err := t.ledger.List(ctx, alerts.ListOptions{UnresolvedOnly: true})
	if err != nil {
		return fmt.Errorf("list open %s alerts: %w", t.rule, err)
	}
	for _, alert := range unresolved {
		if alert.Rule != t.rule {
			continue
		}
		if _, seen := t.open[alert.Source]; !seen {
			t.open[alert.Source] = alert.ID
		}
	}
	t.primed = true
	return nil
}
