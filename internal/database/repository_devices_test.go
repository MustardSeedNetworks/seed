package database_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

const heardMAC = "02:00:00:00:00:05"

// A device that answers without its MAC address, because it is missing from the
// ARP table or is another one at another site, takes nothing from the record that
// has one.
func TestADeviceWithoutMACLeavesOneWithMACAlone(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	repo := db.Devices()
	save := func(mac, hostname string) {
		t.Helper()
		require.NoError(t, repo.UpsertByMAC(t.Context(), &database.Device{
			ID: mac, IPAddress: "192.168.1.50", MACAddress: mac, Hostname: hostname,
		}))
	}
	save(heardMAC, "printer")
	save("", "ping only")
	save("", "ping only again")
	save(heardMAC, "printer again")

	require.Equal(t, 1, countRows(t, db, `SELECT COUNT(*) FROM devices
		WHERE mac_address = '`+heardMAC+`' AND hostname = 'printer again'`))
	require.Equal(t, 2, countRows(t, db, "SELECT COUNT(*) FROM devices"))
}

// Until 0.308.0 such an answer cleared the MAC address, and no save with it
// worked again.
func TestADeviceGetsItsLostMACBack(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	seen := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	_, err := db.Exec(t.Context(), `INSERT INTO devices (id, ip_address, mac_address, first_seen, last_seen)
		VALUES (?1, '192.168.1.50', '', ?2, ?2)`, heardMAC, seen.Format(time.RFC3339))
	require.NoError(t, err)

	require.NoError(t, db.Devices().UpsertByMAC(t.Context(), &database.Device{
		ID: heardMAC, IPAddress: "192.168.1.51", MACAddress: heardMAC, LastSeen: seen.Add(time.Hour),
	}))
	got, err := db.Devices().GetByIP(t.Context(), "192.168.1.51")
	require.NoError(t, err)
	require.Equal(t, heardMAC, got.ID)
	require.Equal(t, heardMAC, got.MACAddress)
	require.True(t, got.FirstSeen.Equal(seen))
	require.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM devices"))
}

func TestDevicesKeepWhenTheyWereHeard(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	heard := time.Date(2026, 10, 1, 9, 0, 0, 0, time.FixedZone("", 7200))
	stored := func(lastSeen time.Time) *database.Device {
		t.Helper()
		require.NoError(t, db.Devices().UpsertByMAC(t.Context(), &database.Device{
			IPAddress: "192.168.1.50", MACAddress: heardMAC, LastSeen: lastSeen,
		}))
		got, err := db.Devices().GetByIP(t.Context(), "192.168.1.50")
		require.NoError(t, err)
		return got
	}
	first := stored(heard)
	require.True(t, first.LastSeen.Equal(heard))
	require.True(t, first.FirstSeen.Equal(heard))
	require.True(t, stored(heard).LastSeen.Equal(heard), "saved again, not heard again")
	require.True(t, stored(heard.Add(-time.Hour)).LastSeen.Equal(heard), "an older copy, saved later")
	require.True(t, stored(heard.Add(time.Hour)).LastSeen.Equal(heard.Add(time.Hour)))
	require.Equal(t, 1, countRows(t, db, "SELECT COUNT(*) FROM devices WHERE last_seen LIKE '%Z'"))
}

// A time from a clock that ran ahead does not hold back the right one.
func TestADeviceHeardInTheFutureGetsTheRightTime(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	save := func(lastSeen time.Time) {
		t.Helper()
		require.NoError(t, db.Devices().UpsertByMAC(t.Context(), &database.Device{
			IPAddress: "192.168.1.50", MACAddress: heardMAC, LastSeen: lastSeen,
		}))
	}
	heard := time.Now().Add(-time.Minute).Truncate(time.Second)
	save(heard.AddDate(2, 0, 0))
	save(heard)
	got, err := db.Devices().GetByIP(t.Context(), "192.168.1.50")
	require.NoError(t, err)
	require.True(t, got.LastSeen.Equal(heard))
}

// The record of a device that lost its MAC address is not another device's that
// answers without one at the same address.
func TestADeviceWithoutMACLeavesARecordThatLostItsAlone(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	_, err := db.Exec(t.Context(), `INSERT INTO devices (id, ip_address, mac_address, hostname, first_seen, last_seen)
		VALUES (?, '192.168.1.50', '', 'printer', '2026-10-01T09:00:00Z', '2026-10-01T09:00:00Z')`, heardMAC)
	require.NoError(t, err)
	require.NoError(t, db.Devices().UpsertByMAC(t.Context(), &database.Device{
		IPAddress: "192.168.1.50", Hostname: "somebody else",
	}))
	require.Equal(t, 1, countRows(t, db, `SELECT COUNT(*) FROM devices
		WHERE id = '`+heardMAC+`' AND hostname = 'printer' AND last_seen = '2026-10-01T09:00:00Z'`))
	require.Equal(t, 2, countRows(t, db, "SELECT COUNT(*) FROM devices"))
}

