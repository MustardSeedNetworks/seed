package netif

import (
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// defaultRouteInterfaces are those with a default route, the one Windows prefers first.
// Windows names the type of all hardware, so an interface of another kind is made by
// Hyper-V, WSL, a virtual machine or a VPN, and there are often several with an address.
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
