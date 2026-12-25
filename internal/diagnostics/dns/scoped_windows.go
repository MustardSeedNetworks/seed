// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package dns

import (
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// interfaceResolversPlatform reads the resolvers Windows holds for iface. One
// that Windows does not know is not attributable: that it has no resolvers would
// be a claim about the link.
func interfaceResolversPlatform(iface string) ([]string, bool) {
	adapter, err := winnet.AdapterByName(iface)
	if err != nil {
		logging.GetLogger().Warn("Could not read the DNS servers of the interface", "interface", iface, "error", err)
		return nil, false
	}
	return systemServers([]winnet.Adapter{adapter}), true
}
