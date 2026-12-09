package database_test

import (
	"context"
	"errors"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/database"
)

// A condition that keeps one alert while what it covers changes rewrites the
// open alert's copy and evidence in place, and nothing else about it; a
// resolved alert is not rewritten.
func TestAlertUpdateContentRewritesCopyAndEvidence(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := context.Background()
	repo := db.Alerts()
	alert := &alerts.Alert{
		Type: alerts.TypeSecurity, Severity: alerts.SeverityCritical, Rule: alerts.RuleDHCPRogueServer,
		Source: "eth0", Title: "one", Message: "one server", Metadata: `{"total":1}`,
	}
	if err := repo.Create(ctx, alert); err != nil {
		t.Fatal(err)
	}
	if err := repo.UpdateContent(ctx, alert.ID, "two", "two servers", `{"total":2}`); err != nil {
		t.Fatal(err)
	}
	got, err := repo.Get(ctx, alert.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Title != "two" || got.Message != "two servers" || got.Metadata != `{"total":2}` ||
		got.Source != "eth0" || got.Rule != alerts.RuleDHCPRogueServer || got.Resolved {
		t.Fatalf("alert after update = %+v", got)
	}
	if err = repo.UpdateContent(ctx, alert.ID+100, "x", "x", "{}"); !errors.Is(err, database.ErrAlertNotFound) {
		t.Fatalf("updating a missing alert: %v, want ErrAlertNotFound", err)
	}
	if err = repo.Resolve(ctx, alert.ID); err != nil {
		t.Fatal(err)
	}
	if err = repo.UpdateContent(ctx, alert.ID, "three", "x", "{}"); !errors.Is(err, database.ErrAlertNotFound) {
		t.Fatalf("updating a resolved alert: %v, want ErrAlertNotFound so the condition raises a new one", err)
	}
}
