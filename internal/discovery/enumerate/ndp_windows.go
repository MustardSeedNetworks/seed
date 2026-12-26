//go:build windows

package enumerate

import "golang.org/x/sys/windows"

// readNDPTable reads the IPv6 neighbours of an interface from the same call as the ARP
// table. Windows lists none of its own addresses there.
func readNDPTable(interfaceName string) ([]NDPNeighbor, error) {
	rows, err := readNeighbourRows(windows.AF_INET6)
	if err != nil {
		return nil, err
	}
	ifaceMap := buildInterfaceMap()
	var neighbors []NDPNeighbor
	for _, row := range rows {
		if ifaceMap[row.index] != interfaceName {
			continue
		}
		neighbors = append(neighbors, NDPNeighbor{
			IPv6: row.ip.String(), MAC: row.address(), IsRouter: row.isRouter, State: row.state,
		})
	}
	return neighbors, nil
}
