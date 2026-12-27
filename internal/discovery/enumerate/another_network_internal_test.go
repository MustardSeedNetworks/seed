package enumerate

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

const (
	siteGateway  = "192.0.2.1"
	siteDevice   = "192.0.2.2"
	routedDevice = "198.51.100.9" // behind the router, so without a MAC
	sharedMAC    = "00:00:5E:00:01:01"
	deviceMAC    = "02:00:00:00:00:C1"
	secondMAC    = "02:00:00:00:00:C2"
	hereMAC      = "02:00:00:00:00:A1"
	thereMAC     = "02:00:00:00:00:B1"
)

// sessionsBegun counts how often a device was about to be asked over SNMP.
type sessionsBegun struct{ times atomic.Int32 }

func (c *sessionsBegun) SNMPSession(context.Context) (*snmp.Session, error) {
	c.times.Add(1)
	return nil, errors.New("not in this test")
}

type site struct {
	*Service

	profiler *DeviceProfiler
	asked    sessionsBegun
	subnet   string
}

func newSite(t *testing.T) *site {
	t.Helper()
	s := &site{subnet: "192.0.2.0/24"}
	s.profiler = discovery.NewDeviceProfiler(&discovery.ProfilerConfig{Enabled: true, MaxConcurrent: 1}, &s.asked)
	s.profiler.Start()
	t.Cleanup(s.profiler.Stop)
	d := NewDeviceDiscovery("test0")
	d.nameResolution = false
	d.SetGatewayLookup(func(string) (string, error) { return siteGateway, nil })
	s.Service = NewService(&config.Config{NetworkDiscovery: config.NetworkDiscoveryConfig{
		Options: config.DiscoveryOptions{ARPScan: true},
	}}, d, s.profiler)
	s.profiler.UpdateScanConfig(discovery.PortScanOff, nil, "") // nothing leaves this computer
	s.running = true
	return s
}

// sweep hears the devices given as address and MAC, and waits until they are profiled.
func (s *site) sweep(t *testing.T, heard map[string]string) {
	t.Helper()
	require.NoError(t, s.scanWith(t.Context(), func(context.Context) error {
		began := time.Now()
		_, subnet, err := net.ParseCIDR(s.subnet)
		require.NoError(t, err)
		scanner := s.deviceDiscovery.arpScanner
		scanner.mu.Lock()
		scanner.subnet = subnet
		scanner.entries = make(map[string]*ARPEntry)
		for ip, mac := range heard {
			scanner.entries[ip] = &ARPEntry{IP: ip, MAC: mac, LastSeen: time.Now()}
		}
		scanner.mu.Unlock()
		require.True(t, s.deviceDiscovery.aggregateResults(began, ndpSweep{}))
		return nil
	}))
	require.Eventually(t, func() bool { return s.profiler.GetProfilingStatus().InProgress == 0 },
		10*time.Second, time.Millisecond)
}

// profiles are the profiles that the devices are shown with, by MAC, or by address
// without one.
func (s *site) profiles() map[string]*discovery.DeviceProfile {
	profiles := make(map[string]*discovery.DeviceProfile)
	for _, device := range s.GetDevices() {
		key := device.MAC
		if key == "" {
			key = device.IP
		}
		profiles[key] = device.Profile
	}
	return profiles
}

func TestAShortLossOfTheLinkForgetsNothing(t *testing.T) {
	s := newSite(t)
	here := map[string]string{siteGateway: hereMAC, siteDevice: deviceMAC, routedDevice: ""}
	s.sweep(t, here)
	before, asked := s.profiles(), s.asked.times.Load()
	require.NotNil(t, before[deviceMAC])
	require.NotNil(t, before[routedDevice])

	s.deviceDiscovery.StartOver()
	require.Equal(t, before, s.profiles(), "until the sweep has ended")
	s.sweep(t, here)
	require.Equal(t, before, s.profiles())
	require.Equal(t, asked, s.asked.times.Load())
}

