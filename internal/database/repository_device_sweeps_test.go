package database_test

import (
	"fmt"
	"slices"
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
			swept.Device.Place.Network = network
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
				Place:      discovery.Place{Network: siteA()},
			},
			Heard:   true,
			Hearing: discovery.Hearing{SNMPOnly: snmpOnly},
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
	require.Zero(t, s.missed(quietMAC), "Seed knows no address of it, so nothing shows that it has gone")
	s.now = s.now.Add(24 * time.Hour)
	require.NoError(t, s.db.Devices().RecordSweep(t.Context(), database.DeviceSweep{
		At: s.now, Covered: []discovery.DeviceNetwork{siteA()}, LinkLocalGone: []string{quietMAC},
	}))
	require.Equal(t, 1, s.missed(quietMAC), "the system gave up on the address that it keeps")
}

// overIPv6 stores a sweep in which mac was heard at these addresses only.
func (s *sweepTest) overIPv6(mac string, addresses ...string) {
	s.Helper()
	require.NoError(s, s.db.Devices().RecordSweep(s.Context(), database.DeviceSweep{
		At: s.now, Covered: []discovery.DeviceNetwork{siteA()}, Devices: []database.SweptDevice{{
			Heard: true, Hearing: discovery.Hearing{IPv6Only: true, IPv6: addresses},
			Device: database.Device{ID: mac, MACAddress: mac, LastSeen: s.now},
		}},
	}))
}

// The MAC address tells who it is, so the device does not wait for its network.
func TestADeviceHeardOverIPv6OnlyHasOneRecord(t *testing.T) {
	t.Parallel()
	for name, known := range map[string]bool{"new": false, "known at another site": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSweepTest(t)
			networks := func() []string {
				t.Helper()
				var stored []string
				rows, err := s.db.Query(t.Context(), `SELECT d.id || ' ' || COALESCE(n.gateway_mac, 'none')
					FROM devices d LEFT JOIN device_networks n ON n.id = d.network_id`)
				require.NoError(t, err)
				defer func() { require.NoError(t, rows.Close()) }()
				for rows.Next() {
					var record string
					require.NoError(t, rows.Scan(&record))
					stored = append(stored, record)
				}
				require.NoError(t, rows.Err())
				return stored
			}
			before := "none"
			if known {
				require.NoError(t, s.sweep(siteA(), true, nil, quietMAC))
				before = siteA().GatewayMAC
			}
			s.now = s.now.Add(time.Hour)
			s.overIPv6(quietMAC, "fe80::2")
			require.Equal(t, []string{quietMAC + " " + before}, networks())

			siteB := discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: "02:00:00:00:00:BB"}
			s.now = s.now.Add(time.Hour)
			require.NoError(t, s.sweep(siteB, true, nil, quietMAC))
			require.Equal(t, []string{quietMAC + " " + siteB.GatewayMAC}, networks(), "heard over IPv4 there")
		})
	}
}

func (s *sweepTest) remembered(mac string) []string {
	s.Helper()
	all, err := s.db.Devices().IPv6Addresses(s.Context(), "")
	require.NoError(s, err)
	var out []string
	for _, a := range all {
		if a.MAC == mac {
			out = append(out, a.Address)
		}
	}
	return out
}

func TestTheIPv6AddressesOfADevice(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	require.Empty(t, s.remembered(quietMAC))
	for day := range 40 { // a new address every day
		s.now = s.now.Add(24 * time.Hour)
		s.overIPv6(quietMAC, "fe80::2", fmt.Sprintf("2001:db8::%x", day+1))
	}
	require.Zero(t, s.missed(quietMAC))
	require.Equal(t, []string{"fe80::2", "2001:db8::a", "2001:db8::b", "2001:db8::c"}, s.remembered(quietMAC))
	require.Equal(t, 32, countRows(t, s.db, "SELECT COUNT(*) FROM device_ipv6_addresses"))

	s.overIPv6(liveMAC, "fe80::2", "2001:db8::28")
	require.Equal(t, []string{"fe80::2", "2001:db8::28"}, s.remembered(liveMAC))
	require.Equal(t, []string{"fe80::2", "2001:db8::a", "2001:db8::b", "2001:db8::c"}, s.remembered(quietMAC),
		"the link-local address can be at both, at two sites")

	_, err := s.db.Exec(t.Context(), "DELETE FROM devices WHERE id = ?", quietMAC)
	require.NoError(t, err)
	require.Equal(t, 2, countRows(t, s.db, "SELECT COUNT(*) FROM device_ipv6_addresses"))
}

