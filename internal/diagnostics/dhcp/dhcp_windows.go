//go:build windows

package dhcp

import (
	"context"
	"net"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// readLease reads the interface's DHCP settings from Windows, or nil when its
// address does not come from DHCP.
func readLease(interfaceName string) (*LeaseInfo, error) {
	adapter, err := winnet.AdapterByName(interfaceName)
	if err != nil || !adapter.DHCP {
		return nil, err
	}
	lease := &LeaseInfo{Interface: interfaceName}
	if adapter.DHCPServer.IsValid() {
		lease.ServerIP = adapter.DHCPServer.String()
	}
	if len(adapter.IPv4) > 0 {
		lease.IPAddress = adapter.IPv4[0].Addr().String()
		lease.SubnetMask = net.IP(net.CIDRMask(adapter.IPv4[0].Bits(), adapter.IPv4[0].Addr().BitLen())).String()
	}
	for _, gateway := range adapter.Gateways {
		if gateway.Is4() {
			lease.Gateway = gateway.String()
			break
		}
	}
	for _, server := range adapter.DNS {
		if server.Is4() {
			lease.DNSServers = append(lease.DNSServers, server.String())
		}
	}
	lease.ObtainedAt, lease.Expiry, err = adapter.Lease()
	if err != nil {
		return nil, err
	}
	if !lease.ObtainedAt.IsZero() && !lease.Expiry.IsZero() {
		lease.LeaseTime = lease.Expiry.Sub(lease.ObtainedAt)
		lease.LeaseTimeSec = int(lease.LeaseTime.Seconds())
	}
	return lease, nil
}

// testDHCPPlatform reports the lease Windows holds.
func testDHCPPlatform(_ context.Context, interfaceName string) *TestResult {
	start := time.Now()
	result := &TestResult{Interface: interfaceName, TestedAt: start, Status: StatusWarning}
	lease, err := readLease(interfaceName)
	result.ResponseTime = time.Since(start)
	result.ResponseMs = float64(result.ResponseTime.Milliseconds())
	switch {
	case err != nil:
		result.Status = StatusError
		result.Error = err.Error()
	case lease == nil:
		result.Error = "DHCP is not enabled on this interface"
	case lease.ServerIP == "":
		result.Error = "DHCP enabled but no server found"
	default:
		result.Success = true
		result.Status = StatusSuccess
		result.ServerIP = lease.ServerIP
		result.OfferedIP = lease.IPAddress
		result.SubnetMask = lease.SubnetMask
		result.Gateway = lease.Gateway
		result.DNSServers = lease.DNSServers
		result.LeaseTime = lease.LeaseTime
		result.LeaseTimeSec = lease.LeaseTimeSec
	}
	return result
}

// getCurrentLeasePlatform retrieves the current DHCP lease on Windows.
func getCurrentLeasePlatform(interfaceName string) (*LeaseInfo, error) {
	lease, err := readLease(interfaceName)
	if err != nil {
		return nil, err
	}
	if lease == nil {
		return nil, &InterfaceError{Message: "DHCP not enabled on " + interfaceName}
	}
	if lease.ServerIP == "" {
		return nil, &InterfaceError{Message: "no DHCP lease found for " + interfaceName}
	}
	return lease, nil
}
