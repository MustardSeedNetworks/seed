package database_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

const liveMAC, quietMAC = "02:00:00:00:00:01", "02:00:00:00:00:02"

type sweepTest struct {
	*testing.T

	db  *database.DB
	now time.Time
	// inMemory has the devices discovery still knows, and when it heard them.
	inMemory map[string]time.Time
}

func newSweepTest(t *testing.T) *sweepTest {
	return &sweepTest{t, dbtest.Open(t), time.Now().Add(-1000 * time.Hour), map[string]time.Time{}}
}

func siteA() discovery.DeviceNetwork {
	return discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:AA"}
}

// sweep stores a sweep of network in which the devices in heard were heard.
func (s *sweepTest) sweep(network discovery.DeviceNetwork, covered bool, notAsked []string, heard ...string) error {
	s.Helper()
	rec := database.DeviceSweep{At: s.now, NotAsked: notAsked}
	if covered {
		rec.Covered = []discovery.DeviceNetwork{network}
	}
	now := map[string]bool{}
	for _, mac := range heard {
		s.inMemory[mac], now[mac] = s.now, true
	}
	for mac, at := range s.inMemory {
		swept := database.SweptDevice{Heard: now[mac], Device: database.Device{
			ID: mac, MACAddress: mac, IPAddress: "192.0.2." + mac[len(mac)-1:], LastSeen: at,
		}}
		if now[mac] {
			swept.Hearing.Network = network
		}
		rec.Devices = append(rec.Devices, swept)
	}
	return s.db.Devices().RecordSweep(s.Context(), rec)
}

func (s *sweepTest) missed(mac string) int {
	s.Helper()
	var days int
	require.NoError(s, s.db.QueryRow(s.Context(), `SELECT missed_days FROM devices WHERE id = ?`, mac).Scan(&days))
	return days
}

func TestADayCountsOnceForADeviceThatWasNotHeard(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	for day := range 3 {
		s.now = s.now.Add(24 * time.Hour)
		for range 2 {
			require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
			s.now = s.now.Add(time.Second)
		}
		require.Equal(t, day+1, s.missed(quietMAC), "it is still in memory and is saved each time")
		require.Zero(t, s.missed(liveMAC))
	}
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	require.Zero(t, s.missed(quietMAC), "heard again")
}

func TestOnlyACoveredNetworkCounts(t *testing.T) {
	t.Parallel()
	siteB := siteA()
	siteB.GatewayMAC = "02:00:00:00:00:BB"
	for name, tc := range map[string]struct {
		network  discovery.DeviceNetwork
		covered  bool
		notAsked []string
		want     int
	}{
		"swept whole":                          {siteA(), true, nil, 1},
		"swept in part":                        {siteA(), false, nil, 0},
		"the same addresses at another site":   {siteB, true, nil, 0},
		"the SNMP probe did not get to it":     {siteA(), true, []string{"192.0.2.2"}, 0},
		"its IPv6 addresses were not asked":    {siteA(), true, []string{quietMAC}, 0},
		"the SNMP probe did not get to others": {siteA(), true, []string{"192.0.2.77"}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSweepTest(t)
			require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
			s.now = s.now.Add(24 * time.Hour)
			require.NoError(t, s.sweep(tc.network, tc.covered, tc.notAsked, liveMAC))
			require.Equal(t, tc.want, s.missed(quietMAC))
		})
	}
}

func TestADeviceGoesWithTheNetworkItWasHeardIn(t *testing.T) {
	t.Parallel()
	siteB := discovery.DeviceNetwork{Prefix: "198.51.100.0/24", GatewayMAC: "02:00:00:00:00:BB"}
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	s.now = s.now.Add(24 * time.Hour)
	require.NoError(t, s.sweep(siteB, true, nil, quietMAC))
	s.now = s.now.Add(24 * time.Hour)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Zero(t, s.missed(quietMAC), "it lives at the other site now")

	require.NoError(t, s.sweep(discovery.DeviceNetwork{}, false, nil, liveMAC))
	require.Equal(t, 1, countRows(t, s.db, "SELECT COUNT(*) FROM devices WHERE network_id IS NULL"), "not known")
}

