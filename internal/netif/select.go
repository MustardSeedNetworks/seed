package netif

import (
	"cmp"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// interfaceCandidates holds the interfaces Seed may pick itself, each group in
// the order of their names, so that a start picks the same one as the last.
type interfaceCandidates struct {
	ethernetWithIP, wifiWithIP, otherWithIP, ethernetUp, wifiUp, down []string
}

// FindWithAddress is the interface to use when nobody chose one, if any has an
// address already: the first of preferred, else Ethernet, else Wi-Fi, else
// another kind.
func (m *Manager) FindWithAddress(preferred []string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.withAddressLocked(preferred)
}

func (m *Manager) withAddressLocked(preferred []string) string {
	for _, name := range preferred {
		if info, ok := m.interfaces[name]; ok && info.Up && hasRoutableAddress(info.Addresses) {
			return name
		}
	}
	c := m.collectCandidates()
	return firstOf(c.ethernetWithIP, c.wifiWithIP, c.otherWithIP)
}

// FindFirstAvailable is the interface to use when nobody chose one: the one of
// [Manager.FindWithAddress], else one that need not have an address, or be up if
// none is. Virtual interfaces (docker, bridge,
// veth) are never picked.
func (m *Manager) FindFirstAvailable(preferred []string) string {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if name := m.withAddressLocked(preferred); name != "" {
		return name
	}
	for _, name := range preferred {
		if info, ok := m.interfaces[name]; ok && info.Up {
			return name
		}
	}
	return m.collectCandidates().selectBest()
}

// collectCandidates categorizes interfaces by type and connectivity.
func (m *Manager) collectCandidates() *interfaceCandidates {
	c := &interfaceCandidates{}
	for _, name := range slices.Sorted(maps.Keys(m.interfaces)) {
		info := m.interfaces[name]
		hasIP := info.Up && hasRoutableAddress(info.Addresses)
		switch info.Type {
		case InterfaceTypeEthernet:
			switch {
			case hasIP:
				c.ethernetWithIP = append(c.ethernetWithIP, name)
			case info.Up:
				c.ethernetUp = append(c.ethernetUp, name)
			default:
				c.down = append(c.down, name)
			}
		case InterfaceTypeWiFi:
			switch {
			case hasIP:
				c.wifiWithIP = append(c.wifiWithIP, name)
			case info.Up:
				c.wifiUp = append(c.wifiUp, name)
			default:
				c.down = append(c.down, name)
			}
		case InterfaceTypeOther:
			if hasIP {
				c.otherWithIP = append(c.otherWithIP, name)
			}
		case InterfaceTypeLoopback, InterfaceTypeVirtual:
		}
	}
	if len(c.otherWithIP) > 1 {
		c.orderOthers(defaultRouteInterfaces())
	}
	return c
}

// orderOthers puts the interfaces of another kind that have a default route first, in the
// order of the routes.
func (c *interfaceCandidates) orderOthers(defaultRoutes []string) {
	rank := func(name string) int {
		if at := slices.Index(defaultRoutes, name); at >= 0 {
			return at
		}
		return len(defaultRoutes)
	}
	slices.SortStableFunc(c.otherWithIP, func(a, b string) int {
		return cmp.Compare(rank(a), rank(b))
	})
}

// selectBest returns the best interface in priority order.
func (c *interfaceCandidates) selectBest() string {
	return firstOf(c.ethernetWithIP, c.wifiWithIP, c.otherWithIP, c.ethernetUp, c.wifiUp, c.down)
}

func firstOf(groups ...[]string) string {
	for _, group := range groups {
		if len(group) > 0 {
			return group[0]
		}
	}
	return ""
}

// GetLinkStatus returns the link status for an interface.
func (m *Manager) GetLinkStatus(name string) (*LinkStatus, error) {
	m.mu.RLock()
	info, ok := m.interfaces[name]
	m.mu.RUnlock()

	if !ok {
		return nil, fmt.Errorf("interface %s not found", name)
	}

	// Separate carrier (Layer 2) from IP assignment (Layer 3)
	carrier := info.Running                     // Physical link/carrier detected
	hasIP := hasRoutableAddress(info.Addresses) // Has routable IP address
	linkUp := carrier && hasIP                  // Legacy: both conditions met

	status := &LinkStatus{
		LinkUp:  linkUp,
		Carrier: carrier,
		HasIP:   hasIP,
	}

	// Try to read speed from sysfs (Linux only)
	speedPath := filepath.Join("sys", "class", "net", name, "speed")
	speedPath = string(os.PathSeparator) + speedPath

	if data, err := os.ReadFile(speedPath); err == nil {
		speed := strings.TrimSpace(string(data))
		if speed != "" && speed != "-1" {
			status.Speed = speed + "Mb/s"
		}
	}

	// Try to read duplex from sysfs (Linux only)
	duplexPath := filepath.Join("sys", "class", "net", name, "duplex")
	duplexPath = string(os.PathSeparator) + duplexPath

	if data, err := os.ReadFile(duplexPath); err == nil {
		status.Duplex = strings.TrimSpace(string(data))
	}

	// macOS: try to get link info from ifconfig
	if status.Speed == "" {
		speed, duplex := getLinkInfoFromIfconfig(name)
		if speed != "" {
			status.Speed = speed
		}
		if duplex != "" {
			status.Duplex = duplex
		}
	}

	// Get ethtool settings (autoneg, advertised modes) on Linux
	autoNeg, advertised := getEthtoolSettings(name)
	status.AutoNeg = autoNeg
	status.Advertised = advertised

	return status, nil
}

// hasRoutableAddress checks if any address is routable (not link-local).
func hasRoutableAddress(addresses []string) bool {
	for _, addr := range addresses {
		// Parse the address (remove CIDR suffix if present)
		ipStr, _, _ := strings.Cut(addr, "/")
		ip := net.ParseIP(ipStr)
		if ip == nil {
			continue
		}
		// Skip loopback
		if ip.IsLoopback() {
			continue
		}
		// Skip link-local (169.254.x.x for IPv4, fe80:: for IPv6)
		if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
			continue
		}
		// Found a routable address
		return true
	}
	return false
}

// getLinkInfoFromIfconfig parses ifconfig output on macOS.
func getLinkInfoFromIfconfig(_ string) (string, string) {
	// This is a placeholder - actual implementation would exec ifconfig
	// and parse "media: autoselect (1000baseT <full-duplex>)"
	return "", ""
}
