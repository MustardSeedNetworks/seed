package netif

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSlept(t *testing.T) {
	for name, tc := range map[string]struct {
		wall, ticked time.Duration
		want         bool
	}{
		"a tick":                          {500 * time.Millisecond, 500 * time.Millisecond, false},
		"a busy computer":                 {4 * time.Second, 4 * time.Second, false},
		"the clock is corrected":          {1500 * time.Millisecond, 500 * time.Millisecond, false},
		"the clock is set back":           {-time.Hour, 500 * time.Millisecond, false},
		"asleep on Linux or macOS":        {time.Minute, 500 * time.Millisecond, true},
		"asleep on Windows":               {time.Minute, time.Minute, true},
		"asleep for a moment, Linux, Mac": {5 * time.Second, 500 * time.Millisecond, true},
	} {
		require.Equal(t, tc.want, slept(tc.wall, tc.ticked), name)
	}
}

func addrs(t *testing.T, cidrs ...string) []net.Addr {
	t.Helper()
	var result []net.Addr
	for _, cidr := range cidrs {
		ip, network, err := net.ParseCIDR(cidr)
		require.NoError(t, err)
		network.IP = ip
		result = append(result, network)
	}
	return result
}

func TestOnlyAnotherNetworkCountsAsMoved(t *testing.T) {
	at := time.Now()
	here := sighting{at, networksOf(addrs(t, "192.0.2.7/24", "2001:db8:0:1::7/64", "fe80::7/64"))}
	require.False(t, here.movedSince(sighting{}), "the first tick")
	for name, tc := range map[string]struct {
		addrs []string
		moved bool
	}{
		"the same":              {[]string{"192.0.2.7/24", "2001:db8:0:1::7/64"}, false},
		"another address":       {[]string{"192.0.2.9/24", "2001:db8:0:1::7/64"}, false},
		"a new privacy address": {[]string{"192.0.2.7/24", "2001:db8:0:1::7/64", "2001:db8:0:1::9/128"}, false},
		"another order":         {[]string{"2001:db8:0:1::7/64", "192.0.2.7/24"}, false},
		"another IPv4 network":  {[]string{"198.51.100.7/24", "2001:db8:0:1::7/64"}, true},
		"another IPv6 network":  {[]string{"192.0.2.7/24", "2001:db8:0:2::7/64"}, true},
		"no address":            {nil, true},
	} {
		now := sighting{at.Add(500 * time.Millisecond), networksOf(addrs(t, tc.addrs...))}
		require.Equal(t, tc.moved, now.movedSince(here), name)
	}
}

func TestATickReportsAMoveOnce(t *testing.T) {
	var loopback string
	ifaces, err := net.Interfaces()
	require.NoError(t, err)
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			loopback = iface.Name
		}
	}
	m := NewLinkMonitor(loopback)
	if m.checkLinkState() != LinkStateUp {
		t.Skip("no loopback interface with a link")
	}
	m.lastState = LinkStateUp
	moved := make(chan string, 9)
	m.OnMoved(func(event LinkEvent) { moved <- event.Interface })
	m.OnStateChange(func(LinkEvent) { t.Error("the link did not change") })
	quiet := func(when string) {
		t.Helper()
		m.handlePollTick()
		time.Sleep(20 * time.Millisecond)
		require.Empty(t, moved, when)
	}

	quiet("the first tick")
	quiet("nothing changed")
	m.seen.prefixes = []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24")}
	m.handlePollTick()
	require.Equal(t, loopback, <-moved)
	quiet("it was reported")
	require.Empty(t, m.GetHistory(), "the link did not flap")

	m.seen.at = m.seen.at.Add(-time.Minute)
	m.handlePollTick()
	require.Equal(t, loopback, <-moved)
	m.read = func(string) (LinkState, []netip.Prefix, error) {
		return LinkStateUnknown, nil, errors.New("not readable")
	}
	m.seen.at = m.seen.at.Add(-time.Minute)
	m.handlePollTick()
	require.Equal(t, loopback, <-moved, "no state says that it is down")

	m.seen.prefixes = nil
	m.SetInterface(loopback)
	m.lastState = LinkStateUp
	quiet("another interface was chosen")
}

// The state is read for a real adapter, on every system.
func TestAnAdapterWithAnAddressHasALink(t *testing.T) {
	ifaces, err := net.Interfaces()
	require.NoError(t, err)
	seen := 0
	for _, iface := range ifaces {
		if len(iface.HardwareAddr) == 0 || iface.Flags&net.FlagUp == 0 {
			continue
		}
		routable := false
		own, addrErr := iface.Addrs()
		require.NoError(t, addrErr)
		for _, addr := range own {
			ip, _, parseErr := net.ParseCIDR(addr.String())
			routable = routable || parseErr == nil && ip.To4() != nil && ip.IsGlobalUnicast()
		}
		if !routable {
			continue
		}
		seen++
		began := time.Now()
		state, networks, readErr := readInterface(iface.Name)
		t.Logf("%s: %v %v %v, in %v", iface.Name, state, networks, readErr, time.Since(began))
		if state == LinkStateUp {
			require.NotEmpty(t, networks)
			return
		}
	}
	if seen == 0 {
		t.Skip("no adapter with an IPv4 address")
	}
	t.Fatal("none of the adapters with an address has a link")
}

