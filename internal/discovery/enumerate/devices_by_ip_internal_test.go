package enumerate

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestGetDeviceByIPPrefersTheRecordWithMAC(t *testing.T) {
	const mac = "02:00:00:00:00:05"
	d := NewDeviceDiscovery("test0")
	d.devices["ip:192.0.2.5"] = &DiscoveredDevice{IP: "192.0.2.5"}
	require.NotNil(t, d.GetDeviceByIP("192.0.2.5"))
	d.devices[mac] = &DiscoveredDevice{MAC: mac, IP: "192.0.2.5"}
	for range 20 { // the order of a map is random
		require.Equal(t, mac, d.GetDeviceByIP("192.0.2.5").MAC)
	}
	require.Nil(t, d.GetDeviceByIP("192.0.2.6"))
}
