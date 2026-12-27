// SPDX-License-Identifier: BUSL-1.1

package database_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
)

func setupAPITokenTest(t *testing.T, owners ...string) (*database.APITokenRepository, context.Context) {
	t.Helper()
	db, openErr := database.Open(dbtest.Path(t))
	if openErr != nil {
		t.Fatalf("open db: %v", openErr)
	}
	t.Cleanup(func() { _ = db.Close() })

	// The hardening migration added an ON DELETE CASCADE FK from
	// api_tokens.owner_username -> users.username. Tests must seed any
	// owner referenced by an inserted token, otherwise the FK rejects
	// the row. Default ("alice","bob") covers the existing cases; extra
	// owners can be passed in by name.
	ctx := context.Background()
	if len(owners) == 0 {
		owners = []string{"alice", "bob"}
	}
	for _, name := range owners {
		_, createErr := db.CreateUser(ctx, name, "$2a$10$x", roles.Admin)
		if createErr != nil {
			t.Fatalf("seed user %q: %v", name, createErr)
		}
	}

	return database.NewAPITokenRepository(db), ctx
}

func TestAPITokenInsertAndLookup(t *testing.T) {
	t.Parallel()
	repo, ctx := setupAPITokenTest(t)

	rec := tokens.Record{
		ID:            "tokenid01",
		OwnerUsername: "alice",
		Name:          "ci-bot",
		Scope:         roles.Admin,
		TokenHash:     "deadbeef",
		Prefix:        "sd_pat_abcd",
		CreatedAt:     time.Now().UTC(),
	}
	if err := repo.Insert(ctx, rec); err != nil {
		t.Fatalf("Insert: %v", err)
	}

	got, err := repo.FindActiveByHash(ctx, "deadbeef")
	if err != nil {
		t.Fatalf("FindActiveByHash: %v", err)
	}
	if got.OwnerUsername != "alice" || got.Name != "ci-bot" {
		t.Errorf("unexpected record: %+v", got)
	}
	if !got.RevokedAt.IsZero() {
		t.Error("expected IsActive == true on fresh token")
	}
}

// A token is found only with a scope that is a role. One made before every token had a
// scope has NULL; the column's CHECK refuses the other values.
func TestAPITokenWithoutARoleIsNotActive(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err = db.CreateUser(ctx, "alice", "x", roles.Admin); err != nil {
		t.Fatal(err)
	}
	repo := database.NewAPITokenRepository(db)
	rec := tokens.Record{
		ID: "t1", OwnerUsername: "alice", Name: "ci", TokenHash: "h", Prefix: "sd_pat_abcd", CreatedAt: time.Now(),
	}
	if err = repo.Insert(ctx, rec); err == nil {
		t.Error("a token without a scope was stored")
	}
	rec.Scope = roles.Viewer
	if err = repo.Insert(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(ctx, `PRAGMA ignore_check_constraints = ON`); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		scope  any
		active bool
	}{
		{nil, false},
		{"", false},
		{"superuser", false},
		{"Admin", false},
		{roles.Viewer, true},
		{roles.Operator, true},
		{roles.Admin, true},
	} {
		if _, err = db.Exec(ctx, `UPDATE api_tokens SET scope = ?`, tc.scope); err != nil {
			t.Fatal(err)
		}
		got, findErr := repo.FindActiveByHash(ctx, "h")
		if tc.active != (findErr == nil) || !tc.active && !errors.Is(findErr, sql.ErrNoRows) {
			t.Errorf("scope %v: %+v, %v, want active %v", tc.scope, got, findErr, tc.active)
		}
	}
}

