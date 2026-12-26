//go:build windows

package enumerate

// Windows-specific NDP (IPv6 Neighbor Discovery Protocol) implementation.
//
// Reads the IPv6 neighbour table through Get-NetNeighbor. The GetIpNetTable2
// scaffolding that used to sit here had no callers and carried two `go vet`
// unsafe.Pointer findings, so it was removed rather than left looking like a
// working implementation.

import (
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"time"
)

// neighborQueryTimeout bounds each PowerShell call. A hung query must not
// stall the scan loop, which runs on a ticker.
const neighborQueryTimeout = 20 * time.Second

// neighborCSVFieldCount is the number of columns Get-NetNeighbor's CSV
// carries: InterfaceAlias, IPAddress, LinkLayerAddress, State.
const neighborCSVFieldCount = 4

// windowsNeighborQuery is the PowerShell used to read the neighbour table.
// Get-NetNeighbor rather than `netsh interface ipv6 show neighbors`: netsh
// output is localised, so parsing it breaks on a non-English Windows, while
// ConvertTo-Csv is stable. This mirrors how vlan_windows.go reads adapter VLANs.
const windowsNeighborQuery = `Get-NetNeighbor -AddressFamily IPv6 -ErrorAction SilentlyContinue | ` +
	`Select-Object InterfaceAlias,IPAddress,LinkLayerAddress,State | ConvertTo-Csv -NoTypeInformation`

// windowsRouterQuery lists the next hops of IPv6 default routes. Get-NetNeighbor
// carries no router flag, so the Linux NTF_ROUTER equivalent is derived by
// matching neighbours against these.
const windowsRouterQuery = `Get-NetRoute -AddressFamily IPv6 -DestinationPrefix ::/0 -ErrorAction SilentlyContinue | ` +
	`Select-Object -ExpandProperty NextHop`

// readNeighborTable reads the kernel's IPv6 neighbour table.
//
// This used to enumerate the *local interface's own addresses* and record each
// as a neighbour, every one carrying the local MAC and a hardcoded REACHABLE
// (#2174). That is worse than returning an error: callers received a populated,
// plausible-looking list that was entirely the host itself, with no signal it
// was wrong.
func readNeighborTable(interfaceName string) ([]NDPNeighbor, error) {
	ctx, cancel := context.WithTimeout(context.Background(), neighborQueryTimeout)
	defer cancel()

	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command",
		windowsNeighborQuery).Output()
	if err != nil {
		return nil, fmt.Errorf("failed to read IPv6 neighbor table: %w", err)
	}

	return parseNetNeighbors(string(out), interfaceName, readDefaultRouters(ctx)), nil
}

// readDefaultRouters returns the next hops of IPv6 default routes. A failure
// here is not fatal: it costs the router flag, not the neighbour list.
func readDefaultRouters(ctx context.Context) map[string]bool {
	routers := make(map[string]bool)

	out, err := exec.CommandContext(ctx, "powershell", "-NoProfile", "-Command",
		windowsRouterQuery).Output()
	if err != nil {
		return routers
	}
	for line := range strings.SplitSeq(string(out), "\n") {
		if hop := strings.TrimSpace(line); hop != "" && hop != "::" {
			routers[strings.ToLower(hop)] = true
		}
	}

	return routers
}

// parseNetNeighbors turns Get-NetNeighbor CSV into neighbours for one interface.
//
// Split out from the command so it is testable without a neighbour table to
// stand in front of.
func parseNetNeighbors(csvOut, ifaceName string, routers map[string]bool) []NDPNeighbor {
	var out []NDPNeighbor

	for i, line := range strings.Split(csvOut, "\n") {
		if i == 0 {
			continue // header
		}
		fields := splitCSVRow(strings.TrimRight(line, "\r"))
		if len(fields) < neighborCSVFieldCount {
			continue
		}
		alias, addr, mac, state := fields[0], fields[1], fields[2], fields[3]
		if alias != ifaceName {
			continue
		}
		ip := net.ParseIP(addr)
		// Multicast entries are group memberships rather than hosts, and their
		// link-layer address is derived from the group. They are not neighbours.
		if ip == nil || ip.To4() != nil || ip.IsMulticast() {
			continue
		}
		out = append(out, NDPNeighbor{
			IPv6:     ip.String(),
			MAC:      normalizeWindowsMAC(mac),
			IsRouter: routers[strings.ToLower(ip.String())],
			State:    windowsNeighborState(state),
		})
	}

	return out
}

// splitCSVRow splits one ConvertTo-Csv row. The fields are quoted and none of
// the four contain a comma, so a full CSV reader would be ceremony.
func splitCSVRow(row string) []string {
	parts := strings.Split(row, ",")
	for i, p := range parts {
		parts[i] = strings.Trim(strings.TrimSpace(p), `"`)
	}

	return parts
}

// normalizeWindowsMAC converts Windows' 74-AC-B9-3B-AF-40 to Go's colon form,
// so a neighbour reads the same whichever platform reported it. The all-zero
// address Windows reports for an unresolved entry becomes empty, which is what
// the Linux path yields for the same state.
func normalizeWindowsMAC(mac string) string {
	hw, err := net.ParseMAC(strings.ReplaceAll(mac, "-", ":"))
	if err != nil {
		return ""
	}
	for _, b := range hw {
		if b != 0 {
			return hw.String()
		}
	}

	return ""
}

// windowsNeighborState maps Windows neighbour states onto the NUD vocabulary
// the Linux scanner reports, so a caller reads one set of names.
func windowsNeighborState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "incomplete":
		return "INCOMPLETE"
	case "reachable":
		return "REACHABLE"
	case "stale":
		return "STALE"
	case "delay":
		return "DELAY"
	case "probe":
		return "PROBE"
	case "unreachable":
		return "FAILED"
	case "permanent":
		return "PERMANENT"
	default:
		return "UNKNOWN"
	}
}
