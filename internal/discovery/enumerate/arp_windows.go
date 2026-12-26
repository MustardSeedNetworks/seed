//go:build windows

package enumerate

// Windows-specific ARP table implementation using the IP Helper API.

import (
	"fmt"
	"math"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readARPTablePlatform reads the ARP table on Windows using GetIpNetTable2, which
// has the state of each neighbour. GetIpNetTable calls one that has gone "dynamic"
// until Windows has given up asking for it, and one nobody asks for always.
func readARPTablePlatform() ([]*ARPEntry, error) {
	rows, err := readNeighbourRows(windows.AF_INET)
	if err != nil {
		return nil, err
	}
	return arpEntries(rows, buildInterfaceMap()), nil
}

func arpEntries(rows []netRow, ifaceMap map[uint32]string) []*ARPEntry {
	entries := make([]*ARPEntry, 0, len(rows))
	for _, row := range rows {
		mac := row.address()
		if mac == "" {
			continue
		}
		entries = append(entries, &ARPEntry{
			IP:        row.ip.String(),
			MAC:       mac,
			Interface: ifaceMap[row.index],
			State:     row.state,
		})
	}
	return entries
}

// readNeighbourRows reads the table of one address family.
func readNeighbourRows(family uint16) ([]netRow, error) {
	// NewLazySystemDLL/NewProc only resolve on first Call, and the OS loader
	// itself caches an already-loaded DLL by name, so building these locally
	// rather than caching them in a package-level var costs a lookup, not a
	// reload -- cheap next to the scan interval this runs on, and it keeps
	// the syscall handle out of package state between calls.
	procGetIPNetTable2 := windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetIpNetTable2")

	var table *byte
	ret, _, _ := procGetIPNetTable2.Call(uintptr(family), uintptr(unsafe.Pointer(&table)))
	if ret == uintptr(windows.ERROR_NOT_FOUND) || ret == uintptr(windows.ERROR_NOT_SUPPORTED) {
		return nil, nil // no entries, or this computer does not have the protocol at all
	}
	if ret != 0 {
		return nil, fmt.Errorf("GetIpNetTable2 failed: %w", windows.Errno(ret))
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))

	count := *(*uint32)(unsafe.Pointer(table))
	return netRows(unsafe.Slice(table, netTableHeaderLen+uintptr(count)*netRowLen), family)
}

// address is the MAC address of the entry, "" if it has none.
func (r netRow) address() string {
	if mac := formatMAC(r.mac); mac != "00:00:00:00:00:00" {
		return mac
	}
	return ""
}

// formatMAC formats a byte slice as a MAC address string.
func formatMAC(mac []byte) string {
	if len(mac) < macLen {
		return ""
	}
	return fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X",
		mac[0], mac[1], mac[2], mac[3], mac[4], mac[5])
}

// buildInterfaceMap creates a mapping from interface index to interface name.
func buildInterfaceMap() map[uint32]string {
	m := make(map[uint32]string)

	interfaces, err := net.Interfaces()
	if err != nil {
		return m
	}

	for _, iface := range interfaces {
		// net.Interface.Index is platform-defined as a small positive
		// number; out of that range would mean the OS itself is broken, not
		// something to convert around, so it is skipped rather than wrapped.
		if iface.Index < 0 || iface.Index > math.MaxUint32 {
			continue
		}
		m[uint32(iface.Index)] = iface.Name
	}

	return m
}
