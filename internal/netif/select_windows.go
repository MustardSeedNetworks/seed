package netif

import (
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// otherOffered: Windows names wired and Wi-Fi hardware. What is left is mostly made by
// Hyper-V, WSL, a virtual machine or a VPN, and a cellular modem is among it too. An
// operator may need such a one.
const otherOffered = true

// defaultRouteInterfaces are those with a default route, the one Windows prefers first.
// Several of another kind often have an address.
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
