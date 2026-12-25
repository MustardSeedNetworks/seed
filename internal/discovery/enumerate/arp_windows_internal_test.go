//go:build windows

package enumerate

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Devices are keyed by MAC address, and every other source writes it like this.
func TestWindowsWritesMACAddressesInUpperCase(t *testing.T) {
	mac := formatMAC([]byte{0xaa, 0xbb, 0xcc, 0x0d, 0xee, 0x01})
	require.Equal(t, "AA:BB:CC:0D:EE:01", mac)
	require.Equal(t, normalizeMac(mac), mac)
}