func TestADayDoesNotCountWhenADeviceCouldNotBeStored(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	_, err := s.db.Exec(t.Context(), `CREATE TRIGGER refuse BEFORE UPDATE OF last_seen ON devices
		WHEN NEW.id = '`+quietMAC+`' BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	require.NoError(t, err)
	s.now = s.now.Add(24 * time.Hour)
	require.ErrorContains(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC), "persisting device 192.0.2.2")
	require.Zero(t, s.missed(quietMAC))
	require.Equal(t, 1, countRows(t, s.db, "SELECT COUNT(*) FROM device_scan_days"))

	_, err = s.db.Exec(t.Context(), `DROP TRIGGER refuse`)
	require.NoError(t, err)
	delete(s.inMemory, quietMAC)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Equal(t, 1, s.missed(quietMAC), "the day counts at the next sweep")
}

// Nobody can hear a device that answers SNMP only while there is no credential.
func TestADeviceThatAnswersOnlySNMPNeedsACredentialToBeMissed(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	record := func(noSNMP bool, devices ...database.SweptDevice) {
		s.now = s.now.Add(24 * time.Hour)
		require.NoError(t, s.db.Devices().RecordSweep(t.Context(), database.DeviceSweep{
			At: s.now, Devices: devices, Covered: []discovery.DeviceNetwork{siteA()}, NoSNMP: noSNMP,
		}))
	}
	heard := func(mac string, snmpOnly bool) database.SweptDevice {
		return database.SweptDevice{
			Device: database.Device{
				ID:         mac,
				MACAddress: mac,
				IPAddress:  "192.0.2." + mac[len(mac)-1:],
				LastSeen:   s.now,
			},
			Heard:   true,
			Hearing: discovery.Hearing{Network: siteA(), SNMPOnly: snmpOnly},
		}
	}
	record(false, heard(liveMAC, false), heard(quietMAC, true))
	record(true)
	require.Equal(t, 1, s.missed(liveMAC))
	require.Zero(t, s.missed(quietMAC))
	record(false)
	require.Equal(t, 1, s.missed(quietMAC))
	require.Equal(t, 1, countRows(t, s.db, `SELECT COUNT(*) FROM devices WHERE id = '`+quietMAC+`' AND missed_on = '`+
		s.now.UTC().Format(time.DateOnly)+`'`))

	record(false, heard(quietMAC, false))
	record(true)
	require.Equal(t, 1, s.missed(quietMAC), "it answers a ping as well by now")
}

// An older Seed does not know missed_days; saving a time it heard the device sets it back.
func TestATimeOfHearingSetsTheMissedDaysBack(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	at := s.now.UTC()
	for name, tc := range map[string]struct {
		stored, saved string
		want          int
	}{
		"the same time":               {at.Format(time.RFC3339), at.Format(time.RFC3339), 4},
		"the same in another zone":    {at.Format(time.RFC3339), at.In(time.FixedZone("", 7200)).Format(time.RFC3339), 4},
		"later":                       {at.Format(time.RFC3339), at.Add(time.Hour).Format(time.RFC3339), 0},
		"after a clock in the future": {at.AddDate(9, 0, 0).Format(time.RFC3339), at.Format(time.RFC3339), 0},
	} {
		_, err := s.db.Exec(t.Context(), `UPDATE devices SET last_seen = ?`, tc.stored)
		require.NoError(t, err)
		_, err = s.db.Exec(t.Context(), `UPDATE devices SET missed_days = 4`)
		require.NoError(t, err)
		_, err = s.db.Exec(t.Context(), `UPDATE devices SET last_seen = ?, hostname = 'x'`, tc.saved)
		require.NoError(t, err)
		require.Equal(t, tc.want, s.missed(liveMAC), name)
	}
}

// The first sweep of each day may always ask the same half.
func TestALaterSweepOfTheDayCountsForThoseNotAskedBefore(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	first := s.now
	for day := range 3 {
		s.now = first.Add(time.Duration(day+1) * 24 * time.Hour)
		require.NoError(t, s.sweep(siteA(), true, []string{"192.0.2.2"}, liveMAC))
		require.Equal(t, day, s.missed(quietMAC))
		for range 2 {
			require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
			require.Equal(t, day+1, s.missed(quietMAC), "once a day")
		}
	}

	last := s.now
	s.now = last.AddDate(2, 0, 0) // the clock jumps ahead
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Equal(t, 4, s.missed(quietMAC), "one day for the wrong date")
	for range 2 {
		s.now = last
		require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
		s.now = last.AddDate(2, 0, 0)
		require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	}
	require.Equal(t, 4, s.missed(quietMAC))
}

func TestTheDayOnWhichADeviceWasHeardIsNotMissed(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	s.now = s.now.UTC().Truncate(24 * time.Hour)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	s.now = s.now.Add(12 * time.Hour)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Zero(t, s.missed(quietMAC))

	// The first scan of the next day that hears it does not cover the network.
	s.now = s.now.Add(12 * time.Hour)
	require.NoError(t, s.sweep(siteA(), false, nil, liveMAC, quietMAC))
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Zero(t, s.missed(quietMAC))
}

// A wrong clock must not keep a device that has gone.
func TestADeviceLastHeardInTheFutureCollectsMissedDays(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	right := s.now
	s.now = right.AddDate(2, 0, 0)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	s.now = right
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Equal(t, 1, s.missed(quietMAC))
}

// An IPv6 address does not say which IPv4 network the device is in.
func TestADeviceHeardOverIPv6OnlyKeepsItsPlace(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	s.now = s.now.Add(24 * time.Hour)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Equal(t, 1, s.missed(quietMAC))

	require.NoError(t, s.db.Devices().RecordSweep(t.Context(), database.DeviceSweep{
		At: s.now, Covered: []discovery.DeviceNetwork{siteA()}, Devices: []database.SweptDevice{{
			// Seed has started again since it heard the IPv4 address.
			Heard: true, Hearing: discovery.Hearing{IPv6Only: true},
			Device: database.Device{ID: quietMAC, MACAddress: quietMAC, LastSeen: s.now},
		}},
	}))
	require.Zero(t, s.missed(quietMAC))
	require.Equal(t, 1, countRows(
		t,
		s.db,
		"SELECT COUNT(*) FROM devices WHERE id = '"+quietMAC+"' AND ip_address = '192.0.2.2' AND network_id IS NOT NULL",
	))

	s.now = s.now.Add(24 * time.Hour)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.Equal(t, 1, s.missed(quietMAC), "it counts again once it is silent")
}