// silence stores a sweep in which only liveMAC was heard, and nothing shows that quietMAC
// is not at its link-local address.
func (s *sweepTest) silence(asked ...discovery.IPv6Address) {
	s.Helper()
	s.now = s.now.Add(24 * time.Hour)
	require.NoError(s, s.db.Devices().RecordSweep(s.Context(), database.DeviceSweep{
		At: s.now, Covered: []discovery.DeviceNetwork{siteA()}, AskedIPv6: asked,
		Devices: []database.SweptDevice{
			{
				Heard: true,
				Device: database.Device{
					ID: liveMAC, MACAddress: liveMAC, IPAddress: "192.0.2.1", LastSeen: s.now,
					Place: discovery.Place{Network: siteA()},
				},
			},
			// discovery still remembers its address
			{
				Device: database.Device{
					ID:         quietMAC,
					MACAddress: quietMAC,
					IPAddress:  "192.0.2.2",
					LastSeen:   s.inMemory[quietMAC],
				},
			},
		},
	}))
}

// A Windows computer that has left would stay for ever if its link-local address, which
// Seed may never learn, were asked for.
func TestWithoutItsLinkLocalAddressTheLastHearingDecides(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	s.silence()
	require.Equal(t, 1, s.missed(quietMAC), "ARP heard it last")

	s.overIPv6(quietMAC, "2001:db8::2")
	s.inMemory[quietMAC] = s.now
	s.silence()
	s.silence()
	require.Zero(t, s.missed(quietMAC), "it may use only IPv6 now, at another address")

	s.overIPv6(liveMAC, "2001:db8::2")
	require.Empty(t, s.remembered(quietMAC), "another device got its only address")
	s.silence()
	require.Zero(t, s.missed(quietMAC))

	s.now = s.now.Add(24 * time.Hour)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	s.silence()
	require.Equal(t, 1, s.missed(quietMAC))
}

// All addresses of a device are asked in turn. What was asked is in the database, so a
// restart changes nothing.
func TestAllIPv6AddressesOfADeviceHaveTheirTurn(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	addresses := []string{"fe80::2"}
	for i := range 31 {
		addresses = append(addresses, fmt.Sprintf("2001:db8::%x", i+1))
	}
	s.overIPv6(quietMAC, addresses...)
	asked, sweeps := map[string]int{}, 0
	for ; len(asked) < len(addresses); sweeps++ {
		require.Less(t, sweeps, 11)
		offered := s.remembered(quietMAC)
		require.Len(t, offered, 4)
		require.Contains(t, offered, "fe80::2")
		var turn []discovery.IPv6Address
		for _, address := range offered {
			asked[address]++
			turn = append(turn, discovery.IPv6Address{MAC: quietMAC, Address: address})
		}
		s.silence(turn...)
	}
	require.Equal(t, 11, sweeps)

	offered := s.remembered(quietMAC)
	s.silence() // the time ran out before their turn
	require.Equal(t, offered, s.remembered(quietMAC))
}

// An address that was asked while the clock was years ahead has its turn like the others.
func TestAClockThatWasAheadTakesNoTurnAway(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	now := s.now
	s.now = now.AddDate(20, 0, 0)
	s.overIPv6(quietMAC, "2001:db8::1")
	s.now = now
	s.overIPv6(quietMAC, "fe80::2", "2001:db8::2", "2001:db8::3", "2001:db8::4", "2001:db8::5")
	offered := map[string]bool{}
	for range 4 {
		var turn []discovery.IPv6Address
		for _, address := range s.remembered(quietMAC) {
			offered[address] = true
			turn = append(turn, discovery.IPv6Address{MAC: quietMAC, Address: address})
		}
		s.silence(turn...)
	}
	require.Len(t, offered, 6)
}

