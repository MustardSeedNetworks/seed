package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

func TestTheDHCPMonitorStartsOnlyWhereApprovedAndEndsWithTheServer(t *testing.T) {
	s := rogueServer(t, false, "eth0")
	s.netMgr = netif.NewMockManager(netif.MockManagerConfig{CurrentInterface: "eth1", Interfaces: up("eth0", "eth1")})
	s.dhcpMon = dhcp.NewMonitor("eth1", dhcp.WithCapture(&quietOpener{}))
	s.startDHCPMonitor()
	require.False(t, s.dhcpMon.IsRunning())

	require.NoError(t, s.netMgr.SetCurrentInterface("eth0"))
	s.startDHCPMonitor()
	require.True(t, s.dhcpMon.IsRunning())
	require.NoError(t, s.Shutdown(t.Context()))
	require.False(t, s.dhcpMon.IsRunning())
}

// An address set by hand did not come from the exchange that was measured before.
func TestDHCPTimesBelongToAnAddressFromDHCP(t *testing.T) {
	s := &Server{dhcpMon: dhcp.NewMonitor("eth0")}
	start := time.Now()
	s.dhcpMon.RecordPhase(1, dhcp.PhaseRequest, start)
	s.dhcpMon.RecordPhase(1, dhcp.PhaseAck, start.Add(400*time.Microsecond))

	leased, fixed := IPConfigResponse{Mode: ipModeDHCP}, IPConfigResponse{Mode: "static"}
	s.applyDHCPTiming(&leased)
	s.applyDHCPTiming(&fixed)
	require.Equal(
		t,
		&DHCPTimingInfo{Request: 0.4, Total: 0.4, MeasuredAt: start.Add(400 * time.Microsecond)},
		leased.Timing,
	)
	require.Nil(t, fixed.Timing)
}
