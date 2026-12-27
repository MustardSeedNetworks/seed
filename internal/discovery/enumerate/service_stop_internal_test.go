package enumerate

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// A stop used to wait for the name lookups of a sweep that was still at work:
// they ended with a deadline of their own, not with the service. launchd
// kills a daemon that takes 20 seconds.
func TestStopDuringASweepEndsItsNameLookups(t *testing.T) {
	svc := observedService(t)
	svc.cfg.NetworkDiscovery.ScanTimeout = time.Minute
	lookups := make(chan struct{}, 1)
	svc.deviceDiscovery.nameLookups = []func(context.Context){func(ctx context.Context) {
		lookups <- struct{}{}
		<-ctx.Done() // no device ever answers
	}}
	// A sweep in its follow-up checks: its lookups run, and its context stays
	// open. The loopback interface has nothing to sweep, so this stands in.
	checks := make(chan struct{})
	defer close(checks)
	svc.scanFunc = func(context.Context) error {
		svc.deviceDiscovery.startNameLookups(svc.deviceDiscovery.life)
		<-checks
		return nil
	}

	if err := svc.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	<-lookups

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		svc.Stop()
	}()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop still waits for lookups that nobody answers")
	}
}

// Reload stops and goes on sweeping, so a stop must not end later lookups too.
func TestNameLookupsRunAgainAfterAStop(t *testing.T) {
	d := NewDeviceDiscovery(realInterface(t))
	d.Stop()

	got := make(chan error, 1)
	d.nameLookups = []func(context.Context){func(ctx context.Context) { got <- ctx.Err() }}
	d.startNameLookups(d.life)
	d.nameResWg.Wait()

	select {
	case err := <-got:
		if err != nil {
			t.Errorf("the lookup's context had ended: %v", err)
		}
	default:
		t.Error("no lookup ran")
	}
}

// The limit is their own: every caller ends the context of its scan as soon as the
// scan returns.
func TestNameLookupsHaveALimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		d := NewDeviceDiscovery("test0")
		defer d.Stop()
		d.nameLookups = []func(context.Context){func(ctx context.Context) { <-ctx.Done() }}
		start := time.Now()
		d.startNameLookups(d.life)
		d.nameResWg.Wait()
		require.Equal(t, nameLookupTime, time.Since(start))
	})
}

// Devices are kept by MAC address, names are found by IP address.
func TestANameGoesToTheDevicesAtItsAddress(t *testing.T) {
	const mac, other = "02:00:00:00:00:05", "02:00:00:00:00:06"
	d := NewDeviceDiscovery("test0")
	d.devices[mac] = &DiscoveredDevice{MAC: mac, IP: "192.0.2.5"}
	d.devices["ip:192.0.2.5"] = &DiscoveredDevice{IP: "192.0.2.5"}
	d.devices[other] = &DiscoveredDevice{MAC: other, IP: "192.0.2.6"}

	store := func(device *DiscoveredDevice, name string) { device.NetBIOSName = name }
	d.storeNames(d.changes-1, map[string]string{"192.0.2.5": "ELSEWHERE"}, store)
	require.Empty(t, d.devices[mac].NetBIOSName, "a name asked for on another network")
	d.storeNames(d.changes, map[string]string{"192.0.2.5": "PRINTER"}, store)

	for _, key := range []string{mac, "ip:192.0.2.5"} {
		require.Equal(t, "PRINTER", d.devices[key].NetBIOSName)
		require.Equal(t, "PRINTER", d.devices[key].DisplayName)
	}
	require.Empty(t, d.devices[other].NetBIOSName)
}

func TestANewDeviceDoesNotGetTheNameOfTheOneBefore(t *testing.T) {
	const mac = "02:00:00:00:00:05"
	d := NewDeviceDiscovery("test0")
	d.mdnsResolver.SetName("192.0.2.5", "printer.local")
	d.devices[mac] = &DiscoveredDevice{MAC: mac, IP: "192.0.2.5"}
	ctx, cancel := context.WithCancel(t.Context())
	cancel() // it is asked and does not answer
	d.ResolveMDNSNames(ctx)
	require.Empty(t, d.devices[mac].MDNSName)
}
