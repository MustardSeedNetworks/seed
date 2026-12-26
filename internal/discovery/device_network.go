package discovery

import (
	"slices"
	"strings"
)

// NoGateway is the GatewayMAC of a network without a gateway.
const NoGateway = "none"

// DeviceNetwork is a network that Seed can tell from others, also at another site
// with the same addresses. For a device, Prefix is what is swept at once, a /24 or less;
// for this computer, the range of its interface.
type DeviceNetwork struct {
	Prefix     string // "" if it is not known
	GatewayMAC string // "" if it is not known
}

// NetworkMatch says whether two networks are the same.
type NetworkMatch int

// What can be said. To show or send something that belongs to one network only takes
// SameNetwork; to forget what is known takes AnotherNetwork.
const (
	UnsureNetwork NetworkMatch = iota
	SameNetwork
	AnotherNetwork
)

// Match compares n with now. A network with two names (SSIDs) is one, and one name is used
// at many sites, so the name does not count. Two sites whose routers share the same
// address in the same range cannot be told apart.
func (n DeviceNetwork) Match(now DeviceNetwork) NetworkMatch {
	switch {
	case n.Prefix == "" || now.Prefix == "":
		return UnsureNetwork
	case n.Prefix != now.Prefix:
		return AnotherNetwork
	case n.GatewayMAC == "" || now.GatewayMAC == "":
		return UnsureNetwork
	case n.GatewayMAC == now.GatewayMAC:
		return SameNetwork
	case slices.ContainsFunc([]string{n.GatewayMAC, now.GatewayMAC}, func(mac string) bool {
		return mac == NoGateway || SharedGateway(mac)
	}):
		return UnsureNetwork
	default:
		return AnotherNetwork
	}
}

// With is n after now, the same network, was heard. What now does not say stays.
func (n DeviceNetwork) With(now DeviceNetwork) DeviceNetwork {
	if now.Prefix == "" {
		return n
	}
	if now.GatewayMAC == "" && now.Prefix == n.Prefix {
		now.GatewayMAC = n.GatewayMAC
	}
	return now
}

// SharedGateway reports whether mac is one that redundant routers share. It is the same at
// every site, so it does not tell two sites apart.
func SharedGateway(mac string) bool {
	return slices.ContainsFunc([]string{
		"00:00:5E:00:01:", "00:00:5E:00:02:", // VRRP
		"00:00:0C:07:AC:", "00:00:0C:9F:F", "00:05:73:A0:", // HSRP
		"00:07:B4:00:", // GLBP
	}, func(start string) bool { return strings.HasPrefix(mac, start) })
}
