package api

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

// TestSettingsUseCasePersistsToDefaultProfile exercises the ADR-0016 phase-3
// adapter wiring end-to-end against a real database: SaveToActiveProfile must
// write the live config's profile JSON onto the seeded default profile.
func TestSettingsUseCasePersistsToDefaultProfile(t *testing.T) {
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	// Capture the seeded default profile's original config for comparison.
	def, err := db.Profiles().GetDefault(t.Context())
	if err != nil {
		t.Fatalf("get default profile: %v", err)
	}
	// What the web UI keeps in the profile is not the daemon's to drop.
	const uiSettings = `{"cardSettings":{"dns":{"enabled":false}}}`
	def.ConfigJSON = `{"settings":` + uiSettings + `}`
	if err = db.Profiles().Update(t.Context(), def); err != nil {
		t.Fatalf("store the UI settings: %v", err)
	}

	cfg := config.DefaultConfig()
	cfg.DisplayOptions.UnitSystem = "metric" // a distinctive, serialized value

	s := &Server{
		config: cfg,
	}
	s.persist = app.NewPersistence(db)
	s.settingsStore = app.NewSettings(s.persistence, s.config)
	// Wire the identity use-cases (ADR-0024) so any callerRole path resolves
	// through the repository port instead of nil-panicking on a bare server.
	s.initIdentityUseCases()

	if saveErr := s.settingsStore.SaveToActiveProfile(t.Context()); saveErr != nil {
		t.Fatalf("SaveToActiveProfile: %v", saveErr)
	}

	got, err := db.Profiles().GetDefault(t.Context())
	if err != nil {
		t.Fatalf("re-get default profile: %v", err)
	}
	exported, err := cfg.ToProfileJSON()
	if err != nil {
		t.Fatalf("ToProfileJSON: %v", err)
	}
	var saved, want map[string]json.RawMessage
	if err = json.Unmarshal([]byte(got.ConfigJSON), &saved); err != nil {
		t.Fatalf("decode the saved config: %v", err)
	}
	if err = json.Unmarshal([]byte(exported), &want); err != nil {
		t.Fatalf("decode the exported config: %v", err)
	}
	want["settings"] = json.RawMessage(uiSettings)
	if !reflect.DeepEqual(saved, want) {
		t.Fatalf("persisted config mismatch:\n got=%s\nwant=%s", saved, want)
	}
}

// TestSettingsUseCaseNoDatabaseIsNoOp verifies the use-case tolerates a missing
// database (the historic "persist to config file only" path) without error.
func TestSettingsUseCaseNoDatabaseIsNoOp(t *testing.T) {
	s := &Server{
		config: config.DefaultConfig(),
	}
	s.settingsStore = app.NewSettings(s.persistence, s.config)

	if err := s.settingsStore.SaveToActiveProfile(t.Context()); err != nil {
		t.Fatalf("expected no-op without a db, got %v", err)
	}
}