func TestTheLinkGoesDownAndComesUp(t *testing.T) {
	m := NewLinkMonitor("test0")
	m.minCallbackGap = 0
	// The clock of Windows gives the same time twice within half a millisecond.
	m.startTime = m.startTime.Add(-time.Hour)
	events := make(chan LinkState, 9)
	m.OnStateChange(func(event LinkEvent) { events <- event.State })
	m.OnMoved(func(LinkEvent) { t.Error("the change of the link says it already") })
	tick := func(state LinkState, err error) {
		m.read = func(string) (LinkState, []netip.Prefix, error) { return state, nil, err }
		m.seen.at = time.Now().Add(-time.Hour) // and it slept
		m.handlePollTick()
	}

	tick(LinkStateUp, nil)
	require.Equal(t, LinkStateUp, <-events)
	tick(LinkStateDown, nil)
	require.Equal(t, LinkStateDown, <-events)
	tick(LinkStateDown, nil)
	tick(LinkStateUnknown, errors.New("not readable"))
	require.True(t, m.unreadable)
	require.Equal(t, LinkStateDown, m.GetState(), "it is not known, so nothing changed")
	tick(LinkStateUp, nil)
	require.False(t, m.unreadable)
	require.Equal(t, LinkStateUp, <-events)
	require.Len(t, m.GetHistory(), 2, "the first look is no change")
	require.Empty(t, events)

	seen := m.Watch()
	require.Equal(t, LinkStateUp, seen.State)
	require.Equal(t, 2, seen.Changes)
	require.True(t, seen.Since.After(seen.CountedSince))
	m.SetInterface("test1")
	require.Empty(t, m.GetHistory(), "it is about the interface before")
	require.Zero(t, m.Watch().Changes)
	require.True(t, m.Watch().CountedSince.After(seen.CountedSince))
	require.Equal(t, m.Watch().CountedSince, m.Watch().Since, "the state is of the new interface")
}

// An adapter that is not plugged in yet, or was renamed.
func TestAnInterfaceThatIsMissingHasALinkOnceItIsThere(t *testing.T) {
	ifaces, err := net.Interfaces()
	require.NoError(t, err)
	i := slices.IndexFunc(ifaces, func(iface net.Interface) bool { return iface.Flags&net.FlagLoopback != 0 })
	require.GreaterOrEqual(t, i, 0)
	m := NewLinkMonitor("nonexistent999")
	m.minCallbackGap = 0
	events := make(chan LinkState, 9)
	m.OnStateChange(func(event LinkEvent) { events <- event.State })
	m.handlePollTick()
	require.Equal(t, LinkStateDown, <-events)
	m.mu.Lock()
	m.interfaceName = ifaces[i].Name // it is plugged in
	m.mu.Unlock()
	m.handlePollTick()
	require.Equal(t, LinkStateUp, <-events)
}

func TestTheStateOfTheInterfaceBeforeIsNotThatOfTheNewOne(t *testing.T) {
	m := NewLinkMonitor("test0")
	m.OnStateChange(func(event LinkEvent) { t.Errorf("%+v", event) })
	m.read = func(string) (LinkState, []netip.Prefix, error) {
		m.SetInterface("test1")
		return LinkStateDown, nil, nil
	}
	m.handlePollTick()
	require.Equal(t, LinkStateUnknown, m.GetState())
}

func TestEachEventHasAHigherNumberThanTheOneBefore(t *testing.T) {
	m := NewLinkMonitor("test0")
	m.minCallbackGap = 0
	events := make(chan LinkEvent, 9)
	m.OnStateChange(func(event LinkEvent) { events <- event })
	m.OnMoved(func(event LinkEvent) { events <- event })
	report := func(state LinkState) uint64 {
		m.read = func(string) (LinkState, []netip.Prefix, error) { return state, nil, nil }
		m.handlePollTick()
		return (<-events).Change
	}
	up := report(LinkStateUp)
	m.notifyMoved()
	moved := <-events
	require.Equal(t, LinkStateUp, moved.State)
	require.Greater(t, moved.Change, up)
	require.Greater(t, report(LinkStateDown), moved.Change)
	m.notifyMoved()
	require.Empty(t, events, "without a link it leads nowhere")
}
