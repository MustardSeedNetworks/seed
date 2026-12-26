//go:build linux

package enumerate

import (
	"fmt"

	"github.com/vishvananda/netlink"
)

// readNDPTable reads the IPv6 neighbours of an interface from the kernel.
func readNDPTable(interfaceName string) ([]NDPNeighbor, error) {
	link, err := netlink.LinkByName(interfaceName)
	if err != nil {
		return nil, fmt.Errorf("failed to get interface: %w", err)
	}
	neighs, err := netlink.NeighList(link.Attrs().Index, netlink.FAMILY_V6)
	if err != nil {
		return nil, fmt.Errorf("failed to list neighbors: %w", err)
	}
	neighbors := make([]NDPNeighbor, 0, len(neighs))
	for i := range neighs {
		neigh := &neighs[i]
		neighbors = append(neighbors, NDPNeighbor{
			IPv6:     neigh.IP.String(),
			MAC:      neigh.HardwareAddr.String(),
			IsRouter: neigh.Flags&netlink.NTF_ROUTER != 0,
			State:    neighStateToString(neigh.State),
		})
	}
	return neighbors, nil
}
