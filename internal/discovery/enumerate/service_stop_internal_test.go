package enumerate

import (
	"context"
	"testing"
	"time"
)

// A stop used to wait for the name lookups of a sweep that was still at work:
// they ended with the sweep's own deadline, not with the service. launchd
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
	svc.scanFunc = func(ctx context.Context) error {
		svc.deviceDiscovery.startNameLookups(ctx, svc.deviceDiscovery.life)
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
	d.startNameLookups(t.Context(), d.life)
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
