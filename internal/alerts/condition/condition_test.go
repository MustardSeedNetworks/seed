package condition_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	createErr  error
}

var errNotOpen = errors.New("alert not open")

func (s *memStore) Create(_ context.Context, a *alerts.Alert) error {
	if s.createErr != nil {
		return s.createErr
	}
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

func (s *memStore) UpdateContent(_ context.Context, id int64, title, message, metadata string) error {
	a := s.alerts[id-1]
	if a.Resolved {
		return errNotOpen
	}
	a.Title, a.Message, a.Metadata = title, message, metadata
	return nil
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

func rogueEvidence(t *testing.T, a *alerts.Alert) alerts.DHCPRogueServerEvidence {
	t.Helper()
	var evidence alerts.DHCPRogueServerEvidence
	if err := json.Unmarshal([]byte(a.Metadata), &evidence); err != nil {
		t.Fatalf("evidence %s: %v", a.Metadata, err)
	}
	return evidence
}

func rogueServer(last int) dhcp.RogueServer {
	return dhcp.RogueServer{
		IP: fmt.Sprintf("10.0.0.%d", last), MAC: fmt.Sprintf("02:00:00:00:00:%02x", last),
		OfferCount: 1, FirstSeen: time.Unix(0, 0),
	}
}

// One server raises the interface's alert with its own copy; a repeat report
// changes nothing; its stopping resolves the alert.
func TestRogueDHCPAlertsFollowTheDetector(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	l := condition.NewRogueDHCPAlerts(condition.NewTracker(alerts.RuleDHCPRogueServer, store, store),
		func() string { return "eth0" })
	server := rogueServer(3)
	l.OnRogueDetected(server)
	l.OnRogueDetected(server)
	if len(store.alerts) != 1 {
		t.Fatalf("stored %d alerts, want one", len(store.alerts))
	}
	a := store.alerts[0]
	if a.Rule != alerts.RuleDHCPRogueServer || a.Source != "eth0" ||
		a.Title != "Rogue DHCP server 10.0.0.3 is offering addresses on eth0" ||
		!strings.Contains(a.Message, "10.0.0.3 (MAC 02:00:00:00:00:03)") ||
		!strings.Contains(a.Message, "is not an authorized DHCP server") {
		t.Fatalf("alert = %q on %q / %q", a.Title, a.Source, a.Message)
	}
	l.OnRogueResolved(server)
	if !a.Resolved {
		t.Fatal("the server stopping left the alert open")
	}
}

// Every further server folds into the one open alert, whose evidence lists at
// most MaxRogueEvidenceServers of them; it resolves only once all have
// stopped, and follows the interface it was raised on.
func TestRogueDHCPAlertsFoldServersIntoOneCappedAlert(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	iface := "eth0"
	l := condition.NewRogueDHCPAlerts(condition.NewTracker(alerts.RuleDHCPRogueServer, store, store),
		func() string { return iface })
	total := alerts.MaxRogueEvidenceServers + 4
	for i := range total {
		l.OnRogueDetected(rogueServer(10 + i))
	}
	iface = "eth1"
	if len(store.alerts) != 1 {
		t.Fatalf("%d servers raised %d alerts, want one", total, len(store.alerts))
	}
	a := store.alerts[0]
	evidence := rogueEvidence(t, a)
	if evidence.Total != total || len(evidence.Servers) != alerts.MaxRogueEvidenceServers ||
		evidence.Servers[0].IP != "10.0.0.10" || evidence.Interface != "eth0" {
		t.Fatalf("evidence lists %d of %d (first %s) on %s, want %d of %d from 10.0.0.10 on eth0",
			len(evidence.Servers), evidence.Total, evidence.Servers[0].IP, evidence.Interface,
			alerts.MaxRogueEvidenceServers, total)
	}
	if a.Title != fmt.Sprintf("%d rogue DHCP servers are offering addresses on eth0", total) ||
		!strings.Contains(a.Message, "and 4 more offered DHCP leases") {
		t.Fatalf("alert = %q / %q", a.Title, a.Message)
	}
	for i := range total - 1 {
		l.OnRogueResolved(rogueServer(10 + i))
	}
	if a.Resolved || rogueEvidence(t, a).Total != 1 {
		t.Fatalf("alert resolved=%v with %d servers left, want open with 1", a.Resolved, rogueEvidence(t, a).Total)
	}
	l.OnRogueResolved(rogueServer(10 + total - 1))
	if !a.Resolved || len(store.alerts) != 1 {
		t.Fatalf("after every server stopped: resolved=%v, %d alerts", a.Resolved, len(store.alerts))
	}
}

func TestTrackerUpsertRewritesTheOpenAlert(t *testing.T) {
	t.Parallel()
	store := &memStore{}
	tr := condition.NewTracker(alerts.RuleDHCPRogueServer, store, store)
	_ = tr.Upsert(t.Context(), &alerts.Alert{Source: "eth0", Title: "one"})
	if err := tr.Upsert(t.Context(), &alerts.Alert{Source: "eth0", Title: "two", Metadata: "{}"}); err != nil {
		t.Fatal(err)
	}
	if len(store.alerts) != 1 || store.alerts[0].Title != "two" || store.alerts[0].Metadata != "{}" {
		t.Fatalf("alerts = %+v, want one, rewritten", store.alerts)
	}
}

// A condition that still holds always ends up with an open alert: a failed
// raise is retried by the next call, and an alert an operator resolved is
// replaced rather than silently rewritten.
func TestTrackerUpsertRecoversFromAFailedRaiseAndAResolvedAlert(t *testing.T) {
	t.Parallel()
	store := &memStore{createErr: errors.New("store down")}
	tr := condition.NewTracker(alerts.RuleDHCPRogueServer, store, store)
	if err := tr.Upsert(t.Context(), &alerts.Alert{Source: "eth0", Title: "one"}); err == nil {
		t.Fatal("a failed raise returned no error")
	}
	store.createErr = nil
	if err := tr.Upsert(t.Context(), &alerts.Alert{Source: "eth0", Title: "one"}); err != nil {
		t.Fatal(err)
	}
	if len(store.alerts) != 1 {
		t.Fatalf("after the store recovered: %d alerts, want the retried one", len(store.alerts))
	}
	store.alerts[0].Resolved = true
	if err := tr.Upsert(t.Context(), &alerts.Alert{Source: "eth0", Title: "two"}); err != nil {
		t.Fatal(err)
	}
	if len(store.alerts) != 2 || store.alerts[1].Resolved || store.alerts[1].Title != "two" {
		t.Fatalf("after an operator resolved it: %+v, want a new open alert", store.alerts)
	}
}

// A flood of spoofed server identifiers, each with one uncorroborated offer,
// cannot push a real rogue (corroborated, offering repeatedly) out of the
// alert's evidence, however they sort by address.
func TestRogueDHCPEvidenceKeepsTheRealServerAheadOfSpoofs(t *testing.T) {
	t.Parallel()
	servers := make([]dhcp.RogueServer, 0, 41)
	for i := range 40 {
		servers = append(servers, dhcp.RogueServer{
			IP: fmt.Sprintf("10.0.0.%d", 1+i), OfferCount: 1, FirstSeen: time.Unix(100, 0),
		})
	}
	servers = append(servers, dhcp.RogueServer{
		IP: "10.0.0.250", MAC: "02:00:00:00:00:fa", OfferCount: 6, FirstSeen: time.Unix(200, 0), Corroborated: true,
	})
	evidence := rogueEvidence(t, condition.RogueDHCPAlert("eth0", servers))
	if evidence.Total != 41 || len(evidence.Servers) != alerts.MaxRogueEvidenceServers ||
		evidence.Servers[0].IP != "10.0.0.250" || !evidence.Servers[0].Corroborated || evidence.Servers[0].Offers != 6 {
		t.Fatalf("evidence leads with %+v (%d of %d), want the corroborated server first",
			evidence.Servers[0], len(evidence.Servers), evidence.Total)
	}
}
