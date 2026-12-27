package api

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

func TestTheDHCPMonitorStartsOnlyWhereApprovedAndEndsWithTheServer(t *testing.T) {
	s := rogueServer(t, false, "eth0")
	s.netMgr = netif.NewMockManager(netif.MockManagerConfig{CurrentInterface: "eth1", Interfaces: up("eth0", "eth1")})
	opener := &quietOpener{}
	s.dhcpMon = dhcp.NewMonitor("eth1", dhcp.WithCapture(opener))
	s.startListeners()
	require.False(t, s.dhcpMon.IsRunning())

	// The interface in use is approved, but the monitor has not been moved to it yet.
	require.NoError(t, s.netMgr.SetCurrentInterface("eth0"))
	s.startListeners()
	require.False(t, s.dhcpMon.IsRunning())
	require.Empty(t, opener.iface, "opened an interface that nobody approved")

	require.NoError(t, s.dhcpMon.SetInterface("eth0"))
	s.startListeners()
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

type absentOpener struct {
	quietOpener

	there bool
}

func (o *absentOpener) OpenLive(
	iface string, snaplen int32, promiscuous bool, timeout time.Duration,
) (capture.Handle, error) {
	if !o.there {
		return nil, errors.New("no such device exists")
	}
	return o.quietOpener.OpenLive(iface, snaplen, promiscuous, timeout)
}

func TestWhatCouldNotListenStartsWhenTheLinkIsThere(t *testing.T) {
	s := rogueServer(t, true, "eth0")
	s.netMgr = netif.NewMockManager(netif.MockManagerConfig{CurrentInterface: "eth0", Interfaces: up("eth0")})
	opener := &absentOpener{}
	s.dhcpMon = dhcp.NewMonitor("eth0", dhcp.WithCapture(opener))
	s.rogueDet = dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{Interface: "eth0"}, dhcp.WithCapture(opener))
	s.startListeners()
	require.False(t, s.dhcpMon.IsRunning())
	require.False(t, s.rogueDet.IsRunning())

	opener.there = true
	s.startListeners()
	require.True(t, s.dhcpMon.IsRunning())
	require.True(t, s.rogueDet.IsRunning())

	require.NoError(t, s.Shutdown(t.Context()))
	s.startListeners()
	require.False(t, s.dhcpMon.IsRunning())
	require.False(t, s.rogueDet.IsRunning())
}
