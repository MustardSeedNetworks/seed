package enumerate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

const routed = "10.1.7.9"

// sweepSite makes the last sweep one that heard, behind gateway, a device of which only
// the address is known. No gateway was heard if gateway is "".
func (d *DeviceDiscovery) sweepSite(t *testing.T, gateway, name string) *DiscoveredDevice {
	t.Helper()
	s := sweptSite()
	require.NoError(t, s.SetTargetNetworks([]string{"10.1.0.0/16"}))
	s.entries["192.0.2.1"].MAC = gateway
	if gateway == "" {
		delete(s.entries, "192.0.2.1")
	}
	s.entries[routed] = &ARPEntry{IP: routed, Hostname: name, State: "PING_ONLY", LastSeen: time.Now()}
	d.arpScanner = s
	require.True(t, d.aggregateResults(time.Now(), ndpSweep{}))
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.devices["ip:"+routed]
}

func newRoutedSite(t *testing.T) *DeviceDiscovery {
	t.Helper()
	d := NewDeviceDiscovery("lo")
	d.SetGatewayLookup(func(string) (string, error) { return "192.0.2.1", nil })
	require.Equal(t, discovery.DeviceNetwork{Prefix: "10.1.7.0/24", GatewayMAC: oldGateway},
		d.sweepSite(t, oldGateway, "printer").Place.Network)
	return d
}

func TestAGatewayThatASweepMissesCountsWhileTheComputerStays(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(*DeviceDiscovery)
		known  bool
	}{
		"nothing changed":       {func(*DeviceDiscovery) {}, true},
		"the link was lost":     {func(d *DeviceDiscovery) { d.leaveNetwork() }, false},
		"another interface":     {func(d *DeviceDiscovery) { d.leaveHere() }, false},
		"another gateway":       {func(d *DeviceDiscovery) { d.setHere(discovery.DeviceNetwork{Prefix: "192.0.2.0/24"}) }, false},
		"another range":         {func(d *DeviceDiscovery) { d.setHere(discovery.DeviceNetwork{Prefix: "192.0.2.0/25"}) }, false},
		"two answer as gateway": {func(d *DeviceDiscovery) { d.conflicts = map[string][]string{"192.0.2.1": {oldGateway, newGateway}} }, true},
	} {
		t.Run(name, func(t *testing.T) {
			d := newRoutedSite(t)
			since := d.hereSince
			d.mu.Lock()
			tc.change(d)
			d.mu.Unlock()
			got := d.sweepSite(t, "", "printer").Place
			require.Equal(t, tc.known, got.Network.GatewayMAC == oldGateway)
			require.Equal(t, tc.known, got.Network != discovery.DeviceNetwork{})
			if name == "nothing changed" {
				require.WithinDuration(t, since, got.Since, time.Second)
			}
		})
	}
}

// Nothing but the ARP table tells of the move: the link stayed, and the next gateway has
// the same address and does not answer.
func TestAGatewayIsNotRememberedForLong(t *testing.T) {
	for name, tc := range map[string]struct {
		listed string
		sweeps int // that still know the network
	}{
		"nobody is listed": {sweeps: gatewayMisses},
		"it is listed":     {listed: oldGateway, sweeps: gatewayMisses},
		"another is":       {listed: newGateway},
	} {
		t.Run(name, func(t *testing.T) {
			d := newRoutedSite(t)
			s := d.arpScanner
			delete(s.entries, "192.0.2.1")
			if tc.listed != "" {
				s.entries["192.0.2.1"] = &ARPEntry{IP: "192.0.2.1", MAC: tc.listed, State: neighStale}
			}
			for sweep := range gatewayMisses + 2 {
				require.True(t, d.aggregateResults(time.Now(), ndpSweep{}))
				place := d.devices["ip:"+routed].Place
				require.Equal(t, sweep < tc.sweeps, place.Network.GatewayMAC == oldGateway, "sweep %d", sweep)
				require.Equal(t, sweep >= tc.sweeps, place.Missed)
			}
		})
	}
}

func TestWhetherTheNextSweepMayTellTheNetwork(t *testing.T) {
	for name, tc := range map[string]struct {
		gateway string
		here    string
		hidden  string
		missed  bool
	}{
		"the gateway was not heard":       {missed: true},
		"it was":                          {gateway: oldGateway},
		"routers share its address":       {gateway: sharedMAC},
		"they did when it was last heard": {here: sharedMAC},
		"there is none":                   {here: discovery.NoGateway},
		"the ARP table cannot be read":    {hidden: "hidden"},
	} {
		t.Run(name, func(t *testing.T) {
			s := sweptSite()
			s.neighbourProblem = tc.hidden
			s.entries["192.0.2.1"].MAC = tc.gateway
			if tc.gateway == "" {
				delete(s.entries, "192.0.2.1")
			}
			d := NewDeviceDiscovery("lo")
			d.arpScanner = s
			d.SetGatewayLookup(func(string) (string, error) { return "192.0.2.1", nil })
			if tc.here != "" {
				d.setHere(discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: tc.here})
			}
			require.True(t, d.aggregateResults(time.Now(), ndpSweep{}))
			require.Equal(t, tc.missed, d.devices["02:00:00:00:00:05"].Place.Missed)
		})
	}
}

func TestADifferentGatewayMACEndsTheTimeHere(t *testing.T) {
	d := newRoutedSite(t)
	before := time.Now()
	got := d.sweepSite(t, newGateway, "").Place
	require.Equal(t, newGateway, got.Network.GatewayMAC)
	require.False(t, got.Since.Before(before))
}

// Of a device behind a router only the address is known, which another device has at the
// next site.
func TestADeviceBehindARouterTakesNothingToTheNextSite(t *testing.T) {
	d := newRoutedSite(t)
	require.Equal(t, "printer", d.sweepSite(t, oldGateway, "").Hostname)
	require.Empty(t, d.sweepSite(t, newGateway, "").Hostname)
}

func TestAContestedGatewayDoesNotTellTheNetwork(t *testing.T) {
	d, stored := newRoutedSite(t), &sweepRecorder{}
	d.SetDBWriter(stored)
	d.conflicts = map[string][]string{"192.0.2.1": {oldGateway, newGateway}}
	require.Equal(t, oldGateway, d.sweepSite(t, newGateway, "").Place.Network.GatewayMAC, "who it was before")
	require.Empty(t, stored.sweeps[0].Covered, "whose silence counts, nobody can say")

	d.conflicts["192.0.2.1"] = []string{newGateway, oldDevice}
	require.Empty(t, d.sweepSite(t, newGateway, "").Place.Network, "it is none of the two")
}
