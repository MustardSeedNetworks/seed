package netif

import (
	"net"
	"slices"
	"strings"
)

// Unusable says why an interface cannot carry a scan. The empty value means it
// can.
type Unusable string

// The reasons, in the order Usability checks them.
const (
	UnusableMissing Unusable = "missing" // the host has no interface by that name
	UnusableDown    Unusable = "down"    // administratively down
	UnusableNoLink  Unusable = "no_link" // up, but no carrier or association
	UnusableNoIPv4  Unusable = "no_ipv4" // linked, but without an IPv4 address
)

// Usability reports why name cannot carry a scan, from the last refresh. It
// needs an IPv4 address: the wired sweep is ARP over the interface's subnet.
func (m *Manager) Usability(name string) Unusable {
	m.mu.RLock()
	info, ok := m.interfaces[name]
	m.mu.RUnlock()
	return usability(info, ok)
}

func usability(info *InterfaceInfo, ok bool) Unusable {
	switch {
	case !ok:
		return UnusableMissing
	case !info.Up:
		return UnusableDown
	case !info.Running:
		return UnusableNoLink
	case !hasIPv4(info.Addresses):
		return UnusableNoIPv4
	default:
		return ""
	}
}

// ActiveInterfaces names, sorted, the operator-facing interfaces (ethernet and
// Wi-Fi) that can carry a scan now: the ones to offer when the selected
// interface cannot.
func (m *Manager) ActiveInterfaces() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var names []string
	for name, info := range m.interfaces {
		if (info.Type == InterfaceTypeEthernet || info.Type == InterfaceTypeWiFi) && usability(info, true) == "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

func hasIPv4(addresses []string) bool {
	for _, addr := range addresses {
		ipStr, _, _ := strings.Cut(addr, "/")
		if ip := net.ParseIP(ipStr); ip != nil && ip.To4() != nil {
			return true
		}
	}
	return false
}
