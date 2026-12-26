//go:build linux

package enumerate

import (
	"fmt"

	"github.com/vishvananda/netlink"
)

// readNeighborTable reads the kernel's IPv6 neighbor table for one interface.
func readNeighborTable(interfaceName string) ([]NDPNeighbor, error) {
	link, err := netlink.LinkByName(interfaceName)
	if err != nil {
		return nil, fmt.Errorf("failed to get interface: %w", err)
	}

	neighs, err := netlink.NeighList(link.Attrs().Index, netlink.FAMILY_V6)
	if err != nil {
		return nil, fmt.Errorf("failed to list neighbors: %w", err)
	}

	found := make([]NDPNeighbor, 0, len(neighs))
	for i := range neighs {
		neigh := &neighs[i]
		// Only process IPv6 addresses.
		if neigh.IP.To4() != nil {
			continue
		}
		found = append(found, NDPNeighbor{
			IPv6:     neigh.IP.String(),
			MAC:      neigh.HardwareAddr.String(),
			IsRouter: neigh.Flags&netlink.NTF_ROUTER != 0,
			State:    nudStateString(neigh.State),
		})
	}

	return found, nil
}

// nudStateString converts netlink NUD state to string.
func nudStateString(state int) string {
	switch state {
	case netlink.NUD_INCOMPLETE:
		return "INCOMPLETE"
	case netlink.NUD_REACHABLE:
		return "REACHABLE"
	case netlink.NUD_STALE:
		return "STALE"
	case netlink.NUD_DELAY:
		return "DELAY"
	case netlink.NUD_PROBE:
		return "PROBE"
	case netlink.NUD_FAILED:
		return "FAILED"
	case netlink.NUD_NOARP:
		return "NOARP"
	case netlink.NUD_PERMANENT:
		return "PERMANENT"
	default:
		return "UNKNOWN"
	}
}
