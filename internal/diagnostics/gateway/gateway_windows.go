//go:build windows

package gateway

import (
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// GetAllRoutes returns the routing table, the route Windows prefers first.
func GetAllRoutes() ([]RouteInfo, error) {
	table, err := winnet.Routes()
	if err != nil {
		return nil, err
	}
	routes := make([]RouteInfo, 0, len(table))
	for _, r := range table {
		info := RouteInfo{
			Destination: r.Destination.Masked().Addr().String(),
			Prefix:      r.Destination.Bits(),
			Interface:   r.Interface,
			Family:      familyIPv6,
		}
		if r.Destination.Addr().Is4() {
			info.Family = familyIPv4
		}
		if r.Gateway.IsValid() {
			info.Gateway = r.Gateway.WithZone("").String()
		}
		routes = append(routes, info)
	}
	return routes, nil
}

// detectGatewayPlatform returns the next hop of the IPv4 default route.
func detectGatewayPlatform() (string, error) { return systemGateway(familyIPv4) }

// detectGatewayIPv6Platform returns the next hop of the IPv6 default route.
func detectGatewayIPv6Platform() (string, error) { return systemGateway(familyIPv6) }

func systemGateway(family string) (string, error) {
	routes, err := GetAllRoutes()
	if err != nil {
		return "", err
	}
	for _, route := range routes {
		if route.Prefix != 0 {
			continue
		}
		if gw := defaultGatewayOn(routes, route.Interface, family); gw != "" {
			return gw, nil
		}
	}
	return "", ErrNoGateway
}