// A device can be gone from one link-local address and there at another, where it answers
// no ping. Its silence would count if a sweep asked only the first.
func TestAllLinkLocalAddressesOfADeviceAreAsked(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	s.overIPv6(quietMAC, "2001:db8::1", "2001:db8::2", "2001:db8::3", "2001:db8::4", "2001:db8::5",
		"fe80::1", "fe80::2", "fe80::3", "fe80::4", "fe80::5")
	require.Equal(t, []string{
		"fe80::1", "fe80::2", "fe80::3", "fe80::4", "fe80::5", "2001:db8::1", "2001:db8::2", "2001:db8::3",
	}, s.remembered(quietMAC))
}

// A computer that goes from site to site knows many devices that cannot answer here.
func TestOnlyDevicesOfTheSiteAreAsked(t *testing.T) {
	t.Parallel()
	s, siteB := newSweepTest(t), siteA()
	siteB.GatewayMAC = "02:00:00:00:00:BB"
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC))
	require.NoError(t, s.sweep(siteB, true, nil, quietMAC))
	const nowhere = "02:00:00:00:00:03"
	for i, mac := range []string{liveMAC, quietMAC, nowhere} {
		s.overIPv6(mac, fmt.Sprintf("fe80::%d", i+1))
	}
	for gateway, want := range map[string][]string{
		siteA().GatewayMAC: {liveMAC, nowhere}, siteB.GatewayMAC: {quietMAC, nowhere},
		"02:00:00:00:00:CC": {nowhere}, "": {liveMAC, quietMAC, nowhere},
	} {
		asked, err := s.db.Devices().IPv6Addresses(t.Context(), gateway)
		require.NoError(t, err)
		var macs []string
		for _, a := range asked {
			macs = append(macs, a.MAC)
		}
		require.ElementsMatch(t, want, macs, gateway)
	}
}

func TestAnAddressHeardByAWrongClockLosesItsPlace(t *testing.T) {
	t.Parallel()
	s := newSweepTest(t)
	require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
	now := s.now
	s.now = now.AddDate(20, 0, 0)
	s.overIPv6(quietMAC, "2001:db8:9::1")
	for day := range 33 {
		s.now = now.AddDate(0, 0, day)
		s.overIPv6(quietMAC, fmt.Sprintf("2001:db8::%x", day+1))
	}
	require.Zero(t, countRows(t, s.db, "SELECT COUNT(*) FROM device_ipv6_addresses WHERE address = '2001:db8:9::1'"))
}

// Anybody on the link can claim addresses with the MAC address of another device. If they
// take the places of its own, nobody asks where it is.
func TestClaimedAddressesDoNotMakeADeviceSilent(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		format string
		claims int
		missed int
	}{
		"other addresses leave the link-local one": {"2001:db8::%x", 40, 1},
		"room for all link-local ones":             {"fe80::1:%x", 30, 1},
		"its own may be lost":                      {"fe80::1:%x", 40, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSweepTest(t)
			require.NoError(t, s.sweep(siteA(), true, nil, liveMAC, quietMAC))
			s.overIPv6(quietMAC, "fe80::2")
			s.now = s.now.Add(time.Hour)
			claimed := make([]string, tc.claims)
			for i := range claimed {
				claimed[i] = fmt.Sprintf(tc.format, i+1)
			}
			s.overIPv6(quietMAC, claimed...)
			require.Equal(t, tc.missed == 1, slices.Contains(s.remembered(quietMAC), "fe80::2"))

			s.now = s.now.Add(24 * time.Hour)
			require.NoError(t, s.db.Devices().RecordSweep(t.Context(), database.DeviceSweep{
				At: s.now, Covered: []discovery.DeviceNetwork{siteA()}, LinkLocalGone: []string{quietMAC},
			}))
			require.Equal(t, tc.missed, s.missed(quietMAC))
		})
	}
}
