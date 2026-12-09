package discovery_test

import (
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// recordingListener keeps the problems it is told about, in order.
type recordingListener struct {
	detected, resolved []discovery.NetworkProblem
}

func (l *recordingListener) OnProblemDetected(p *discovery.NetworkProblem) {
	l.detected = append(l.detected, *p)
}

func (l *recordingListener) OnProblemResolved(p *discovery.NetworkProblem) {
	l.resolved = append(l.resolved, *p)
}

// conflictSource is discovery's conflict probe: 10.0.0.10 answered by the
// owner and a claimer while conflicted is set, by nobody else otherwise.
type conflictSource struct{ conflicted bool }

func (c *conflictSource) conflicts() map[string][]string {
	if !c.conflicted {
		return nil
	}
	return map[string][]string{"10.0.0.10": {"02:00:00:00:00:20", "02:00:00:00:00:10"}}
}

func swept() []*discovery.DiscoveredDevice {
	return []*discovery.DiscoveredDevice{
		{MAC: "02:00:00:00:00:10", IP: "10.0.0.10"}, {MAC: "02:00:00:00:00:30", IP: "10.0.0.30"},
	}
}

// A conflict is one problem per address from discovery's conflict probe,
// detected on the scan that first finds it, carried with the same ID while it
// lasts, and resolved on the first scan that does not.
func TestIPConflictLifecycle(t *testing.T) {
	t.Parallel()
	d := discovery.NewProblemDetector()
	source := &conflictSource{conflicted: true}
	d.SetConflictSource(source.conflicts)
	l := &recordingListener{}
	d.AddListener(l)

	first, err := d.Scan(t.Context(), swept())
	if err != nil {
		t.Fatal(err)
	}
	if len(first.IPConflicts) != 1 || len(l.detected) != 1 || len(l.resolved) != 0 {
		t.Fatalf("first scan: %d conflicts, %d detected, %d resolved; want 1, 1, 0",
			len(first.IPConflicts), len(l.detected), len(l.resolved))
	}
	problem := l.detected[0]
	wantMACs := []string{"02:00:00:00:00:10", "02:00:00:00:00:20"}
	if problem.IPAddress != "10.0.0.10" || !slices.Equal(first.IPConflicts[0].MACs, wantMACs) {
		t.Fatalf("problem %s with %v, want 10.0.0.10 with %v", problem.IPAddress, first.IPConflicts[0].MACs, wantMACs)
	}
	if problem.Title != "Duplicate IP address 10.0.0.10" {
		t.Errorf("title = %q", problem.Title)
	}

	second, _ := d.Scan(t.Context(), swept())
	if len(l.detected) != 1 || len(l.resolved) != 0 {
		t.Fatalf("a scan that still finds the conflict notified again: %d detected, %d resolved",
			len(l.detected), len(l.resolved))
	}
	if again := second.Problems[0]; again.ID != problem.ID || again.OccurrenceCount != 2 {
		t.Fatalf("second scan: ID %s count %d, want %s and 2", again.ID, again.OccurrenceCount, problem.ID)
	}

	source.conflicted = false
	if _, err = d.Scan(t.Context(), swept()); err != nil {
		t.Fatal(err)
	}
	if len(l.resolved) != 1 || l.resolved[0].ID != problem.ID ||
		l.resolved[0].Status != discovery.ProblemStatusResolved || l.resolved[0].ResolvedAt == nil {
		t.Fatalf("clearing scan resolved %+v, want the conflict resolved", l.resolved)
	}
	if _, err = d.Scan(t.Context(), swept()); err != nil {
		t.Fatal(err)
	}
	if len(l.resolved) != 1 || len(l.detected) != 1 {
		t.Fatalf("a quiet scan notified: %d detected, %d resolved", len(l.detected), len(l.resolved))
	}
}
