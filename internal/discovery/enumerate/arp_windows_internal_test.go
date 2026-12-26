//go:build windows

package enumerate

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

// Devices are keyed by MAC address, and every other source writes it like this.
func TestWindowsWritesMACAddressesInUpperCase(t *testing.T) {
	mac := formatMAC([]byte{0xaa, 0xbb, 0xcc, 0x0d, 0xee, 0x01})
	require.Equal(t, "AA:BB:CC:0D:EE:01", mac)
	require.Equal(t, normalizeMac(mac), mac)
}

// Every computer with a network has asked for its gateway.
func TestWindowsReadsTheNeighbourTable(t *testing.T) {
	entries, err := readARPTablePlatform()
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	states := []string{neighReachable, neighStale, neighDelay, neighProbe, neighPermanent}
	reachable := false
	for _, entry := range entries {
		require.NotNil(t, net.ParseIP(entry.IP).To4(), entry.IP)
		require.Contains(t, states, entry.State)
		require.NotEmpty(t, entry.Interface)
		_, err = net.ParseMAC(entry.MAC)
		require.NoError(t, err)
		reachable = reachable || entry.State != neighPermanent && !isGroupMAC(entry.MAC)
	}
	require.True(t, reachable, "only entries that Windows made itself: %v", entries)
}

// The IPv6 sweep has to know on whom Windows gave up. For IPv4 no device comes of it.
func TestAnAddressOnWhichWindowsGaveUpIsNoIPv4Device(t *testing.T) {
	table := windowsTable(0, 0, 5)
	withoutMAC := table[netTableHeaderLen:]
	clear(withoutMAC[netRowOffMAC : netRowOffMACLen+4])
	rows, err := netRows(table, familyIPv4)
	require.NoError(t, err)
	entries := arpEntries(rows, map[uint32]string{7: "Ethernet"})
	require.Len(t, entries, 1)
	require.Equal(t, "192.0.2.2", entries[0].IP)
}
