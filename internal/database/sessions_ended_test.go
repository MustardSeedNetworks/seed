package database_test

import (
	"context"
	"slices"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// TestOnSessionsEndedNamesEveryAccountAWriteEnds: each write that moves an
// account's token version or removes it tells the hook that account's exact
// name once it lands, and a write that fails tells it nothing.
func TestOnSessionsEndedNamesEveryAccountAWriteEnds(t *testing.T) {
	const hash = "$argon2id$stub"
	tests := []struct {
		name    string
		write   func(ctx context.Context, db *database.DB) error
		wantErr bool
		want    []string
	}{
		{"password change", func(ctx context.Context, db *database.DB) error {
			return db.UpdateUserPassword(ctx, "alice", hash, false)
		}, false, []string{"alice"}},
		{"password change of an unknown user", func(ctx context.Context, db *database.DB) error {
			return db.UpdateUserPassword(ctx, "nobody", hash, false)
		}, true, nil},
		{"delete", func(ctx context.Context, db *database.DB) error {
			return db.DeleteUser(ctx, "alice")
		}, false, []string{"alice"}},
		{"delete of an unknown user", func(ctx context.Context, db *database.DB) error {
			return db.DeleteUser(ctx, "nobody")
		}, true, nil},
		{"delete of the last admin", func(ctx context.Context, db *database.DB) error {
			return db.DeleteUser(ctx, "root")
		}, true, nil},
		{"deactivate", func(ctx context.Context, db *database.DB) error {
			_, err := db.ChangeUser(ctx, "alice", users.Change{Active: new(false)})
			return err
		}, false, []string{"alice"}},
		{"deactivate an unknown user", func(ctx context.Context, db *database.DB) error {
			_, err := db.ChangeUser(ctx, "nobody", users.Change{Active: new(false)})
			return err
		}, true, nil},
		{"credential reset", func(ctx context.Context, db *database.DB) error {
			return db.ResetCredentials(ctx, "alice", hash)
		}, false, []string{"alice"}},
		{"admin claim", func(ctx context.Context, db *database.DB) error {
			return db.ClaimAdmin(ctx, "alice", hash)
		}, false, []string{"alice"}},
		{"credential reset of an unknown user", func(ctx context.Context, db *database.DB) error {
			return db.ResetCredentials(ctx, "nobody", hash)
		}, true, nil},
		{"factor reset", func(ctx context.Context, db *database.DB) error {
			_, err := db.ChangeUser(ctx, "alice", users.Change{RemoveFactors: true})
			return err
		}, false, []string{"alice"}},
		{"token version bump", func(ctx context.Context, db *database.DB) error {
			return db.IncrementTokenVersion(ctx, "alice")
		}, false, []string{"alice"}},
		{"issuer sign-out", func(ctx context.Context, db *database.DB) error {
			_, err := db.EndIssuerSessions(ctx, testIssuer)
			return err
		}, false, []string{"oidc-one", "oidc-two"}},
		{"issuer sign-out with no accounts", func(ctx context.Context, db *database.DB) error {
			_, err := db.EndIssuerSessions(ctx, "https://other.example.test/")
			return err
		}, false, nil},
		{"write to a closed database", func(ctx context.Context, db *database.DB) error {
			if err := db.Close(); err != nil {
				return err
			}
			return db.UpdateUserPassword(ctx, "alice", hash, false)
		}, true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, cleanup := testDB(t)
			defer cleanup()
			ctx := t.Context()
			for _, u := range []struct{ name, role string }{{"root", roles.Admin}, {"alice", roles.Operator}} {
				_, err := db.CreateUser(ctx, u.name, hash, u.role)
				require.NoError(t, err)
			}
			for i, sub := range []string{"one", "two"} {
				_, err := db.CreateOIDCUser(ctx, "oidc-"+sub, roles.Viewer,
					sso.Identity{Issuer: testIssuer, Subject: sub, Email: sub + "@example.test", DisplayName: sub})
				require.NoError(t, err, "oidc user %d", i)
			}

			var ended []string
			db.OnSessionsEnded(func(username string) { ended = append(ended, username) })

			err := tt.write(ctx, db)
			require.Equal(t, tt.wantErr, err != nil, "write error: %v", err)
			slices.Sort(ended)
			require.Equal(t, tt.want, ended)
		})
	}
}
