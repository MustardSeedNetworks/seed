package enumerate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// An address that is only in the table says something about a device that is known
// otherwise, and nothing about one that is not.
func TestOnlyAnIPv6DeviceThatWasHeardIsNew(t *testing.T) {
	d := &DeviceDiscovery{devices: map[string]*DiscoveredDevice{}}
	before := time.Now().Add(-time.Hour)
	d.devices[oldMAC] = &DiscoveredDevice{MAC: oldMAC, LastSeen: before}

	heard := d.mergeNDPNeighbors([]NDPNeighbor{
		{IPv6: "fe80::1", MAC: oldMAC, State: neighStale},
		{IPv6: "fe80::2", MAC: "02:00:00:00:00:C2", State: neighStale},
		{IPv6: "fe80::3", MAC: "02:00:00:00:00:C3", State: neighReachable, LastSeen: time.Now()},
	})

	require.Len(t, d.devices, 2)
	require.Equal(t, before, d.devices[oldMAC].LastSeen)
	require.Equal(t, "fe80::1", d.devices[oldMAC].IPv6Address)
	require.Equal(t, map[*DiscoveredDevice][]string{d.devices["02:00:00:00:00:C3"]: {"fe80::3"}}, heard)
}

const oldMAC = "02:00:00:00:00:C1"

func TestASweepSaysWhoWasHeardOverIPv6(t *testing.T) {
	d, stored := NewDeviceDiscovery("lo"), &sweepRecorder{}
	d.arpScanner = sweptSite()
	d.SetDBWriter(stored)
	d.SetGatewayLookup(func(string) (string, error) { return "192.0.2.1", nil })
	d.devices[oldMAC] = &DiscoveredDevice{MAC: oldMAC, IP: "192.0.2.77", LastSeen: time.Now().Add(-time.Hour)}

	d.aggregateResults(time.Now(), ndpSweep{
		neighbors: []NDPNeighbor{
			{IPv6: "fe80::1", MAC: oldMAC, LastSeen: time.Now()},
			{IPv6: "fe80::2", MAC: gatewayMAC, LastSeen: time.Now()},
		},
		notAsked:      []string{"02:00:00:00:00:C9"},
		linkLocalGone: []string{"02:00:00:00:00:C8"},
		asked:         []discovery.IPv6Address{{MAC: oldMAC, Address: "fe80::1"}},
	})
	sweep := stored.sweeps[0]
	require.Len(t, sweep.Covered, 1)
	require.Equal(t, []string{"02:00:00:00:00:C9"}, sweep.NotAsked)
	require.Equal(t, []string{"02:00:00:00:00:C8"}, sweep.LinkLocalGone)
	require.Equal(t, []discovery.IPv6Address{{MAC: oldMAC, Address: "fe80::1"}}, sweep.AskedIPv6)
	require.Equal(t, discovery.Hearing{IPv6Only: true, IPv6: []string{"fe80::1"}}, sweep.Heard[d.devices[oldMAC]])
	require.False(t, sweep.Heard[d.devices[gatewayMAC]].IPv6Only, "it was heard over IPv4 too")
	require.Equal(t, []string{"fe80::2"}, sweep.Heard[d.devices[gatewayMAC]].IPv6)

	d.aggregateResults(time.Now(), ndpSweep{err: errNoTable})
	require.Empty(t, stored.sweeps[1].Covered, "nobody counts as missed")
}
