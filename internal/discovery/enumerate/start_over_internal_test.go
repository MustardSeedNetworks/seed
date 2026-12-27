package enumerate

import (
	"cmp"
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// Two places with the same address range, and one device at each.
const (
	oldGateway, oldDevice = "02:00:00:00:00:a1", "02:00:00:00:00:a2"
	newGateway, newDevice = "02:00:00:00:00:b1", "02:00:00:00:00:b2"
)

type movingComputer struct {
	*DeviceDiscovery

	mu      sync.Mutex
	macs    [2]string   // the gateway and the device at the place where it is
	address string      // of the device
	before  []*ARPEntry // what the system still lists of the place before
	noIP    bool
	bits    int    // of the range, 24 if zero
	gateway string // 192.0.2.1 if empty
	silent  bool   // the device ignores ping
	sweeps  int
	started chan struct{} // receives when a sweep begins
	stored  []discovery.DeviceSweep
	asked   []string // the gateways whose devices were asked over IPv6
}

func (*movingComputer) StoredAddresses(context.Context) ([]string, error) { return nil, nil }
func (m *movingComputer) StoredIPv6(_ context.Context, gatewayMAC string) ([]discovery.IPv6Address, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, gatewayMAC)
	return nil, nil
}

func (m *movingComputer) PersistSweep(_ context.Context, sweep discovery.DeviceSweep) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stored = append(m.stored, sweep)
	return nil
}

func (m *movingComputer) moveTo(gateway, device string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.macs = [2]string{gateway, device}
}

func (m *movingComputer) setNoIP(noIP bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.noIP = noIP
}

// macsStored are the devices of the only sweep that was stored, each with its network.
func (m *movingComputer) macsStored(t *testing.T) map[string]string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	require.Len(t, m.stored, 1, "only the last round is stored")
	macs := map[string]string{}
	for device, hearing := range m.stored[0].Heard {
		macs[device.MAC] = hearing.Network.GatewayMAC
	}
	return macs
}

// newMovingComputer sweeps 192.0.2.0/24 at the old place. A sweep takes minutes.
func newMovingComputer(t *testing.T) *movingComputer {
	t.Helper()
	m := &movingComputer{DeviceDiscovery: NewDeviceDiscovery("test0"), started: make(chan struct{}, 9)}
	m.moveTo(oldGateway, oldDevice)
	m.address = "192.0.2.2"
	m.nameLookups = nil
	m.ndpScanner.read = func(string) ([]NDPNeighbor, error) { return nil, nil }
	m.SetDBWriter(m)
	m.SetGatewayLookup(func(string) (string, error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		return cmp.Or(m.gateway, "192.0.2.1"), nil
	})
	s := m.arpScanner
	s.ownSubnet = func() (*net.IPNet, net.IP, error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.noIP {
			return nil, nil, errors.New("no address")
		}
		return &net.IPNet{
			IP:   net.IP{192, 0, 2, 0},
			Mask: net.CIDRMask(cmp.Or(m.bits, 24), 32),
		}, net.IP{
			192,
			0,
			2,
			7,
		}, nil
	}
	s.lookupAddr = func(context.Context, string) ([]string, error) { return nil, nil }
	s.echo = func(ctx context.Context, ips []net.IP) ([]PingResult, error) {
		m.mu.Lock()
		m.sweeps++
		m.mu.Unlock()
		m.started <- struct{}{}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
		m.mu.Lock()
		there := []string{"192.0.2.1"}
		if !m.silent {
			there = append(there, m.address)
		}
		m.mu.Unlock()
		results := make([]PingResult, len(ips))
		for i, ip := range ips {
			answers := slices.Contains(there, ip.String())
			results[i] = PingResult{IP: ip.String(), Reachable: answers}
		}
		return results, nil
	}
	s.readNeighbours = func() ([]*ARPEntry, error) {
		m.mu.Lock()
		defer m.mu.Unlock()
		return append([]*ARPEntry{
			{IP: "192.0.2.1", MAC: m.macs[0], State: "REACHABLE"},
			{IP: m.address, MAC: m.macs[1], State: "REACHABLE"},
		}, m.before...), nil
	}
	return m
}

func (m *movingComputer) scanInBackground(ctx context.Context) <-chan error {
	done := make(chan error, 1)
	go func() { done <- m.Scan(ctx) }()
	return done
}

// Only the devices of the site are asked over IPv6. A scan that finds itself at another
// one asked the wrong devices, so nobody's silence counts.
func TestAScanAsksTheDevicesOfItsSite(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		for range 2 {
			require.NoError(t, m.Scan(t.Context()))
		}
		m.moveTo(newGateway, newDevice)
		for range 2 {
			require.NoError(t, m.Scan(t.Context()))
		}
		var covered []string
		for _, sweep := range m.stored {
			gateway := ""
			for _, network := range sweep.Covered {
				gateway = network.GatewayMAC
			}
			covered = append(covered, gateway)
		}
		require.Equal(t, []string{"", oldGateway, oldGateway, newGateway}, m.asked)
		require.Equal(t, []string{oldGateway, oldGateway, "", newGateway}, covered)
	})
}

func TestAScanStartsOverOnTheNewNetwork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		done := m.scanInBackground(t.Context())
		<-m.started
		m.moveTo(newGateway, newDevice)
		require.True(t, m.StartOver())
		require.True(t, m.IsScanning(), "for the page it is one scan")

		require.NoError(t, <-done)
		require.False(t, m.IsScanning())
		require.Equal(t, map[string]string{newGateway: newGateway, newDevice: newGateway}, m.macsStored(t))
		require.Nil(t, m.GetDevice(oldDevice))
		require.False(t, m.StartOver(), "none is running")
	})
}

