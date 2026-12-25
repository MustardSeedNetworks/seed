//go:build windows

package dns

import (
	"net/netip"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// getSystemDNSPlatform returns the DNS servers of every adapter that is up.
func getSystemDNSPlatform() []string {
	adapters, err := winnet.Adapters()
	if err != nil {
		logging.GetLogger().Warn("Could not read the DNS servers of this computer", "error", err)
		return []string{}
	}
	return systemServers(adapters)
}

func systemServers(adapters []winnet.Adapter) []string {
	servers := []string{}
	seen := make(map[netip.Addr]bool)
	for _, a := range adapters {
		if !a.Up {
			continue
		}
		for _, server := range a.DNS {
			if !seen[server] {
				seen[server] = true
				servers = append(servers, server.String())
			}
		}
	}
	return servers
}
