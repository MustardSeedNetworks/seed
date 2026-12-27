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

// Deactivating an account revokes every API token it owns, and reactivating
// it restores none: the user mints new ones. Before, deactivation only hid
// the tokens behind is_active, so reactivation brought them all back.
func TestDeactivationRevokesAPITokens(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		owner     string
		mintAfter bool // minted after reactivation rather than before deactivation
		wantLive  bool
	}{
		{name: "token minted before deactivation fails after reactivation", owner: "oper"},
		{name: "token minted after reactivation works", owner: "oper", mintAfter: true, wantLive: true},
		{name: "another user's token is untouched", owner: "other", wantLive: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			db, repo := tokenOwnersDB(t)
			ctx := t.Context()
			if !tc.mintAfter {
				mintToken(t, repo, tc.owner)
			}
			if _, err := db.ChangeUser(ctx, "oper", users.Change{Active: new(false)}); err != nil {
				t.Fatal(err)
			}
			if _, err := db.ChangeUser(ctx, "oper", users.Change{Active: new(true)}); err != nil {
				t.Fatal(err)
			}
			if tc.mintAfter {
				mintToken(t, repo, tc.owner)
			}

			_, err := repo.FindActiveByHash(ctx, "hash-"+tc.owner)
			switch {
			case tc.wantLive && err != nil:
				t.Errorf("token should still authenticate: %v", err)
			case !tc.wantLive && !errors.Is(err, sql.ErrNoRows):
				t.Errorf("token authenticates after deactivation and reactivation (err %v)", err)
			}
		})
	}
}

// tokenOwnersDB is a database with two operators, "oper" and "other".
func tokenOwnersDB(t *testing.T) (*database.DB, *database.APITokenRepository) {
	t.Helper()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, name := range []string{"oper", "other"} {
		if _, err = db.CreateUser(t.Context(), name, "$argon2id$hash", roles.Operator); err != nil {
			t.Fatal(err)
		}
	}
	return db, database.NewAPITokenRepository(db)
}

// mintToken stores a token for owner whose hash is "hash-"+owner.
func mintToken(t *testing.T, repo *database.APITokenRepository, owner string) {
	t.Helper()
	if err := repo.Insert(t.Context(), tokens.Record{
		ID: "tok-" + owner, OwnerUsername: owner, Name: "ci",
		Scope:     roles.Admin,
		TokenHash: "hash-" + owner,
		Prefix:    "seed_", CreatedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
}