func TestALinkThatFlapsLeavesOneScan(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		done := m.scanInBackground(t.Context())
		for range 5 {
			<-m.started
			require.True(t, m.StartOver())
			require.True(t, m.StartOver())
			require.ErrorIs(t, m.Scan(t.Context()), ErrScanInProgress)
		}
		require.NoError(t, <-done)
		// Two changes at once lead to one sweep, or to one each if it began between them.
		require.GreaterOrEqual(t, m.sweeps, 1+5)
		require.LessOrEqual(t, m.sweeps, 1+2*5)
		require.Len(t, m.macsStored(t), 2)
	})
}

func TestAScanThatStartsOverWaitsForAnAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		done := m.scanInBackground(t.Context())
		<-m.started
		m.setNoIP(true)
		require.True(t, m.StartOver())
		time.Sleep(10 * time.Second)
		require.Empty(t, m.started)
		m.setNoIP(false)
		require.NoError(t, <-done)
		require.Len(t, m.macsStored(t), 2)

		m.setNoIP(true)
		require.ErrorContains(t, m.Scan(t.Context()), "no address", "a new scan does not wait")
	})
}

// Without an address the listener cannot join, and would hear no names in this scan.
func TestTheNamesAreListenedForOnceThereIsAnAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		m.setNoIP(true)
		joined := make(chan int, 9) // the sweeps begun before
		m.joinMDNS = func() { joined <- len(m.started) }
		done := make(chan error, 1)
		go func() { done <- m.ScanAfterLinkUp(t.Context()) }()
		time.Sleep(10 * time.Second)
		require.Empty(t, joined)
		m.setNoIP(false)
		require.NoError(t, <-done)
		require.Len(t, joined, 1)
		require.Zero(t, <-joined)
	})
}

func TestAStopEndsAScanThatStartsOver(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		done := m.scanInBackground(t.Context())
		<-m.started
		m.setNoIP(true)
		require.True(t, m.StartOver())
		synctest.Wait()
		m.Stop()
		require.Error(t, <-done)
		require.False(t, m.IsScanning())
		require.Empty(t, m.stored)
	})
}

func TestACancelledScanIsNotStartedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		ctx, cancel := context.WithCancel(t.Context())
		done := m.scanInBackground(ctx)
		<-m.started
		cancel()
		<-done
		require.Equal(t, 1, m.sweeps)
	})
}

func TestADroppedRoundSaysNothingAboutTheNetworks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		require.NoError(t, m.Scan(t.Context()))
		before := m.LastSweepCoverage()
		require.Equal(t, netip.MustParsePrefix("192.0.2.0/24").String(), before[0].Subnet)
		<-m.started

		done := m.scanInBackground(t.Context())
		<-m.started
		m.setNoIP(true)
		m.StartOver()
		synctest.Wait()
		require.Equal(t, before, m.LastSweepCoverage())
		m.setNoIP(false)
		require.NoError(t, <-done)
	})
}

// The dropped round has heard the old device, whose address nobody has at the new place.
func TestTheOldPlacesDeviceIsNotStoredAtTheNewOne(t *testing.T) {
	for name, before := range map[string][]*ARPEntry{
		"forgotten by the system":        nil,
		"still reachable for the system": {{IP: "192.0.2.2", MAC: oldDevice, State: neighReachable}},
		"still listed by the system":     {{IP: "192.0.2.2", MAC: oldDevice, State: neighStale}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := newMovingComputer(t)
				done := m.scanInBackground(t.Context())
				<-m.started
				require.True(t, m.StartOver())
				<-m.started // the first round is over, and has read the old neighbours
				require.True(t, slices.ContainsFunc(m.arpScanner.GetEntries(), func(e *ARPEntry) bool {
					return e.MAC == oldDevice && !e.LastSeen.IsZero()
				}))
				m.moveTo(newGateway, newDevice)
				m.mu.Lock()
				m.address, m.before = "192.0.2.9", before
				m.mu.Unlock()

				require.NoError(t, <-done)
				require.Equal(t, map[string]string{newGateway: newGateway, newDevice: newGateway}, m.macsStored(t))
				require.Nil(t, m.GetDevice(oldDevice))
				require.Len(t, m.GetDevices(), 2)
			})
		})
	}
}

func (m *movingComputer) service() *Service {
	svc := NewService(&config.Config{NetworkDiscovery: config.NetworkDiscoveryConfig{
		Options: config.DiscoveryOptions{ARPScan: true},
	}}, m.DeviceDiscovery, nil)
	svc.running = true
	return svc
}

// The link came up, or the interface was changed, while a scan was running.
func TestRescanDoesNotSkipTheNewNetwork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		svc := m.service()
		done := m.scanInBackground(t.Context())
		<-m.started
		m.moveTo(newGateway, newDevice)
		require.NoError(t, svc.Rescan(t.Context()))
		require.NoError(t, <-done)
		require.Contains(t, m.macsStored(t), newDevice)
	})
}

// The link came up while no scan was running, and DHCP has not answered yet.
func TestALinkUpScanWaitsForAnAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		svc := m.service()
		m.setNoIP(true)
		require.ErrorContains(t, svc.Scan(t.Context()), "no address", "by hand or by the timer")

		done := make(chan error, 1)
		go func() { done <- svc.Rescan(t.Context()) }()
		time.Sleep(10 * time.Second)
		require.True(t, m.IsScanning())
		require.Empty(t, m.started)
		m.setNoIP(false)
		require.NoError(t, <-done)
		require.Len(t, m.macsStored(t), 2)
	})
}
