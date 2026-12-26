package detection

import "github.com/MustardSeedNetworks/seed/internal/platform/winnet"

// typeByPlatform asks Windows: an adapter is called "Wi-Fi" or "Ethernet 2" there,
// or whatever somebody renamed it to.
func typeByPlatform(name string) string {
	adapter, err := winnet.AdapterByName(name)
	if err != nil {
		return ""
	}
	switch adapter.Kind {
	case winnet.WiFi:
		return TypeWifi
	case winnet.Ethernet:
		return TypeEthernet
	case winnet.Other:
	}
	return ""
}
