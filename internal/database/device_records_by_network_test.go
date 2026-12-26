package database_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// addressTest stores a device behind a router, of which Seed knows only the address.
type addressTest struct {
	*testing.T

	db  *database.DB
	now time.Time
}

func newAddressTest(t *testing.T) *addressTest {
	return &addressTest{t, dbtest.Open(t), time.Now().Add(-time.Hour).Truncate(time.Second)}
}

func behindRouter(gatewayMAC string) discovery.DeviceNetwork {
	return discovery.DeviceNetwork{Prefix: "198.51.100.0/24", GatewayMAC: gatewayMAC}
}

// sweep stores a sweep that knows the device, and returns the ID of its record.
func (s *addressTest) sweep(name string, place discovery.Place, heard bool) string {
	s.Helper()
	rec := database.DeviceSweep{At: s.now, Devices: []database.SweptDevice{{Heard: heard, Device: database.Device{
		IPAddress: "198.51.100.7", Hostname: name, LastSeen: s.now, Place: place,
	}}}}
	require.NoError(s, s.db.Devices().RecordSweep(s.Context(), rec))
	return rec.Devices[0].Device.ID
}

func (s *addressTest) names() map[string]string {
	s.Helper()
	rows, err := s.db.Query(s.Context(), `SELECT id, hostname FROM devices`)
	require.NoError(s, err)
	defer func() { require.NoError(s, rows.Close()) }()
	names := map[string]string{}
	for rows.Next() {
		var id, name string
		require.NoError(s, rows.Scan(&id, &name))
		names[id] = name
	}
	require.NoError(s, rows.Err())
	return names
}

func TestTheSameAddressAtTwoSitesIsTwoDevices(t *testing.T) {
	t.Parallel()
	s := newAddressTest(t)
	atA := discovery.Place{Network: behindRouter("02:00:00:00:00:AA"), Since: s.now}
	atB := discovery.Place{Network: behindRouter("02:00:00:00:00:BB"), Since: s.now}
	a, b := s.sweep("printer", atA, true), s.sweep("camera", atB, true)
	require.Equal(t, map[string]string{a: "printer", b: "camera"}, s.names())

	require.Equal(t, a, s.sweep("printer-2", atA, true))
	require.Equal(t, b, s.sweep("camera-2", atB, false), "known, but not heard this time")
	require.Equal(t, map[string]string{a: "printer-2", b: "camera-2"}, s.names())
}

func TestARecordOfAnUnknownNetwork(t *testing.T) {
	t.Parallel()
	const second = time.Second
	for name, tc := range map[string]struct {
		since time.Duration // after the record was made
		same  bool
	}{
		"made since this computer came here": {since: -second, same: true},
		"made in the second that it came":    {since: 0},
		"made before, maybe at another site": {since: second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newAddressTest(t)
			before := s.sweep("printer", discovery.Place{}, true)
			require.Equal(t, before, s.sweep("printer", discovery.Place{}, true))
			here := discovery.Place{Network: behindRouter("02:00:00:00:00:AA"), Since: s.now.Add(tc.since)}
			s.now = s.now.Add(time.Minute)
			now := s.sweep("camera", here, true)
			require.Equal(t, tc.same, now == before)
			require.Equal(t, now, s.sweep("camera", here, true))

			unknown := s.sweep("scanner", discovery.Place{}, true)
			require.NotEqual(t, now, unknown, "it may be the device of another site")
			require.Equal(t, !tc.same, unknown == before)
		})
	}
}

// Seed starts, and its first sweep misses the gateway.
func TestAMissedGatewayMakesNoSecondRecord(t *testing.T) {
	t.Parallel()
	s := newAddressTest(t)
	known := discovery.Place{Network: behindRouter("02:00:00:00:00:AA"), Since: s.now}
	id := s.sweep("printer", known, true)

	s.now = s.now.Add(time.Minute)
	known.Since = s.now
	s.sweep("printer", discovery.Place{Since: s.now, Missed: true}, true)
	require.Equal(t, map[string]string{id: "printer"}, s.names())
	require.Equal(t, id, s.sweep("printer", known, true))
	require.Len(t, s.names(), 1)

	s.sweep("camera", discovery.Place{Since: s.now}, true)
	require.Len(t, s.names(), 2, "the network cannot be known, so no sweep would tell")
}

func TestAMissedGatewayStoresAnAddressThatIsNew(t *testing.T) {
	t.Parallel()
	s := newAddressTest(t)
	since := s.now.Add(-time.Second)
	id := s.sweep("printer", discovery.Place{Since: since, Missed: true}, true)
	known := discovery.Place{Network: behindRouter("02:00:00:00:00:AA"), Since: since}
	require.Equal(t, id, s.sweep("printer", known, true))
}

// The clock of a computer without a battery starts in the past.
func TestARecordFromTheFutureMayBeOfAnotherSite(t *testing.T) {
	t.Parallel()
	s := newAddressTest(t)
	s.now = s.now.AddDate(1, 0, 0)
	before := s.sweep("printer", discovery.Place{}, true)
	s.now = s.now.AddDate(-1, 0, 0)
	here := discovery.Place{Network: behindRouter("02:00:00:00:00:AA"), Since: s.now.Add(-time.Minute)}
	require.NotEqual(t, before, s.sweep("camera", here, true))
}

func TestADeviceThatWasNotHeardLeavesTheRecordsOfOthers(t *testing.T) {
	t.Parallel()
	s := newAddressTest(t)
	atA := discovery.Place{Network: behindRouter("02:00:00:00:00:AA"), Since: s.now.Add(-time.Hour)}
	s.sweep("printer", atA, true)
	_, err := s.db.Exec(t.Context(), `DELETE FROM devices`)
	require.NoError(t, err)
	atB := s.sweep("camera", discovery.Place{Since: s.now}, true)
	s.sweep("printer", atA, false)
	s.sweep("printer", discovery.Place{}, false)
	require.Equal(t, map[string]string{atB: "camera"}, s.names())
	var network *int
	require.NoError(t, s.db.QueryRow(t.Context(), `SELECT network_id FROM devices`).Scan(&network))
	require.Nil(t, network)
}

func TestADeviceThatWasNotHeardGetsNoRecord(t *testing.T) {
	t.Parallel()
	s := newAddressTest(t)
	here := discovery.Place{Network: behindRouter("02:00:00:00:00:AA"), Since: s.now}
	s.sweep("printer", here, false)
	require.Empty(t, s.names())

	s.sweep("printer", here, true)
	_, err := s.db.Exec(t.Context(), `DELETE FROM devices`)
	require.NoError(t, err)
	s.sweep("printer", here, false)
	require.Empty(t, s.names(), "deleted while discovery still knows it")
}