func TestWhatCountsAsAnotherNetwork(t *testing.T) {
	for name, tc := range map[string]struct {
		first, second string // the gateway's MAC, "" if it is not heard
		subnet        string // of the second
		another       bool
	}{
		"another gateway":             {first: hereMAC, second: thereMAC, another: true},
		"another range":               {first: hereMAC, second: hereMAC, subnet: "192.0.2.0/25", another: true},
		"the gateway is not heard":    {first: hereMAC},
		"it was not heard before":     {second: hereMAC},
		"a shared router address":     {first: sharedMAC, second: sharedMAC},
		"to a shared router address":  {first: hereMAC, second: sharedMAC},
		"shared, and another range":   {first: sharedMAC, second: sharedMAC, subnet: "192.0.0.0/16", another: true},
		"only an address of its own":  {first: hereMAC, second: thereMAC, subnet: "169.254.0.0/16"},
		"not heard, but other ranges": {subnet: "192.0.0.0/16", another: true},
	} {
		for how, move := range map[string]func(*DeviceDiscovery){
			"link up":       func(d *DeviceDiscovery) { d.StartOver() },
			"only the VLAN": func(*DeviceDiscovery) {},
		} {
			t.Run(name+", "+how, func(t *testing.T) {
				s := newSite(t)
				hear := func(gateway string) map[string]string {
					heard := map[string]string{routedDevice: ""}
					if gateway != "" {
						heard[siteGateway] = gateway
					}
					return heard
				}
				s.sweep(t, hear(tc.first))
				before := s.profiles()[routedDevice]
				require.NotNil(t, before)

				move(s.deviceDiscovery)
				if tc.subnet != "" {
					s.subnet = tc.subnet
				}
				s.sweep(t, hear(tc.second))
				after := s.profiles()[routedDevice]
				require.NotNil(t, after)
				require.Equal(t, tc.another, before != after)
			})
		}
	}
}

// Many sites use the same addresses.
func TestTheDevicesOfAnotherSiteAtTheSameAddresses(t *testing.T) {
	s := newSite(t)
	s.sweep(t, map[string]string{siteGateway: hereMAC, siteDevice: deviceMAC})
	before := s.profiles()

	s.deviceDiscovery.StartOver()
	s.sweep(t, map[string]string{siteGateway: thereMAC, siteDevice: secondMAC})
	after := s.profiles()
	require.Len(t, after, 4)
	require.Nil(t, after[hereMAC])
	require.Nil(t, after[deviceMAC])
	require.NotNil(t, after[thereMAC])
	require.NotSame(t, before[hereMAC], after[thereMAC])
	require.NotNil(t, after[secondMAC])
	require.NotSame(t, before[deviceMAC], after[secondMAC])

	// The way back.
	s.deviceDiscovery.StartOver()
	s.sweep(t, map[string]string{siteGateway: hereMAC, siteDevice: deviceMAC})
	require.NotNil(t, s.profiles()[deviceMAC])
	require.Nil(t, s.profiles()[secondMAC])
}

func TestAnAddressGivenToAnotherDevice(t *testing.T) {
	s := newSite(t)
	s.sweep(t, map[string]string{siteGateway: hereMAC, siteDevice: deviceMAC})
	before := s.profiles()

	s.sweep(t, map[string]string{siteGateway: hereMAC, siteDevice: secondMAC})
	after := s.profiles()
	require.Same(t, before[hereMAC], after[hereMAC], "nothing changed there")
	require.Nil(t, after[deviceMAC])
	require.NotNil(t, after[secondMAC])
	require.NotSame(t, before[deviceMAC], after[secondMAC])
}

