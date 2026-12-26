package enumerate

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// realInterface names an interface that exists on this host. SetInterface
// validates the name (#840), and the loopback is spelled lo0 on darwin and lo
// on linux, so the name cannot be a literal.
func realInterface(t *testing.T) string {
	t.Helper()
	ifaces, err := net.Interfaces()
	if err != nil || len(ifaces) == 0 {
		t.Skipf("no interfaces to switch to: %v", err)
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagLoopback != 0 {
			return iface.Name
		}
	}
	return ifaces[0].Name
}

func discoveringService(t *testing.T) (*Service, chan string, string) {
	t.Helper()
	scans := make(chan string, 4)
	iface := realInterface(t)
	svc := &Service{
		cfg: &config.Config{NetworkDiscovery: config.NetworkDiscoveryConfig{
			Options:     config.DiscoveryOptions{ARPScan: true},
			ScanTimeout: time.Second,
		}},
		deviceDiscovery: NewDeviceDiscovery(iface),
		scanFunc: func(context.Context) error {
			scans <- "scan"
			return nil
		},
	}
	return svc, scans, iface
}

// seed#2674, owner decision 2026-09-15: the sweep follows the interface. Until
// now SetInterface only swapped the name, so a laptop moved from Ethernet to
// Wi-Fi kept showing the old subnet's devices until the rescan timer fired.
func TestSetInterfaceRescansTheNewInterface(t *testing.T) {
	svc, scans, iface := discoveringService(t)
	svc.running = true

	if err := svc.SetInterface(iface); err != nil {
		t.Fatalf("SetInterface: %v", err)
	}

	select {
	case <-scans:
	case <-time.After(2 * time.Second):
		t.Fatal("interface change did not trigger a discovery sweep")
	}
}

// A service that is not running has nothing to rescan; an interface change
// must not start traffic behind a stopped service.
func TestSetInterfaceDoesNotScanWhileStopped(t *testing.T) {
	svc, scans, iface := discoveringService(t)

	if err := svc.SetInterface(iface); err != nil {
		t.Fatalf("SetInterface: %v", err)
	}

	select {
	case <-scans:
		t.Fatal("a stopped service scanned on an interface change")
	case <-time.After(250 * time.Millisecond):
	}
}

// With every active method off there is nothing to sweep, so an interface
// change stays quiet even while the service runs.
func TestSetInterfaceDoesNotScanWithoutAnActiveMethod(t *testing.T) {
	svc, scans, iface := discoveringService(t)
	svc.running = true
	svc.cfg.NetworkDiscovery.Options = config.DiscoveryOptions{}

	if err := svc.SetInterface(iface); err != nil {
		t.Fatalf("SetInterface: %v", err)
	}

	select {
	case <-scans:
		t.Fatal("scanned with every active discovery method off")
	case <-time.After(250 * time.Millisecond):
	}
}

// Profiles are kept by IP address, which may be another device's on the new network.
func TestSetInterfaceForgetsTheProfilesOfTheNetworkBefore(t *testing.T) {
	const ip = "192.0.2.5"
	iface := realInterface(t)
	profiler := discovery.NewDeviceProfiler(&discovery.ProfilerConfig{Enabled: true, MaxConcurrent: 1}, nil)
	profiler.Start()
	defer profiler.Stop()
	svc := &Service{cfg: &config.Config{}, deviceDiscovery: NewDeviceDiscovery("before0"), profiler: profiler}

	require.NoError(t, profiler.QueueProfile(ip))
	require.Eventually(t, func() bool { return profiler.IsProfiled(ip) }, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, svc.SetInterface(iface))
	require.False(t, profiler.IsProfiled(ip))

	require.NoError(t, profiler.QueueProfile(ip))
	require.Eventually(t, func() bool { return profiler.IsProfiled(ip) }, 10*time.Second, 10*time.Millisecond)
	require.NoError(t, svc.SetInterface(iface))
	require.True(t, profiler.IsProfiled(ip), "the interface is the same")
}

// Two networks often give their gateway the same address. The first device answers on
// the second one too, but only over IPv6.
func TestDevicesOfTwoNetworksAtOneAddress(t *testing.T) {
	const ip, first, second = "192.168.1.1", "02:00:00:00:00:01", "02:00:00:00:00:02"
	profiler := discovery.NewDeviceProfiler(&discovery.ProfilerConfig{Enabled: true, MaxConcurrent: 1}, nil)
	profiler.Start()
	defer profiler.Stop()
	d := NewDeviceDiscovery("before0")
	svc := &Service{cfg: &config.Config{}, deviceDiscovery: d, profiler: profiler}
	var overIPv6 []NDPNeighbor
	heard := func(mac string) {
		d.arpScanner.mu.Lock()
		d.arpScanner.entries = map[string]*ARPEntry{ip: {IP: ip, MAC: mac, LastSeen: time.Now()}}
		d.arpScanner.mu.Unlock()
		d.aggregateResults(ndpSweep{neighbors: overIPv6})
	}
	asked := func(iface, name string) {
		d.storeNames(iface, map[string]string{ip: name},
			func(device *DiscoveredDevice, name string) { device.NetBIOSName = name })
	}
	devices := func() map[string]*DiscoveredDevice {
		byMAC := make(map[string]*DiscoveredDevice)
		for _, device := range svc.GetDevices() {
			byMAC[device.MAC] = device
		}
		return byMAC
	}
	profiled := func(mac string) func() bool {
		return func() bool { return devices()[mac].Profile != nil }
	}

	heard(first)
	asked("before0", "FIRST")
	require.Eventually(t, profiled(first), 10*time.Second, 10*time.Millisecond)

	iface := realInterface(t)
	require.NoError(t, svc.SetInterface(iface))
	// The first device is on this network, too, but answers over IPv6 only.
	overIPv6 = []NDPNeighbor{{IPv6: "fe80::1", MAC: first, State: neighReachable, LastSeen: time.Now()}}
	heard(second)
	d.mu.Lock()
	d.mergeNDPNeighborIntoDevice(d.devices[first], NDPNeighbor{IPv6: "fe80::1", MAC: first, LastSeen: time.Now()})
	d.mu.Unlock()
	asked(iface, "SECOND")
	require.Eventually(t, profiled(second), 10*time.Second, 10*time.Millisecond)

	got := devices()
	require.Len(t, got, 2)
	require.Equal(t, "FIRST", got[first].NetBIOSName)
	require.Nil(t, got[first].Profile, "what is at the address now is another device")
	require.Equal(t, "SECOND", got[second].NetBIOSName)
}
