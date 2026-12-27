package database

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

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
	require.Equal(t, 1, targetsOn(t, db, here), "one took it")
	newRouter := polling.Network{Prefix: here.Prefix, GatewayMAC: "02:00:00:00:00:B1"}
	for _, device := range []struct {
		mac  string
		took bool
	}{{"02:00:00:00:00:C2", false}, {"02:00:00:00:00:C1", true}} {
		took, setErr := db.PollingTargets().SetNetwork(
			t.Context(), DefaultClientID, "192.0.2.9", device.mac, newRouter)
		require.NoError(t, setErr)
		require.Equal(t, device.took, took, device.mac)
	}
	require.Equal(t, 0, targetsOn(t, db, here), "it follows its device")
	here = newRouter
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

// SQLite has to read the times as the code writes them, or no target would ever settle.
func TestATargetSettlesWithTheTimesThatAreStored(t *testing.T) {
	t.Parallel()
	db, err := Open(filepath.Join(t.TempDir(), "seed.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	const mac = "02:00:00:00:00:C1"
	elsewhere := time.FixedZone("", 5*60*60)
	for i, heard := range []time.Time{{}, time.Now(), time.Now().In(elsewhere)} {
		address := fmt.Sprintf("192.0.2.%d", i+1)
		require.NoError(t, db.Devices().Create(t.Context(),
			&Device{IPAddress: address, MACAddress: mac, FirstSeen: heard}))
		require.NoError(t, db.PollingTargets().Create(t.Context(),
			&polling.Target{ClientID: DefaultClientID, Name: address, IPAddress: address, Found: true}))
		took, setErr := db.PollingTargets().SetNetwork(t.Context(), DefaultClientID, address, mac,
			polling.Network{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:A1"})
		require.NoError(t, setErr)
		require.True(t, took, "%v", heard)
	}
	var unread int
	require.NoError(t, db.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM devices WHERE unixepoch(first_seen) IS NULL)
		     + (SELECT count(*) FROM polling_targets WHERE unixepoch(created_at) IS NULL)`).Scan(&unread))
	require.Zero(t, unread)
}

func targetsOn(t *testing.T, db *DB, network polling.Network) int {
	t.Helper()
	targets, err := db.PollingTargets().ListAll(t.Context(), DefaultClientID)
	require.NoError(t, err)
	n := 0
	for _, target := range targets {
		if target.Network == network {
			n++
		}
	}
	return n
}
