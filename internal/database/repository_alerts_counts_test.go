package database_test

import (
	"context"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/scrape"
)

// OpenAlertCounts groups unresolved alerts by severity and acknowledgement and
// leaves resolved ones out.
func TestOpenAlertCounts(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := db.Alerts()

	mk := func(sev string) *alerts.Alert {
		a := &alerts.Alert{
			Type: alerts.TypeSecurity, Severity: sev, Rule: alerts.RuleDHCPScopeExhaustion,
			Source: "eth0", Title: "t", Message: "m", Metadata: "{}",
		}
		if err := repo.Create(ctx, a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	mk(alerts.SeverityCritical)
	mk(alerts.SeverityCritical)
	if err := repo.Acknowledge(ctx, mk(alerts.SeverityWarning).ID, "ops"); err != nil {
		t.Fatal(err)
	}
	if err := repo.Resolve(ctx, mk(alerts.SeverityInfo).ID); err != nil {
		t.Fatal(err)
	}

	got, err := repo.OpenAlertCounts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := map[scrape.AlertCount]bool{
		{Severity: alerts.SeverityCritical, Acknowledged: false, N: 2}: true,
		{Severity: alerts.SeverityWarning, Acknowledged: true, N: 1}:   true,
	}
	if len(got) != len(want) {
		t.Fatalf("counts = %+v", got)
	}
	for _, c := range got {
		if !want[c] {
			t.Errorf("unexpected count %+v", c)
		}
	}
}
