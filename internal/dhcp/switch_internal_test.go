package dhcp

import (
	"io"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/capture/capturetest"
)

func TestTheDetectorGoesOnAfterEachChangeOfTheInterface(t *testing.T) {
	offer, err := os.ReadFile("testdata/dhcp_offer_rogue.bin")
	require.NoError(t, err)
	opener := &capturetest.ReplayOpener{LinkType: layers.LinkTypeEthernet, Frames: []capturetest.Frame{
		{Data: offer, Info: gopacket.CaptureInfo{CaptureLength: len(offer), Length: len(offer)}},
	}}
	detector := NewRogueDetector(&RogueDetectorConfig{Interface: "eth0"}, WithCapture(opener))
	require.NoError(t, detector.Start())
	t.Cleanup(func() { _ = detector.Stop() })

	offers := func() int {
		if servers := detector.GetRogueServers(); len(servers) == 1 {
			return servers[0].OfferCount
		}
		return 0
	}
	want := func(count int) {
		t.Helper()
		require.Eventually(t, func() bool { return offers() == count }, 5*time.Second, time.Millisecond)
	}
	want(1)
	// It counts anew on another interface, and goes on counting on the same one.
	for _, change := range []struct {
		to     string
		offers int
	}{{"eth1", 1}, {"eth0", 1}, {"eth0", 2}, {"eth1", 1}, {"eth2", 1}} {
		require.NoError(t, detector.SetInterface(change.to))
		require.True(t, detector.IsRunning())
		want(change.offers)
	}
	require.Never(t, func() bool { return !detector.IsRunning() }, 300*time.Millisecond, 5*time.Millisecond)

	// While others ask, and without a pause for the capture.
	var asking sync.WaitGroup
	for _, name := range []string{"eth0", "eth1"} {
		asking.Go(func() {
			for range 20 {
				assertNoError(t, detector.SetInterface(name))
				detector.GetDetectedServers()
			}
		})
	}
	asking.Wait()
	require.Never(t, func() bool { return !detector.IsRunning() }, 300*time.Millisecond, 5*time.Millisecond)
}

func assertNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Error(err)
	}
}

// slowMonitor is a monitor on eth0 that has read a whole exchange and waits with its first
// message until proceed is closed. On another interface there is none.
func slowMonitor(t *testing.T) (*Monitor, chan struct{}) {
	t.Helper()
	own := net.HardwareAddr{2, 0, 0, 0, 0, 1}
	start := time.Now()
	opener := &capturetest.ReplayOpener{LinkType: layers.LinkTypeEthernet, Frames: []capturetest.Frame{
		frame(t, start, message{layers.DHCPMsgTypeRequest, 0, own}),
		frame(t, start, message{layers.DHCPMsgTypeAck, time.Millisecond, own}),
	}}
	reached, proceed := make(chan struct{}), make(chan struct{})
	var once sync.Once
	monitor := NewMonitor("eth0", WithCapture(opener))
	monitor.hardwareAddr = func(string) net.HardwareAddr {
		once.Do(func() { close(reached) })
		<-proceed
		return own
	}
	require.NoError(t, monitor.Start())
	t.Cleanup(monitor.Stop)
	<-reached
	opener.Frames = nil
	return monitor, proceed
}

func TestNothingOfTheInterfaceBeforeIsRecorded(t *testing.T) {
	monitor, proceed := slowMonitor(t)
	time.AfterFunc(50*time.Millisecond, func() { close(proceed) })

	require.NoError(t, monitor.SetInterface("eth1"))

	require.Never(t, func() bool {
		monitor.mu.RLock()
		defer monitor.mu.RUnlock()
		return len(monitor.transactions) > 0 || monitor.lastTiming != nil
	}, 300*time.Millisecond, 5*time.Millisecond)
}

func TestACaptureThatHangsHoldsNobodyUp(t *testing.T) {
	monitor, proceed := slowMonitor(t)
	defer close(proceed)

	changed := make(chan error, 1)
	go func() { changed <- monitor.SetInterface("eth1") }()

	select {
	case err := <-changed:
		require.NoError(t, err)
	case <-time.After(captureEndLimit + 5*time.Second):
		t.Fatal("the change of the interface still waits")
	}
	require.True(t, monitor.IsRunning())
}

// goneOpener opens handles whose interface has gone.
type goneOpener struct{ capturetest.ReplayOpener }

func (o *goneOpener) OpenLive(iface string, n int32, promiscuous bool, timeout time.Duration) (capture.Handle, error) {
	handle, err := o.ReplayOpener.OpenLive(iface, n, promiscuous, timeout)
	return &goneHandle{handle}, err
}

type goneHandle struct{ capture.Handle }

func (*goneHandle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	return nil, gopacket.CaptureInfo{}, io.EOF
}

func TestNeitherRunsOnceItsCaptureHasEnded(t *testing.T) {
	opener := &goneOpener{}
	monitor := NewMonitor("eth0", WithCapture(opener))
	detector := NewRogueDetector(&RogueDetectorConfig{Interface: "eth0"}, WithCapture(opener))
	for name, c := range map[string]interface {
		Start() error
		IsRunning() bool
	}{"monitor": monitor, "detector": detector} {
		t.Run(name, func(t *testing.T) {
			for range 2 { // it can be started again
				require.NoError(t, c.Start())
				require.Eventually(t, func() bool { return !c.IsRunning() }, 5*time.Second, time.Millisecond)
			}
		})
	}
}