func TestAPITokenRevokeMakesInactive(t *testing.T) {
	t.Parallel()
	repo, ctx := setupAPITokenTest(t)

	rec := tokens.Record{
		ID: "tokenid02", OwnerUsername: "bob", Name: "old",
		Scope:     roles.Admin,
		TokenHash: "cafe", Prefix: "sd_pat_cafe", CreatedAt: time.Now().UTC(),
	}
	if err := repo.Insert(ctx, rec); err != nil {
		t.Fatalf("Insert: %v", err)
	}
	if err := repo.Revoke(ctx, rec.ID, "bob"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}

	if _, err := repo.FindActiveByHash(ctx, "cafe"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected sql.ErrNoRows after revoke, got: %v", err)
	}

	// Second revoke of the same token is a no-op (already revoked).
	if err := repo.Revoke(ctx, rec.ID, "bob"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected sql.ErrNoRows on double-revoke, got: %v", err)
	}
}

func TestAPITokenRevokeRequiresOwner(t *testing.T) {
	t.Parallel()
	repo, ctx := setupAPITokenTest(t)

	rec := tokens.Record{
		ID: "tokenid03", OwnerUsername: "alice", Name: "mine",
		Scope:     roles.Admin,
		TokenHash: "beef", Prefix: "sd_pat_beef", CreatedAt: time.Now().UTC(),
	}
	if err := repo.Insert(ctx, rec); err != nil {
		t.Fatalf("Insert: %v", err)
	}

	// Bob cannot revoke Alice's token.
	if err := repo.Revoke(ctx, rec.ID, "bob"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("expected sql.ErrNoRows for wrong owner, got: %v", err)
	}
	// Token is still active for Alice.
	if _, err := repo.FindActiveByHash(ctx, "beef"); err != nil {
		t.Errorf("token should still be active for owner: %v", err)
	}
}

func TestAPITokenListByOwnerSorted(t *testing.T) {
	t.Parallel()
	repo, ctx := setupAPITokenTest(t)

	now := time.Now().UTC()
	tokens := []tokens.Record{
		{
			ID: "t1", OwnerUsername: "alice", Name: "first",
			Scope:     roles.Viewer,
			TokenHash: "h1", Prefix: "sd_pat_aaa", CreatedAt: now.Add(-3 * time.Hour),
		},
		{
			ID: "t2", OwnerUsername: "alice", Name: "second",
			Scope:     roles.Viewer,
			TokenHash: "h2", Prefix: "sd_pat_bbb", CreatedAt: now.Add(-1 * time.Hour),
		},
		{
			ID: "t3", OwnerUsername: "bob", Name: "other",
			Scope:     roles.Viewer,
			TokenHash: "h3", Prefix: "sd_pat_ccc", CreatedAt: now,
		},
	}
	for _, t0 := range tokens {
		if err := repo.Insert(ctx, t0); err != nil {
			t.Fatalf("Insert %s: %v", t0.ID, err)
		}
	}

	rows, err := repo.ListByOwner(ctx, "alice")
	if err != nil {
		t.Fatalf("ListByOwner: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows for alice, got %d", len(rows))
	}
	// DESC by created_at ⇒ "second" first.
	if rows[0].Name != "second" || rows[1].Name != "first" {
		t.Errorf("unexpected order: [%s, %s]", rows[0].Name, rows[1].Name)
	}
}

func TestAPITokenTouchLastUsedUpdatesTimestamp(t *testing.T) {
	t.Parallel()
	repo, ctx := setupAPITokenTest(t, "carol")

	rec := tokens.Record{
		ID: "tokenid04", OwnerUsername: "carol", Name: "k",
		Scope:     roles.Admin,
		TokenHash: "abcd", Prefix: "sd_pat_xxx", CreatedAt: time.Now().UTC(),
	}
	if err := repo.Insert(ctx, rec); err != nil {
		t.Fatalf("Insert: %v", err)
	}

	before, _ := repo.FindActiveByHash(ctx, "abcd")
	if !before.LastUsedAt.IsZero() {
		t.Error("expected LastUsedAt to be zero before TouchLastUsed")
	}
	if err := repo.TouchLastUsed(ctx, rec.ID); err != nil {
		t.Fatalf("TouchLastUsed: %v", err)
	}
	after, _ := repo.FindActiveByHash(ctx, "abcd")
	if after.LastUsedAt.IsZero() {
		t.Error("expected LastUsedAt to be set after TouchLastUsed")
	}
}
