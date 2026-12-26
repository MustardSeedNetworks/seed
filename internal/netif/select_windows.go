package netif

import (
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// otherIsSoftware: Windows names wired and Wi-Fi hardware, so what is left is mostly made
// by Hyper-V, WSL, a virtual machine or a VPN. A cellular modem is among it too.
const otherIsSoftware = true

// defaultRouteInterfaces are those with a default route, the one Windows prefers first.
func defaultRouteInterfaces() []string {
	routes, err := winnet.Routes()
	if err != nil {
		logging.GetLogger().Warn("reading the default routes failed", "error", err)
		return nil
	}
	var names []string
	for _, r := range routes {
		if r.Destination.Bits() == 0 {
			names = append(names, r.Interface)
		}
	}
	return names
}
