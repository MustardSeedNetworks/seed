package database

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/polling"
)

// Two targets for one address stay, with what each was set to.
func TestTargetsFromBeforeNetworksAreKept(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seed.db")
	conn := openRaw(t, path)
	provider, err := gooseProvider(conn)
	require.NoError(t, err)
	_, err = provider.UpTo(t.Context(), 62)
	require.NoError(t, err)
	_, err = conn.ExecContext(t.Context(), `
		INSERT INTO devices (id, ip_address, mac_address, first_seen, last_seen)
		VALUES ('d', '192.0.2.9', '02:00:00:00:00:C1', '2026-12-01T00:00:00Z', '2026-12-01T00:00:00Z');
		INSERT INTO polling_targets (id, name, ip_address, snmp_version, created_at, updated_at) VALUES
			('a', 'by scan', '192.0.2.9', 'v2c', '2026-12-02T00:00:00Z', '2026-12-02T00:00:00Z'),
			('b', 'as well', '192.0.2.9', 'v3', '2026-12-03T00:00:00Z', '2026-12-03T00:00:00Z'),
			('c', 'by hand', '192.0.2.10', 'v2c', '2026-12-02T00:00:00Z', '2026-12-02T00:00:00Z')`)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	db, err := Open(path)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	targets, err := db.PollingTargets().ListAll(t.Context(), DefaultClientID)
	require.NoError(t, err)
	found := map[string]bool{}
	for _, target := range targets {
		found[target.Name+" "+target.SNMPVersion] = target.Found
		require.Empty(t, target.Network)
	}
	require.Equal(t, map[string]bool{"by scan v2c": true, "as well v3": true, "by hand v2c": false}, found)

	here := polling.Network{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:A1"}
	for _, want := range []bool{true, false} {
		took, setErr := db.PollingTargets().SetNetwork(
			t.Context(), DefaultClientID, "192.0.2.9", "02:00:00:00:00:C1", here)
		require.NoError(t, setErr)
		require.Equal(t, want, took, "one for each network")
	}
	again := &polling.Target{
		ClientID: DefaultClientID, Name: "again", IPAddress: "192.0.2.9", Found: true, Network: here,
	}
	require.ErrorContains(
		t,
		db.PollingTargets().Create(t.Context(), again),
		"UNIQUE",
		"the database refuses it as well",
	)
	again.Found, again.Network = false, polling.Network{}
	require.NoError(t, db.PollingTargets().Create(t.Context(), again))
}
