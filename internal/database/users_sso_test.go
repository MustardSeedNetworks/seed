package database_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

const testIssuer = "https://auth.example.test/application/o/seed/"

func TestOIDCUserStore(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := t.Context()

	in := sso.Identity{Issuer: testIssuer, Subject: "sub-1", Email: "a@example.test", DisplayName: "A"}
	created, err := db.CreateOIDCUser(ctx, sso.Username(in.Issuer, in.Subject), roles.Operator, in)
	require.NoError(t, err)
	require.Equal(t, sso.AuthProviderOIDC, created.AuthProvider)
	require.Equal(t, roles.Operator, created.Role)
	require.Equal(t, testIssuer, created.OIDCIssuer)
	require.Equal(t, "sub-1", created.ExternalID)

	_, err = db.CreateOIDCUser(ctx, "oidc-other", roles.Viewer, in)
	require.ErrorIs(t, err, sso.ErrIdentityTaken, "one identity, one account")

	found, err := db.FindByIdentity(ctx, testIssuer, "sub-1")
	require.NoError(t, err)
	require.Equal(t, created.Username, found.Username)

	_, err = db.FindByIdentity(ctx, "https://other.example.test/", "sub-1")
	require.ErrorIs(t, err, users.ErrUserNotFound, "the issuer is part of the identity")

	require.NoError(t, db.RefreshProfile(ctx, created.Username, "", "B"))
	found, err = db.FindByIdentity(ctx, testIssuer, "sub-1")
	require.NoError(t, err)
	require.Empty(t, found.Email)
	require.Equal(t, "B", found.DisplayName)

	require.ErrorIs(t, db.LinkIdentity(ctx, created.Username, testIssuer, "sub-2"), sso.ErrNotLocal)
}

func TestLinkIdentity(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := t.Context()

	_, err := db.CreateUser(ctx, "kris", "hash", roles.Admin)
	require.NoError(t, err)
	_, err = db.CreateUser(ctx, "ops", "hash", roles.Operator)
	require.NoError(t, err)

	require.NoError(t, db.LinkIdentity(ctx, "kris", testIssuer, "sub-k"))
	require.ErrorIs(t, db.LinkIdentity(ctx, "ops", testIssuer, "sub-k"), sso.ErrIdentityTaken)
	require.ErrorIs(t, db.LinkIdentity(ctx, "nobody", testIssuer, "sub-n"), users.ErrUserNotFound)

	found, err := db.FindByIdentity(ctx, testIssuer, "sub-k")
	require.NoError(t, err)
	require.Equal(t, "kris", found.Username)
	require.Equal(t, "local", found.AuthProvider)

	require.NoError(t, db.UnlinkIdentity(ctx, "kris"))
	_, err = db.FindByIdentity(ctx, testIssuer, "sub-k")
	require.ErrorIs(t, err, users.ErrUserNotFound)
	require.ErrorIs(t, db.UnlinkIdentity(ctx, "nobody"), users.ErrUserNotFound)

	kris, err := db.GetUser(ctx, "kris")
	require.NoError(t, err)
	require.Empty(t, kris.OIDCIssuer)
	require.Empty(t, kris.ExternalID)
}
