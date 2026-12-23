// SPDX-License-Identifier: BUSL-1.1

package database_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// ChangeUser makes every part of a change or none: a refused role keeps the
// password, the factors, the API tokens and the sessions as they were.
func TestChangeUserIsAllOrNothing(t *testing.T) {
	t.Parallel()
	everything := users.Change{PasswordHash: "new", RemoveFactors: true, RevokeTokens: true, Active: new(false)}
	tests := []struct {
		name    string
		role    string
		second  bool // another active administrator exists
		wantErr error
	}{
		{name: "the last administrator demoted", role: roles.Viewer, wantErr: users.ErrLastAdmin},
		{name: "an unknown role", role: "superuser", second: true, wantErr: users.ErrInvalidRole},
		{name: "accepted", role: roles.Viewer, second: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			db, err := database.Open(dbtest.Path(t))
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			alice, err := db.CreateUser(ctx, "alice", "old", roles.Admin)
			require.NoError(t, err)
			if tt.second {
				_, err = db.CreateUser(ctx, "root", "hash", roles.Admin)
				require.NoError(t, err)
			}
			require.NoError(t, db.EnrolTOTP(ctx, "alice", "sealed"))
			_, err = db.AddWebAuthnCredential(ctx, alice.ID,
				mfa.WebAuthnCredential{CredentialID: []byte("key"), Record: []byte("{}")})
			require.NoError(t, err)
			repo := database.NewAPITokenRepository(db)
			mintToken(t, repo, "alice")
			before, err := db.GetUser(ctx, "alice")
			require.NoError(t, err)

			change := everything
			change.Role = tt.role
			removed, err := db.ChangeUser(ctx, "alice", change)
			require.ErrorIs(t, err, tt.wantErr)

			after, getErr := db.GetUser(ctx, "alice")
			require.NoError(t, getErr)
			passkeys, listErr := db.ListWebAuthnCredentials(ctx, alice.ID)
			require.NoError(t, listErr)
			_, tokenErr := repo.FindActiveByHash(ctx, "hash-alice")
			if tt.wantErr != nil {
				assert.Equal(t, before, after)
				assert.Len(t, passkeys, 1)
				assert.NoError(t, tokenErr, "the API token was revoked")
				return
			}
			assert.Equal(t, mfa.Factors{TOTP: true, Passkeys: 1}, removed)
			assert.Equal(t, "new", after.PasswordHash)
			assert.Equal(t, roles.Viewer, after.Role)
			assert.False(t, after.IsActive)
			assert.Greater(t, after.TokenVersion, before.TokenVersion)
			assert.Empty(t, passkeys)
			assert.Error(t, tokenErr, "the API token still works")
		})
	}
}

// adminsDB opens a database with the given administrators, all active.
func adminsDB(t *testing.T, names ...string) *database.DB {
	t.Helper()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	for _, name := range names {
		_, err = db.CreateUser(t.Context(), name, "hash", roles.Admin)
		require.NoError(t, err)
	}
	return db
}

// Whatever takes an administrator away, one active administrator is left.
func TestTheLastActiveAdministratorStays(t *testing.T) {
	t.Parallel()
	deactivate, demote := users.Change{Active: new(false)}, users.Change{Role: roles.Viewer}
	both := users.Change{Active: new(false), Role: roles.Viewer}
	for name, change := range map[string]users.Change{"deactivated": deactivate, "demoted": demote, "both": both} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := t.Context()
			db := adminsDB(t, "ann", "bob")
			_, err := db.ChangeUser(ctx, "bob", change)
			require.NoError(t, err, "another active administrator is left")
			_, err = db.ChangeUser(ctx, "ann", change)
			require.ErrorIs(t, err, users.ErrLastAdmin)
			require.ErrorIs(t, db.DeleteUser(ctx, "ann"), users.ErrLastAdmin)
			ann, err := db.GetUser(ctx, "ann")
			require.NoError(t, err)
			assert.True(t, ann.IsActive)
			assert.Equal(t, roles.Admin, ann.Role)
		})
	}
}

// Two administrators who remove each other at the same moment cannot both
// succeed.
func TestAdministratorsRemovingEachOther(t *testing.T) {
	t.Parallel()
	deactivate := func(ctx context.Context, db *database.DB, name string) error {
		_, err := db.ChangeUser(ctx, name, users.Change{Active: new(false)})
		return err
	}
	remove := func(ctx context.Context, db *database.DB, name string) error { return db.DeleteUser(ctx, name) }
	for name, second := range map[string]func(context.Context, *database.DB, string) error{
		"both deactivate": deactivate, "one deletes": remove,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := adminsDB(t, "ann", "bob")
			errs := make([]error, 2)
			var wg sync.WaitGroup
			wg.Go(func() { errs[0] = deactivate(t.Context(), db, "bob") })
			wg.Go(func() { errs[1] = second(t.Context(), db, "ann") })
			wg.Wait()
			refused := slices.DeleteFunc(errs, func(err error) bool { return err == nil })
			require.Len(t, refused, 1, "want exactly one refusal")
			require.ErrorIs(t, refused[0], users.ErrLastAdmin)
		})
	}
}

// An inactive administrator can be demoted or deleted while one active
// administrator is left: it was not one of those who can manage Seed.
func TestAnInactiveAdministratorIsNotTheLast(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	db := adminsDB(t, "ann", "bob", "cat")
	for _, name := range []string{"bob", "cat"} {
		_, err := db.ChangeUser(ctx, name, users.Change{Active: new(false)})
		require.NoError(t, err)
	}
	_, err := db.ChangeUser(ctx, "bob", users.Change{Role: roles.Viewer})
	require.NoError(t, err)
	require.NoError(t, db.DeleteUser(ctx, "cat"))
}
