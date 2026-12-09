package condition_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/alerts/condition"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// memStore is an alert store in memory: Create assigns IDs, Resolve marks.
type memStore struct {
	alerts     []*alerts.Alert
	resolveErr error
}

func (s *memStore) Create(_ context.Context, a *alerts.Alert) error {
	a.ID = int64(len(s.alerts) + 1)
	s.alerts = append(s.alerts, a)
	return nil
}

func (s *memStore) List(_ context.Context, opts alerts.ListOptions) ([]*alerts.Alert, error) {
	var out []*alerts.Alert
	for _, a := range s.alerts {
		if !opts.UnresolvedOnly || !a.Resolved {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *memStore) Resolve(_ context.Context, id int64) error {
	if s.resolveErr != nil {
		return s.resolveErr
	}
	s.alerts[id-1].Resolved = true
	return nil
}

func TestTrackerRaisesOncePerSourceAndResolves(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	tr := condition.NewTracker(alerts.RuleIPDuplicate, store, store)
	ctx := t.Context()
	for range 3 {
		if err := tr.Raise(ctx, &alerts.Alert{Source: "10.0.0.10", Title: "t"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(store.alerts) != 1 || store.alerts[0].Rule != alerts.RuleIPDuplicate {
		t.Fatalf("stored %d alerts (rule %q), want one ip.duplicate", len(store.alerts), store.alerts[0].Rule)
	}
	if err := tr.Clear(ctx, "10.0.0.99"); err != nil {
		t.Fatal(err)
	}
	if err := tr.Clear(ctx, "10.0.0.10"); err != nil {
		t.Fatal(err)
	}
	if !store.alerts[0].Resolved {
		t.Fatal("clear did not resolve the open alert")
	}
	if err := tr.Raise(ctx, &alerts.Alert{Source: "10.0.0.10"}); err != nil {
		t.Fatal(err)
	}
	if len(store.alerts) != 2 {
		t.Fatalf("a condition that returns after clearing raised %d alerts in all, want 2", len(store.alerts))
	}
}

// A new tracker over a store with an open alert of its rule adopts it rather
// than raising a second, and leaves other rules' alerts alone.
func TestTrackerAdoptsOpenAlertsAfterRestart(t *testing.T) {
	t.Parallel()
	store := &memStore{alerts: []*alerts.Alert{
		{ID: 1, Rule: alerts.RuleDHCPRogueServer, Source: "10.0.0.3"},
		{ID: 2, Rule: alerts.RuleIPDuplicate, Source: "10.0.0.3"},
	}}
	tr := condition.NewTracker(alerts.RuleDHCPRogueServer, store, store)
	if err := tr.Raise(t.Context(), &alerts.Alert{Source: "10.0.0.3"}); err != nil {
		t.Fatal(err)
	}
	if len(store.alerts) != 2 {
		t.Fatalf("raised a second alert for a condition already open: %d alerts", len(store.alerts))
	}
	if err := tr.Clear(t.Context(), "10.0.0.3"); err != nil {
		t.Fatal(err)
	}
	if !store.alerts[0].Resolved || store.alerts[1].Resolved {
		t.Fatal("clear resolved the wrong rule's alert")
	}
}

// A failed resolve still forgets the alert, so it cannot fail every pass.
func TestTrackerForgetsAnAlertItCannotResolve(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	tr := condition.NewTracker(alerts.RuleIPDuplicate, store, store)
	_ = tr.Raise(t.Context(), &alerts.Alert{Source: "10.0.0.10"})
	store.resolveErr = errors.New("gone")
	if err := tr.Clear(t.Context(), "10.0.0.10"); err == nil {
		t.Fatal("a failed resolve returned no error")
	}
	store.resolveErr = nil
	if err := tr.Clear(t.Context(), "10.0.0.10"); err != nil {
		t.Fatalf("second clear: %v", err)
	}
}

func TestIPDuplicateAlertsFollowTheProblem(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	l := condition.NewIPDuplicateAlerts(condition.NewTracker(alerts.RuleIPDuplicate, store, store))
	conflict := discovery.IPConflict{IPAddress: "10.0.0.10", MACs: []string{"02:00:00:00:00:10", "02:00:00:00:00:20"}}
	problem := &discovery.NetworkProblem{
		Category: discovery.ProblemCategoryIPConflict, IPAddress: conflict.IPAddress,
		AffectedMACs: strings.Join(conflict.MACs, ","),
		Title:        discovery.IPConflictTitle(conflict), Description: discovery.IPConflictDescription(conflict),
	}
	l.OnProblemDetected(&discovery.NetworkProblem{Category: discovery.ProblemCategoryInterfaceErrors})
	l.OnProblemDetected(problem)
	if len(store.alerts) != 1 {
		t.Fatalf("stored %d alerts, want only the duplicate IP", len(store.alerts))
	}
	a := store.alerts[0]
	if a.Title != "Duplicate IP address 10.0.0.10" || a.Source != "10.0.0.10" ||
		!strings.Contains(a.Message, "02:00:00:00:00:10, 02:00:00:00:00:20") ||
		!strings.Contains(a.Message, "Check which device should own 10.0.0.10") {
		t.Fatalf("alert = %q / %q", a.Title, a.Message)
	}
	var evidence alerts.IPDuplicateEvidence
	if err := json.Unmarshal([]byte(a.Metadata), &evidence); err != nil || !slices.Equal(evidence.MACs, conflict.MACs) {
		t.Fatalf("evidence %s: %v", a.Metadata, err)
	}
	l.OnProblemResolved(problem)
	if !a.Resolved {
		t.Fatal("resolving the problem left the alert open")
	}
}

func TestRogueDHCPAlertsFollowTheDetector(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	l := condition.NewRogueDHCPAlerts(condition.NewTracker(alerts.RuleDHCPRogueServer, store, store))
	server := dhcp.RogueServer{IP: "10.0.0.3", MAC: "02:00:00:00:00:03", OfferCount: 4, FirstSeen: time.Unix(0, 0)}
	l.OnRogueDetected(server)
	l.OnRogueDetected(server)
	if len(store.alerts) != 1 {
		t.Fatalf("stored %d alerts, want one", len(store.alerts))
	}
	a := store.alerts[0]
	if a.Rule != alerts.RuleDHCPRogueServer || a.Title != "Rogue DHCP server 10.0.0.3 is offering addresses" ||
		!strings.Contains(a.Message, "10.0.0.3 (MAC 02:00:00:00:00:03)") ||
		!strings.Contains(a.Message, "is not an authorized DHCP server") {
		t.Fatalf("alert = %q / %q", a.Title, a.Message)
	}
	l.OnRogueResolved(server)
	if !a.Resolved {
		t.Fatal("the server stopping left the alert open")
	}
}
