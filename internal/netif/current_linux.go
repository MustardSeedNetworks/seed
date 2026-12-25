// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
)

// snapshotKnowsDHCP is false: savedSettings cannot tell an address from DHCP.
const snapshotKnowsDHCP = false

var errRestored = ErrAddressPutBack

// savedSettings composes the read paths that already exist: the address from the
// interface itself, the default route and the resolvers from the diagnostics.
func savedSettings(to target, info *InterfaceInfo) (*savedConfig, error) {
	address, netmask := splitFirstCIDR(info.Addresses)
	if address == "" {
		return nil, errNothingToRestore
	}
	routes, err := gateway.GetAllRoutes()
	if err != nil {
		return nil, err
	}
	return &savedConfig{
		Address: address,
		Netmask: netmask,
		Gateway: defaultGatewayIn(routes, to),
		DNS:     dns.GetSystemDNS(),
	}, nil
}

func restorePlatform(to target, saved *savedConfig) error {
	return configureStaticIPPlatform(to, &saved.StaticIPConfig)
}

// macSettings is empty here: see current_darwin.go.
type macSettings struct{}
