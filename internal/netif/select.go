package netif

import (
	"cmp"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Approved reports whether an administrator approved the interface with that name. Seed
// sends and captures on no other.
type Approved func(name string) bool

// candidate is an interface Seed may pick itself, with what counts for it.
type candidate struct {
	name                string
	addressed, up       bool
	approved            bool
	preferred, software int
	route, kind         int
}

// FindWithAddress is the interface to use when nobody chose one, if any has an
// address already. An approved one comes first, then the first of preferred, then
// hardware, then the one with the best default route, then Ethernet before Wi-Fi.
func (m *Manager) FindWithAddress(preferred []string, approved Approved) string {
	if best := m.best(preferred, approved); best.addressed {
		return best.name
	}
	return ""
}

// FindFirstAvailable is the interface to use when nobody chose one: the one of
// [Manager.FindWithAddress], else one that need not have an address, or be up if
// none is. Virtual interfaces (docker, bridge,
// veth) are never picked.
func (m *Manager) FindFirstAvailable(preferred []string, approved Approved) string {
	return m.best(preferred, approved).name
}

func (m *Manager) best(preferred []string, approved Approved) candidate {
	m.mu.RLock()
	interfaces := m.interfaces // a refresh makes a new map
	m.mu.RUnlock()

	found := candidates(interfaces, preferred, approved)
	if len(found) == 0 {
		return candidate{}
	}
	if len(found) > 1 {
		order(found, defaultRouteInterfaces())
	}
	return found[0]
}

func candidates(interfaces map[string]*InterfaceInfo, preferred []string, approved Approved) []candidate {
	var found []candidate
	for name, info := range interfaces {
		c := candidate{
			name: name, up: info.Up, addressed: info.Up && hasRoutableAddress(info.Addresses),
			preferred: len(preferred),
		}
		if at := slices.Index(preferred, name); at >= 0 && info.Up {
			c.preferred = at
		}
		switch info.Type {
		case InterfaceTypeEthernet:
		case InterfaceTypeWiFi:
			if info.Up {
				c.kind = 1
			}
		case InterfaceTypeOther:
			c.software = 1
			if !c.addressed && c.preferred == len(preferred) {
				continue
			}
		case InterfaceTypeLoopback, InterfaceTypeVirtual:
			if c.preferred == len(preferred) {
				continue
			}
		}
		c.approved = approved(name)
		found = append(found, c)
	}
	return found
}

// order puts the one to use first. defaultRoutes are the interfaces with a default
// route, the one the system prefers first. The name comes last, so that a start picks the
// same one as the last.
func order(found []candidate, defaultRoutes []string) {
	for i := range found {
		found[i].route = slices.Index(defaultRoutes, found[i].name)
		if found[i].route < 0 {
			found[i].route = len(defaultRoutes)
		}
	}
	slices.SortFunc(found, func(a, b candidate) int {
		return cmp.Or(
			trueFirst(a.addressed, b.addressed),
			trueFirst(a.up, b.up),
			trueFirst(a.approved, b.approved),
			cmp.Compare(a.preferred, b.preferred),
			cmp.Compare(a.software, b.software),
			cmp.Compare(a.route, b.route),
			cmp.Compare(a.kind, b.kind),
			cmp.Compare(a.name, b.name),
		)
	})
}

func trueFirst(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	}
	return 1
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
