package database_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

func TestDeviceAuthorizationsRoundTrip(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	repo := db.DeviceAuthorizations()
	at := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	flagged := discovery.DeviceAuthorization{
		MAC: "02:00:00:00:00:0A", Class: discovery.AuthorizationFlagged, SetBy: "alice", SetAt: at,
	}

	before, err := repo.Set(t.Context(), flagged)
	require.NoError(t, err)
	require.Equal(t, discovery.AuthorizationUnknown, before)

	authorized := flagged
	authorized.Class, authorized.SetBy, authorized.SetAt = discovery.AuthorizationAuthorized, "bob", at.Add(time.Hour)
	before, err = repo.Set(t.Context(), authorized)
	require.NoError(t, err)
	require.Equal(t, discovery.AuthorizationFlagged, before)
	list, err := repo.List(t.Context())
	require.NoError(t, err)
	require.Equal(t, []discovery.DeviceAuthorization{authorized}, list)

	bad := flagged
	bad.Class = "trusted"
	_, err = repo.Set(t.Context(), bad)
	require.Error(t, err, "the schema took a class that does not exist")

	cleared := flagged
	cleared.Class = discovery.AuthorizationUnknown
	before, err = repo.Set(t.Context(), cleared)
	require.NoError(t, err)
	require.Equal(t, discovery.AuthorizationAuthorized, before)
	list, err = repo.List(t.Context())
	require.NoError(t, err)
	require.Empty(t, list)
}
