package enumerate

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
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
	iface := realInterface(t)
	s := newSite(t)
	s.running = false // no sweep of its own
	profile := func() {
		s.profiler.SetPresent(map[string]bool{siteDevice: true})
		require.NoError(t, s.profiler.QueueProfile(siteDevice))
		require.Eventually(t, func() bool { return s.profiler.IsProfiled(siteDevice) },
			10*time.Second, 10*time.Millisecond)
	}
	profile()
	require.NoError(t, s.SetInterface(iface))
	require.False(t, s.profiler.IsProfiled(siteDevice))

	profile()
	require.NoError(t, s.SetInterface(iface))
	require.True(t, s.profiler.IsProfiled(siteDevice), "the interface is the same")
}

// Two networks often give their gateway the same address. The first device answers on
// the second one too, but only over IPv6.
func TestDevicesOfTwoNetworksAtOneAddress(t *testing.T) {
	s := newSite(t)
	d := s.deviceDiscovery
	s.sweep(t, map[string]string{siteDevice: deviceMAC})
	changes := d.changes
	name := func(device *DiscoveredDevice, name string) { device.NetBIOSName = name }
	d.storeNames(changes, map[string]string{siteDevice: "FIRST"}, name)
	require.NotNil(t, s.profiles()[deviceMAC])

	require.NoError(t, d.SetInterface(realInterface(t)))
	require.Error(t, s.profiler.QueueProfile(siteDevice), "nobody was heard there yet")
	s.sweep(t, map[string]string{siteDevice: secondMAC})
	d.mu.Lock()
	neighbor := NDPNeighbor{IPv6: "fe80::1", MAC: deviceMAC, LastSeen: time.Now()}
	d.mergeNDPNeighborIntoDevice(d.devices[deviceMAC], neighbor)
	d.mu.Unlock()
	d.storeNames(changes, map[string]string{siteDevice: "FIRST"}, name)
	require.Empty(t, d.GetDevice(secondMAC).NetBIOSName, "asked for on the other interface")
	d.storeNames(d.changes, map[string]string{siteDevice: "SECOND"}, name)

	require.Nil(t, s.profiles()[deviceMAC], "what is at the address now is another device")
	require.NotNil(t, s.profiles()[secondMAC])
	require.Equal(t, "FIRST", d.GetDevice(deviceMAC).NetBIOSName)
	require.Equal(t, "SECOND", d.GetDevice(secondMAC).NetBIOSName)
}
