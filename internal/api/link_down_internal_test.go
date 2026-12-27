package api

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

func TestNothingIsScannedWhileTheLinkIsDown(t *testing.T) {
	const iface = "nonexistent999"
	found := enumerate.NewDeviceDiscovery(iface)
	s := NewTestServer()
	defer s.Close()
	s.deviceDisc = found
	s.discoverySvc = enumerate.NewService(&config.Config{}, found, nil)

	event := func(state netif.LinkState, change uint64) netif.LinkEvent {
		return netif.LinkEvent{Interface: iface, State: state, Timestamp: time.Now(), Change: change}
	}
	s.onLinkStateChange(event(netif.LinkStateDown, 2))
	require.ErrorContains(t, found.Scan(t.Context()), "no link")
	s.onLinkStateChange(event(netif.LinkStateUp, 1))
	require.Never(t, func() bool {
		return !strings.Contains(found.Scan(t.Context()).Error(), "no link")
	}, 200*time.Millisecond, 10*time.Millisecond, "it was up before it went down")
	s.onLinkStateChange(event(netif.LinkStateUp, 4))
	require.Eventually(t, func() bool {
		return strings.Contains(found.Scan(t.Context()).Error(), "not found")
	}, 10*time.Second, 10*time.Millisecond, "it looks for the interface again")
	s.onLinkStateChange(event(netif.LinkStateDown, 3))
	require.ErrorContains(t, found.Scan(t.Context()), "not found", "it was down before it came up")
}