func TestTwoDevicesAtOneAddressGetNothingFoundThere(t *testing.T) {
	for _, ip := range []string{siteDevice, siteGateway} {
		s := newSite(t)
		d := s.deviceDiscovery
		heard := map[string]string{siteGateway: hereMAC, siteDevice: hereMAC, ip: deviceMAC, routedDevice: ""}
		s.sweep(t, heard)
		routed, asked := s.profiles()[routedDevice], s.asked.times.Load()

		d.conflicts = map[string][]string{ip: {deviceMAC, secondMAC}}
		for _, mac := range []string{secondMAC, deviceMAC, secondMAC} {
			heard[ip] = mac
			s.sweep(t, heard)
			require.Nil(t, s.profiles()[deviceMAC])
			require.Nil(t, s.profiles()[secondMAC])
			require.True(t, d.GetDevice(mac).HasDuplicateIP)
			d.storeNames(d.changes, map[string]string{ip: "WHOSE"},
				func(device *DiscoveredDevice, name string) { device.NetBIOSName = name })
			require.Empty(t, d.GetDevice(mac).NetBIOSName)
		}
		require.Equal(t, asked, s.asked.times.Load(), "nothing is asked again")
		require.Same(t, routed, s.profiles()[routedDevice], "it is no other network")

		d.conflicts = nil
		s.sweep(t, heard)
		require.NotNil(t, s.profiles()[secondMAC])
		require.Nil(t, s.profiles()[deviceMAC])
	}
}

// A lookup can take longer than the time to the next sweep.
func TestOneChangedAddressCostsNoOtherItsName(t *testing.T) {
	s := newSite(t)
	d := s.deviceDiscovery
	s.sweep(t, map[string]string{siteGateway: hereMAC, siteDevice: deviceMAC})
	asked := d.changes
	s.sweep(t, map[string]string{siteGateway: hereMAC, siteDevice: secondMAC})
	d.storeNames(asked, map[string]string{siteGateway: "ROUTER", siteDevice: "BEFORE"},
		func(device *DiscoveredDevice, name string) { device.NetBIOSName = name })
	require.Equal(t, "ROUTER", d.GetDevice(hereMAC).NetBIOSName)
	require.Empty(t, d.GetDevice(secondMAC).NetBIOSName)
}

// Only devices that are there now are asked.
func TestNothingIsAskedWhereNobodyWasHeard(t *testing.T) {
	s := newSite(t)
	s.sweep(t, map[string]string{siteGateway: hereMAC, siteDevice: deviceMAC})
	asked := s.asked.times.Load()
	quiet := func(when string) {
		t.Helper()
		for _, ip := range []string{siteGateway, siteDevice} {
			require.Error(t, s.profiler.QueueProfile(ip), when)
		}
		s.GetDevices()
		require.Equal(t, asked, s.asked.times.Load(), when)
	}

	s.deviceDiscovery.StartOver()
	s.profiler.Forget() // so that there is a reason to ask
	quiet("since the link came up")
	s.sweep(t, nil)
	quiet("after a sweep that heard nothing")
	d := s.deviceDiscovery
	d.arpScanner.entries = map[string]*ARPEntry{
		siteGateway: {IP: siteGateway, MAC: hereMAC, State: neighPermanent, LastSeen: time.Now()},
	}
	require.True(t, d.aggregateResults(time.Now(), ndpSweep{}))
	quiet("with an entry set by hand")
	require.Error(t, s.scanWith(t.Context(), func(context.Context) error { return errors.New("no address") }))
	quiet("after a sweep that failed")
}

// A switch sends LLDP from the MAC of a port and answers ARP from another.
func TestASwitchKeepsItsManagementAddressAtItsPort(t *testing.T) {
	const port = "02:00:00:00:00:D1"
	s := newSite(t)
	neighbor := &LLDPNeighbor{SourceMAC: port, ManagementAddress: siteDevice, TTL: 3600, LastSeen: time.Now()}
	s.deviceDiscovery.protoManager = NewManagerWithNeighbors([]*LLDPNeighbor{neighbor}, nil, nil)
	heard := map[string]string{siteGateway: hereMAC, siteDevice: deviceMAC}
	s.sweep(t, heard)
	before := s.profiles()
	require.NotNil(t, before[port])
	require.Same(t, before[deviceMAC], before[port])

	neighbor.LastSeen = time.Now()
	s.sweep(t, heard)
	require.Equal(t, before, s.profiles())

	// On another network it was heard only before.
	s.deviceDiscovery.StartOver()
	s.sweep(t, map[string]string{siteGateway: thereMAC, siteDevice: secondMAC})
	require.Nil(t, s.profiles()[port])
	require.NotNil(t, s.profiles()[secondMAC])
}