// Windows stored MAC addresses in lower case until 0.308.0. Those records are
// found, and of two for one device the one heard last goes on.
func TestADeviceStoredInLowerCaseIsFound(t *testing.T) {
	const upper = "AA:BB:CC:DD:EE:01"
	for name, tc := range map[string]struct {
		stored map[string]string
		want   string
	}{
		"only lower case":       {map[string]string{strings.ToLower(upper): "2026-10-01T09:00:00Z"}, strings.ToLower(upper)},
		"lower case heard last": {map[string]string{strings.ToLower(upper): "2026-10-02T09:00:00Z", upper: "2026-10-01T09:00:00Z"}, strings.ToLower(upper)},
		"upper case heard last": {map[string]string{strings.ToLower(upper): "2026-10-01T09:00:00Z", upper: "2026-10-02T09:00:00Z"}, upper},
	} {
		t.Run(name, func(t *testing.T) {
			db, cleanup := testDB(t)
			defer cleanup()
			for mac, seen := range tc.stored {
				_, err := db.Exec(t.Context(), `INSERT INTO devices (id, ip_address, mac_address, first_seen, last_seen)
					VALUES (?1, '192.168.1.50', ?1, ?2, ?2)`, mac, seen)
				require.NoError(t, err)
			}
			for range 2 {
				device := &database.Device{ID: upper, IPAddress: "192.168.1.51", MACAddress: upper}
				require.NoError(t, db.Devices().UpsertByMAC(t.Context(), device))
				require.Equal(t, tc.want, device.ID)
			}
			require.Equal(t, len(tc.stored), countRows(t, db, "SELECT COUNT(*) FROM devices"))
			require.Equal(
				t,
				1,
				countRows(
					t,
					db,
					"SELECT COUNT(*) FROM devices WHERE ip_address = '192.168.1.51' AND mac_address = '"+upper+"'",
				),
			)
		})
	}
	t.Run("stored in upper case", func(t *testing.T) {
		db, cleanup := testDB(t)
		defer cleanup()
		lower := strings.ToLower(upper)
		require.NoError(
			t,
			db.Devices().
				UpsertByMAC(t.Context(), &database.Device{ID: lower, IPAddress: "192.168.1.50", MACAddress: lower}),
		)
		require.Equal(
			t,
			1,
			countRows(t, db, "SELECT COUNT(*) FROM devices WHERE id = '"+upper+"' AND mac_address = '"+upper+"'"),
		)
	})
}

// A scan and a vulnerability scan can save the same new device at once.
func TestTwoSavesAtOnceMakeOneRecord(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	ctx := context.WithoutCancel(t.Context())
	const devices = 25
	for i := range devices {
		for _, mac := range []string{"", fmt.Sprintf("02:00:00:00:01:%02X", i)} {
			var saves sync.WaitGroup
			errs := make([]error, 2)
			for n := range errs {
				saves.Go(func() {
					errs[n] = db.Devices().UpsertByMAC(ctx, &database.Device{
						ID: mac, IPAddress: fmt.Sprintf("192.168.1.%d", i+1), MACAddress: mac,
					})
				})
			}
			saves.Wait()
			require.NoError(t, errs[0])
			require.NoError(t, errs[1])
		}
	}
	require.Equal(t, 2*devices, countRows(t, db, "SELECT COUNT(*) FROM devices"))
}

// Before 0.240.0 a device that got the IP address of another took over its record,
// and its ID with it. The other device then needs a new one.
func TestADeviceWhoseIDIsTakenGetsARecord(t *testing.T) {
	db, cleanup := testDB(t)
	defer cleanup()
	const next = "02:00:00:00:00:06"
	_, err := db.Exec(t.Context(), `INSERT INTO devices (id, ip_address, mac_address, first_seen, last_seen)
		VALUES (?, '192.168.1.50', ?, '2026-10-01T09:00:00Z', '2026-10-01T09:00:00Z')`, heardMAC, next)
	require.NoError(t, err)
	var id string
	for range 2 {
		device := &database.Device{ID: heardMAC, IPAddress: "192.168.1.51", MACAddress: heardMAC}
		require.NoError(t, db.Devices().UpsertByMAC(t.Context(), device))
		require.NotEqual(t, heardMAC, device.ID)
		if id != "" {
			require.Equal(t, id, device.ID, "the same record the second time")
		}
		id = device.ID
	}
	other, err := db.Devices().GetByIP(t.Context(), "192.168.1.50")
	require.NoError(t, err)
	require.Equal(t, heardMAC, other.ID)
	require.Equal(t, next, other.MACAddress)
	require.Equal(t, 2, countRows(t, db, "SELECT COUNT(*) FROM devices"))
}
