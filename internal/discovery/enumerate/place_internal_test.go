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
				require.Equal(t, since, got.Since)
			}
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
}
