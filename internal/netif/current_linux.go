// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package netif

import (
	"fmt"
	"net/netip"
	"slices"

	"github.com/vishvananda/netlink"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/platform/linuxnet"
)

// systemSettings is what an interface has. The DNS servers are those that its
// manager knows.
type systemSettings struct {
	addresses []netip.Prefix
	gateways  []netip.Addr
	lease     netip.Addr // the one of addresses that came from DHCP, if any
	dns       []netip.Addr
}

// savedSettings are none: the helper goes back itself after a change that fails,
// or that nobody keeps.
func savedSettings(target, *InterfaceInfo) (*savedConfig, error) { return nil, errNothingToRestore }

// restorePlatform is not reached, see savedSettings.
func restorePlatform(target, *savedConfig) error { return errNothingToRestore }

func readSettings(to target, manager *linuxnet.Link) (systemSettings, error) {
	now := systemSettings{dns: manager.DNS()}
	link, err := netlink.LinkByName(to)
	if err != nil {
		return now, err
	}
	addresses, err := netlink.AddrList(link, netlink.FAMILY_V4)
	if err != nil {
		return now, err
	}
	for _, address := range addresses {
		ip, ok := netip.AddrFromSlice(address.IP.To4())
		if !ok {
			continue
		}
		ones, _ := address.Mask.Size()
		now.addresses = append(now.addresses, netip.PrefixFrom(ip, ones))
		if ip == manager.Lease() {
			now.lease = ip
		}
	}
	routes, err := defaultRoutes(link)
	if err != nil {
		return now, err
	}
	for _, route := range routes {
		if gateway, ok := netip.AddrFromSlice(route.Gw.To4()); ok && !slices.Contains(now.gateways, gateway) {
			now.gateways = append(now.gateways, gateway)
		}
	}
	return now, nil
}

// defaultRoutes are those of link, or of every link for nil.
func defaultRoutes(link netlink.Link) ([]netlink.Route, error) {
	routes, err := netlink.RouteList(link, netlink.FAMILY_V4)
	if err != nil {
		return nil, fmt.Errorf("read the routing table: %w", err)
	}
	return slices.DeleteFunc(routes, func(route netlink.Route) bool {
		if route.Dst == nil {
			return false
		}
		ones, _ := route.Dst.Mask.Size()
		return ones != 0
	}), nil
}

// fixed are the addresses that did not come from DHCP.
func (s systemSettings) fixed() []netip.Prefix {
	return slices.DeleteFunc(slices.Clone(s.addresses), func(p netip.Prefix) bool { return p.Addr() == s.lease })
}

// fixedFrom leaves DNS out without servers, so that those set by hand stay, as on
// macOS and Windows.
func fixedFrom(iface string, cfg *StaticIPConfig) (ifaddress.Request, error) {
	request := ifaddress.Request{Op: ifaddress.Set, Interface: iface}
	address, ok := parseIPv4(cfg.Address)
	if !ok {
		return request, fmt.Errorf("invalid IP address: %s", cfg.Address)
	}
	prefix, err := netmaskToCIDR(cfg.Netmask)
	if err != nil {
		return request, err
	}
	request.Address = netip.PrefixFrom(address, prefix)
	if cfg.Gateway != "" {
		if request.Gateway, ok = parseIPv4(cfg.Gateway); !ok {
			return request, fmt.Errorf("invalid gateway: %s", cfg.Gateway)
		}
	}
	for _, server := range cfg.DNS {
		dns, valid := parseIPv4(server)
		if !valid {
			return request, fmt.Errorf("invalid DNS server: %s", server)
		}
		request.DNS = append(request.DNS, dns)
	}
	return request, nil
}
