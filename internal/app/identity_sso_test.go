package app_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
)

// These pin the admission seam end to end, over a real database: the policy
// in internal/identity/sso runs against the store the callback uses.

func TestIdentitySSOWithoutDatabase(t *testing.T) {
	t.Parallel()
	svc := app.NewIdentitySSO(func() *app.Persistence { return nil })
	_, err := svc.Admit(t.Context(), sso.Identity{Issuer: "https://idp.example.test/", Subject: "s"}, nil)
	require.ErrorIs(t, err, sso.ErrUnavailable)
}

func TestIdentitySSOAdmitsByGroupThenFollowsTheGroups(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.CreateUser(t.Context(), "admin", "hash", roles.Admin)
	require.NoError(t, err)
	svc := app.NewIdentitySSO(func() *app.Persistence { return app.NewPersistence(db) })

	mapping := []sso.Mapping{{Group: "ops", Role: roles.Operator}, {Group: "view", Role: roles.Viewer}}
	in := sso.Identity{Issuer: "https://idp.example.test/", Subject: "s-1", Groups: []string{"ops"}}

	user, err := svc.Admit(t.Context(), in, mapping)
	require.NoError(t, err)
	require.Equal(t, roles.Operator, user.Role)

	in.Groups = []string{"view"}
	user, err = svc.Admit(t.Context(), in, mapping)
	require.NoError(t, err)
	require.Equal(t, roles.Viewer, user.Role)
	stored, err := db.GetUser(t.Context(), user.Username)
	require.NoError(t, err)
	require.Equal(t, roles.Viewer, stored.Role)

	in.Groups = nil
	_, err = svc.Admit(t.Context(), in, mapping)
	require.ErrorIs(t, err, sso.ErrNotAdmitted)
	after, err := db.GetUser(t.Context(), user.Username)
	require.NoError(t, err)
	require.Greater(t, after.TokenVersion, stored.TokenVersion, "a refused sign-in ends the account's sessions")
}

func TestIdentitySSOLinkedLocalAccount(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.CreateUser(t.Context(), "kris", "hash", roles.Admin)
	require.NoError(t, err)
	svc := app.NewIdentitySSO(func() *app.Persistence { return app.NewPersistence(db) })

	require.NoError(t, svc.Link(t.Context(), "kris", "https://idp.example.test/", "s-k"))
	user, err := svc.Admit(t.Context(),
		sso.Identity{Issuer: "https://idp.example.test/", Subject: "s-k", Groups: []string{"view"}},
		[]sso.Mapping{{Group: "view", Role: roles.Viewer}})
	require.NoError(t, err)
	require.Equal(t, "kris", user.Username)
	require.Equal(t, roles.Admin, user.Role, "a linked account keeps its own role")

	require.NoError(t, svc.Unlink(t.Context(), "kris"))
	_, err = svc.Admit(t.Context(), sso.Identity{Issuer: "https://idp.example.test/", Subject: "s-k"}, nil)
	require.ErrorIs(t, err, sso.ErrNotAdmitted)
}
