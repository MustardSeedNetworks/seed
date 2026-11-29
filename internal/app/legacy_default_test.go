package app_test

import (
	"testing"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// A user row that still holds the old default password ("seed") is retired
// once at startup: its password stops working and the rest are untouched.
func TestRetireLegacyDefaultPasswords(t *testing.T) {
	ctx := t.Context()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	legacy, err := fndpw.Hash("seed")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := fndpw.Hash("quokka lantern orbit marmalade thistle")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.CreateUser(ctx, "admin", legacy, roles.Admin); err != nil {
		t.Fatal(err)
	}
	if _, err = db.CreateUser(ctx, "operator1", kept, roles.Operator); err != nil {
		t.Fatal(err)
	}

	retired, err := app.RetireLegacyDefaultPasswords(ctx, app.NewPersistence(db))
	if err != nil {
		t.Fatalf("RetireLegacyDefaultPasswords: %v", err)
	}
	if len(retired) != 1 || retired[0] != "admin" {
		t.Fatalf("retired = %v, want [admin]", retired)
	}

	m := auth.NewManager("test-secret-please-change-it-now!", "admin", "")
	t.Cleanup(m.Stop)
	m.SetUserStore(database.NewUserStoreAdapter(db))
	if err = m.VerifyPasswordOnly(ctx, "admin", "seed"); err == nil {
		t.Error(`"seed" still logs in as admin after retirement`)
	}
	if err = m.VerifyPasswordOnly(ctx, "operator1", "quokka lantern orbit marmalade thistle"); err != nil {
		t.Errorf("an unrelated user lost their password: %v", err)
	}
}
