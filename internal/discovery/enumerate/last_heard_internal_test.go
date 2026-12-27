package enumerate

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A neighbour stays listed for its TTL. Its last frame does not undo that the
// device was heard since, by ARP for one.
func TestNeighborsDoNotMakeADeviceOlder(t *testing.T) {
	now := time.Now()
	const mac, ttl = "02:00:00:00:00:05", 65535
	for name, tc := range map[string]struct{ known, frame, want time.Time }{
		"older frame":         {now.Add(-time.Minute), now.Add(-time.Hour), now.Add(-time.Minute)},
		"newer frame":         {now.Add(-time.Hour), now.Add(-time.Minute), now.Add(-time.Minute)},
		"the clock was ahead": {now.AddDate(2, 0, 0), now.Add(-time.Minute), now.Add(-time.Minute)},
	} {
		for protocol, neighbors := range map[string]*Manager{
			"LLDP": NewManagerWithNeighbors([]*LLDPNeighbor{{SourceMAC: mac, TTL: ttl, LastSeen: tc.frame}}, nil, nil),
			"CDP":  NewManagerWithNeighbors(nil, []*CDPNeighbor{{SourceMAC: mac, TTL: ttl, LastSeen: tc.frame}}, nil),
			"EDP":  NewManagerWithNeighbors(nil, nil, []*EDPNeighbor{{SourceMAC: mac, TTL: ttl, LastSeen: tc.frame}}),
		} {
			t.Run(protocol+" "+name, func(t *testing.T) {
				d := NewDeviceDiscovery("lo")
				d.protoManager = neighbors
				d.devices[mac] = &DiscoveredDevice{MAC: mac, LastSeen: tc.known}
				d.mergeLLDPResults()
				d.mergeCDPResults()
				d.mergeEDPResults()
				require.True(t, d.devices[mac].LastSeen.Equal(tc.want), d.devices[mac].LastSeen)
			})
		}
	}
}

// The ARP table gives the same device again and again, in one sweep at two addresses.
func TestAnOlderARPEntryDoesNotMakeADeviceOlder(t *testing.T) {
	const mac = "02:00:00:00:00:05"
	heard := time.Now().Add(-time.Minute)
	d := NewDeviceDiscovery("lo")
	d.devices[mac] = &DiscoveredDevice{MAC: mac, LastSeen: heard}
	for _, at := range []time.Time{heard.Add(-time.Hour), {}} {
		d.arpScanner.entries = map[string]*ARPEntry{"192.0.2.5": {IP: "192.0.2.5", MAC: mac, LastSeen: at}}
		d.mergeARPResults(time.Now(), map[string]bool{})
		require.True(t, d.devices[mac].LastSeen.Equal(heard), at)
	}
}
