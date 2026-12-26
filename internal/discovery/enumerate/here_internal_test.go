package enumerate

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

func atOld() discovery.DeviceNetwork {
	return discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: oldGateway}
}

func atNew() discovery.DeviceNetwork {
	return discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: newGateway}
}

// onlyTheGateway fails the test if anybody else is asked, and answers for it.
func (m *movingComputer) onlyTheGateway(t *testing.T, answers bool) *atomic.Int32 {
	t.Helper()
	var asked atomic.Int32
	m.arpScanner.echo = func(_ context.Context, ips []net.IP) ([]PingResult, error) {
		if len(ips) != 1 || ips[0].String() != "192.0.2.1" {
			t.Errorf("asked %v", ips)
		}
		asked.Add(1)
		return []PingResult{{IP: ips[0].String(), Reachable: answers}}, nil
	}
	return &asked
}

// listGateway sets what the ARP table says of the gateway, until the returned function
// sets something else.
func (m *movingComputer) listGateway(entry ARPEntry) func(ARPEntry) {
	var listed atomic.Pointer[ARPEntry]
	set := func(entry ARPEntry) {
		entry.IP = "192.0.2.1"
		listed.Store(&entry)
	}
	set(entry)
	m.arpScanner.readNeighbours = func() ([]*ARPEntry, error) {
		now := *listed.Load()
		if now.MAC == "" {
			return nil, nil
		}
		return []*ARPEntry{&now}, nil
	}
	return set
}

func TestTheNetworkIsKnownWithoutASweep(t *testing.T) {
	onlyRange := discovery.DeviceNetwork{Prefix: "192.0.2.0/24"}
	shared := onlyRange
	shared.GatewayMAC = sharedMAC
	for name, tc := range map[string]struct {
		listed  ARPEntry
		answers bool
		gate    error
		want    discovery.DeviceNetwork
		asked   []int // from and to, in five minutes
	}{
		"the system has just heard the gateway": {
			listed: ARPEntry{MAC: oldGateway, State: neighReachable}, want: atOld(), asked: []int{0, 0},
		},
		"an old entry, and the gateway answers": {
			listed: ARPEntry{MAC: oldGateway, State: "STALE"}, answers: true, want: atOld(), asked: []int{1, 1},
		},
		"an old entry, and nobody answers": {
			listed: ARPEntry{MAC: oldGateway, State: "STALE"}, want: onlyRange, asked: []int{14, 15},
		},
		"nobody is listed": {want: onlyRange, asked: []int{14, 15}},
		"a shared router address": {
			listed: ARPEntry{MAC: sharedMAC, State: neighReachable}, want: shared, asked: []int{0, 0},
		},
		"Seed may not send on the interface": {
			listed: ARPEntry{MAC: oldGateway, State: "STALE"}, answers: true,
			gate: errors.New("not approved"), want: onlyRange, asked: []int{0, 0},
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMovingComputer(t)
				asked := m.onlyTheGateway(t, tc.answers)
				m.listGateway(tc.listed)
				m.SetScanGate(func(string) error { return tc.gate })
				var told atomic.Int32
				m.follow(t, func() { told.Add(1) })
				require.Empty(t, m.Here())
				time.Sleep(5*time.Minute - time.Millisecond)
				require.Equal(t, tc.want, m.Here())
				require.EqualValues(t, 1, told.Load())
				require.GreaterOrEqual(t, int(asked.Load()), tc.asked[0])
				require.LessOrEqual(t, int(asked.Load()), tc.asked[1])
				require.Empty(t, m.SweptHere(), "no sweep has ended")
			})
		})
	}
}

// follow is FollowNetwork until the test ends.
func (m *movingComputer) follow(t *testing.T, onChange func()) {
	t.Helper()
	m.FollowNetwork(onChange)
	t.Cleanup(func() {
		m.DeviceDiscovery.mu.Lock()
		defer m.DeviceDiscovery.mu.Unlock()
		m.leaveHere()
	})
}

func TestAGatewayThatIgnoresPingIsKnown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		m.onlyTheGateway(t, false)
		setGateway := m.listGateway(ARPEntry{MAC: oldGateway, State: "STALE"})
		m.follow(t, func() {})
		time.Sleep(3 * time.Minute)
		require.Empty(t, m.Here().GatewayMAC)
		// The system asks for the address before it sends a ping.
		setGateway(ARPEntry{MAC: oldGateway, State: neighReachable})
		time.Sleep(time.Minute)
		require.Equal(t, atOld(), m.Here(), "however late it answers")
	})
}

func TestANetworkWithoutAGateway(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		m.onlyTheGateway(t, true)
		var gateway atomic.Value
		gateway.Store("")
		m.SetGatewayLookup(func(string) (string, error) { return gateway.Load().(string), nil })
		m.follow(t, func() {})
		time.Sleep(5 * time.Second)
		require.Equal(t, discovery.DeviceNetwork{Prefix: "192.0.2.0/24"}, m.Here(), "the route may come late")
		time.Sleep(6 * time.Second)
		require.Equal(t, discovery.DeviceNetwork{Prefix: "192.0.2.0/24", GatewayMAC: discovery.NoGateway}, m.Here())
		gateway.Store("192.0.2.1")
		time.Sleep(time.Minute)
		require.Equal(t, atOld(), m.Here())
	})
}

func TestTheNetworkIsNotKnownWithoutAnAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		m.onlyTheGateway(t, true)
		m.setNoIP(true)
		m.follow(t, func() {})
		time.Sleep(20 * time.Second)
		require.Empty(t, m.Here())
		m.setNoIP(false)
		time.Sleep(time.Second)
		synctest.Wait()
		require.Equal(t, atOld(), m.Here())
	})
}

func TestTheNetworkIsFollowed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		m.onlyTheGateway(t, true)
		var mu sync.Mutex
		var seen []discovery.DeviceNetwork
		m.follow(t, func() {
			mu.Lock()
			defer mu.Unlock()
			seen = append(seen, m.Here())
		})
		synctest.Wait()

		require.True(t, m.setLink("test0", false, 1))
		require.Empty(t, m.Here(), "at once")
		synctest.Wait()
		m.StartOver()
		time.Sleep(time.Minute)
		require.Empty(t, m.Here(), "there is no link")

		m.moveTo(newGateway, newDevice)
		require.True(t, m.setLink("test0", true, 2))
		m.StartOver()
		synctest.Wait()
		require.Equal(t, atNew(), m.Here())
		mu.Lock()
		defer mu.Unlock()
		require.Equal(t, []discovery.DeviceNetwork{atOld(), {}, atNew()}, seen)
	})
}

// A computer that is moved without a loss of the link is found out by the next sweep.
func TestASweepCorrectsTheNetwork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		m.follow(t, func() {})
		synctest.Wait()
		require.Equal(t, atOld(), m.Here())
		m.moveTo(newGateway, newDevice)
		require.NoError(t, m.Scan(t.Context()))
		require.Equal(t, atNew(), m.Here())
		require.Equal(t, atNew(), m.SweptHere())
		m.StartOver()
		require.Empty(t, m.SweptHere())
		time.Sleep(time.Minute)
	})
}
