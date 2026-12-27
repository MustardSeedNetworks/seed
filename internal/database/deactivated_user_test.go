// SPDX-License-Identifier: BUSL-1.1

package database_test

import (
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// A deactivated account signs in by no path: it has no password to check,
// no session epoch (so no session starts, refreshes or validates), and its
// API tokens stop resolving.
func TestDeactivatedUserCannotSignIn(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := t.Context()
	if _, err = db.CreateUser(ctx, "oper", "$argon2id$hash", roles.Operator); err != nil {
		t.Fatal(err)
	}
	repo := database.NewAPITokenRepository(db)
	if err = repo.Insert(ctx, tokens.Record{
		ID:            "tok1",
		OwnerUsername: "oper",
		Name:          "ci",
		Scope:         roles.Admin,
		TokenHash:     "h1",
		Prefix:        "sd_pat_1",
		CreatedAt:     time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	store := database.NewUserStoreAdapter(db)

	if _, err = db.ChangeUser(ctx, "oper", users.Change{Active: new(false)}); err != nil {
		t.Fatal(err)
	}
	if _, err = store.GetPasswordHash(ctx, "oper"); !errors.Is(err, users.ErrUserInactive) {
		t.Errorf("GetPasswordHash of a deactivated user: err = %v, want ErrUserInactive", err)
	}
	if v, vErr := store.GetTokenVersion(ctx, "oper"); !errors.Is(vErr, users.ErrUserInactive) {
		t.Errorf("GetTokenVersion of a deactivated user = %d, %v; want ErrUserInactive", v, vErr)
	}
	if _, err = repo.FindActiveByHash(ctx, "h1"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("a deactivated owner's API token still resolves: err = %v", err)
	}
}
