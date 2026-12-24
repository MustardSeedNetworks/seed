package wificapture_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/roots/pkg/supervise"

	"github.com/MustardSeedNetworks/roots/pkg/dot11"

	"github.com/MustardSeedNetworks/seed/internal/capture"
	"github.com/MustardSeedNetworks/seed/internal/capture/capturetest"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// --- fakes ----------------------------------------------------------------

type fakeHandle struct {
	mu       sync.Mutex
	frames   [][]byte
	idx      int
	linkType layers.LinkType
	closed   bool
}

func (h *fakeHandle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed || h.idx >= len(h.frames) {
		return nil, gopacket.CaptureInfo{}, io.EOF
	}
	d := h.frames[h.idx]
	h.idx++
	return d, gopacket.CaptureInfo{}, nil
}

func (h *fakeHandle) SetBPFFilter(string) error    { return nil }
func (h *fakeHandle) LinkType() layers.LinkType    { return h.linkType }
func (h *fakeHandle) WritePacketData([]byte) error { return nil }
func (h *fakeHandle) Close()                       { h.mu.Lock(); h.closed = true; h.mu.Unlock() }

type fakeOpener struct {
	handle capture.Handle
	err    error
	calls  int
	iface  string
}

func (o *fakeOpener) OpenLive(iface string, _ int32, _ bool, _ time.Duration) (capture.Handle, error) {
	o.calls++
	o.iface = iface
	return o.handle, o.err
}

type fakeSink struct {
	mu       sync.Mutex
	frames   []*dot11.Frame
	setCalls int
	source   string
	cleared  bool
}

func (s *fakeSink) Ingest(f *dot11.Frame, _ time.Time) {
	s.mu.Lock()
	s.frames = append(s.frames, f)
	s.mu.Unlock()
}
func (s *fakeSink) SetSource(n string) { s.mu.Lock(); s.setCalls++; s.source = n; s.mu.Unlock() }
func (s *fakeSink) ClearSource()       { s.mu.Lock(); s.cleared = true; s.source = ""; s.mu.Unlock() }

func (s *fakeSink) frameCount() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.frames) }

// beaconBytes builds radiotap + an 802.11 beacon advertising ssid (mirrors the
// frame format roots pkg/dot11 decodes).
func beaconBytes(ssid string) []byte {
	bssid := net.HardwareAddr{0x00, 0x11, 0x22, 0x33, 0x44, 0x55}
	frame := []byte{0x80, 0x00, 0x00, 0x00} // FC mgmt/beacon + duration
	frame = append(frame, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff)
	frame = append(frame, bssid...)
	frame = append(frame, bssid...)
	frame = append(frame, 0x00, 0x00)         // sequence control
	frame = append(frame, make([]byte, 8)...) // timestamp
	frame = append(frame, 0x64, 0x00)         // beacon interval
	frame = append(frame, 0x01, 0x00)         // capability (ESS)
	frame = append(frame, 0x00, byte(len(ssid)))
	frame = append(frame, []byte(ssid)...) // SSID IE
	frame = append(frame, 0xde, 0xad, 0xbe, 0xef)
	radiotap := []byte{0x00, 0x00, 0x08, 0x00, 0x00, 0x00, 0x00, 0x00}
	return append(radiotap, frame...)
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatal("condition not met within deadline")
}

// runCapture starts c.Run on its own goroutine and returns the stop function
// the supervisor's Stop stands in for: cancel, then wait for Run to return. A
// Run that ignored its context would hang here rather than leak silently.
func runCapture(t *testing.T, c *wificapture.Capture) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()
	var once sync.Once
	stop := func() {
		once.Do(func() {
			cancel()
			select {
			case err := <-done:
				if err != nil {
					t.Errorf("Run returned %v, want nil", err)
				}
			case <-time.After(5 * time.Second):
				t.Error("Run did not return after its context was cancelled")
			}
		})
	}
	t.Cleanup(stop)
	return stop
}

// --- tests ----------------------------------------------------------------

// badFCSBeaconBytes is beaconBytes behind a radiotap header whose Flags field
// says the frame failed its checksum.
func badFCSBeaconBytes(ssid string) []byte {
	const flagsPresent, badFCS = 0x02, 0x40
	radiotap := []byte{0x00, 0x00, 0x09, 0x00, flagsPresent, 0x00, 0x00, 0x00, badFCS}
	return append(radiotap, beaconBytes(ssid)[8:]...)
}

func TestCaptureIngestsDecodedFramesAndSkipsGarbage(t *testing.T) {
	h := &fakeHandle{
		frames: [][]byte{
			beaconBytes("corp"), {0x01, 0x02, 0x03}, badFCSBeaconBytes("corrupt"), beaconBytes("guest"),
		},
		linkType: layers.LinkTypeIEEE80211Radio,
	}
	sink := &fakeSink{}
	c := wificapture.New(&fakeOpener{handle: h}, sink, "mon0")

	stop := runCapture(t, c)
	waitFor(t, func() bool { return sink.frameCount() == 2 })
	stop()

	if sink.frameCount() != 2 {
		t.Errorf("ingested %d frames, want 2 (2 beacons, garbage and bad FCS skipped)", sink.frameCount())
	}
	sink.mu.Lock()
	for _, f := range sink.frames {
		if f.BSS == nil || f.BSS.SSID == "corrupt" {
			t.Errorf("ingested %+v, want only the good beacons", f.BSS)
		}
	}
	sink.mu.Unlock()
	if sink.setCalls == 0 || !sink.cleared {
		t.Errorf("expected SetSource on start and ClearSource on stop: set=%d cleared=%v", sink.setCalls, sink.cleared)
	}
}

// TestCaptureStopsOnQuietChannel pins seed#2862: a beacon after a read timeout
// proves the loop reads past capture.ErrTimeout, and cancelling on the quiet
// channel that follows must return promptly. Opened without a read timeout,
// libpcap on Linux holds the handle in a read that never returns, so closing
// it, and Run with it, hang.
func TestCaptureStopsOnQuietChannel(t *testing.T) {
	opener := &capturetest.QuietOpener{
		LinkType: layers.LinkTypeIEEE80211Radio,
		Frames:   [][]byte{beaconBytes("corp")},
	}
	sink := &fakeSink{}
	c := wificapture.New(opener, sink, "mon0")

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- c.Run(ctx) }()
	waitFor(t, func() bool { return sink.frameCount() == 1 })

	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return within one second of cancellation on a quiet channel")
	}
}

func TestCaptureRejectsNonMonitorInterface(t *testing.T) {
	h := &fakeHandle{frames: [][]byte{beaconBytes("corp")}, linkType: layers.LinkTypeEthernet}
	sink := &fakeSink{}
	c := wificapture.New(&fakeOpener{handle: h}, sink, "eth0")

	stop := runCapture(t, c)
	stop() // a non-monitor interface returns immediately; wait for that

	if sink.frameCount() != 0 {
		t.Error("non-monitor interface must not ingest frames")
	}
	if sink.setCalls != 0 {
		t.Error("non-monitor interface must not set a capture source")
	}
	h.mu.Lock()
	closed := h.closed
	h.mu.Unlock()
	if !closed {
		t.Error("the non-monitor handle should be closed")
	}
}

func TestCaptureGracefulWhenOpenFails(t *testing.T) {
	sink := &fakeSink{}
	c := wificapture.New(&fakeOpener{err: io.ErrUnexpectedEOF}, sink, "mon0")
	runCapture(t, c)()
	if sink.setCalls != 0 || sink.frameCount() != 0 {
		t.Error("a failed open must not set a source or ingest frames")
	}
}

func TestCaptureDisabledWithoutInterface(t *testing.T) {
	op := &fakeOpener{}
	c := wificapture.New(op, &fakeSink{}, "")
	runCapture(t, c)()
	if op.calls != 0 {
		t.Error("an empty interface must not attempt to open a handle")
	}
}

func TestOptionsApplied(t *testing.T) {
	h := &fakeHandle{frames: [][]byte{beaconBytes("corp")}, linkType: layers.LinkTypeIEEE80211Radio}
	sink := &fakeSink{}
	fixed := time.Unix(1700000000, 0).UTC()
	c := wificapture.New(&fakeOpener{handle: h}, sink, "mon0",
		wificapture.WithClock(func() time.Time { return fixed }),
		wificapture.WithLogger(slog.New(slog.DiscardHandler)),
		wificapture.WithSnapLen(2048),
	)
	stop := runCapture(t, c)
	waitFor(t, func() bool { return sink.frameCount() == 1 })
	stop()
}

type fakeEnabler struct {
	mu          sync.Mutex
	enableCalls int
	restoreHits int
	err         error
	restoreErr  error // returned by GiveBack (default nil)
	hops        int
	hopErr      error
	raises      int // how often the card is switched on again
	onRaise     func()
	taken       int // how often it was switched off again
}

func (e *fakeEnabler) Enable(context.Context, string) (wificapture.Monitor, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.enableCalls++
	if e.err != nil {
		return nil, e.err
	}
	return e, nil
}

func (*fakeEnabler) Name() string { return "mon-wlan1" }

func (e *fakeEnabler) NextChannel(context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.raises > e.taken {
		if e.onRaise != nil {
			e.onRaise()
		}
		return wificapture.ErrCardUp
	}
	e.hops++
	return e.hopErr
}

func (e *fakeEnabler) TakeAgain(context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.taken++
	return nil
}

func (e *fakeEnabler) takenAgain() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.taken
}

func (e *fakeEnabler) GiveBack() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.restoreHits++
	return e.restoreErr
}

func (e *fakeEnabler) hopCount() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.hops
}

func (e *fakeEnabler) counts() (int, int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.enableCalls, e.restoreHits
}

func TestCaptureEnablesMonitorAndRestores(t *testing.T) {
	h := &fakeHandle{frames: [][]byte{beaconBytes("corp")}, linkType: layers.LinkTypeIEEE80211Radio}
	en := &fakeEnabler{}
	opener := &fakeOpener{handle: h}
	c := wificapture.New(opener, &fakeSink{}, "wlan1", wificapture.WithEnabler(en))

	stop := runCapture(t, c)
	waitFor(t, func() bool { enabled, _ := en.counts(); return enabled == 1 })
	stop()
	if opener.iface != "mon-wlan1" {
		t.Errorf("capture opened %q, want the monitor interface", opener.iface)
	}
	if _, restored := en.counts(); restored != 1 {
		t.Errorf("restore calls = %d, want 1 (on stop)", restored)
	}
}

// TestCaptureChangesChannelInSilence: the channel changes with nothing to read
// on the one before.
func TestCaptureChangesChannelInSilence(t *testing.T) {
	en := &fakeEnabler{}
	opener := &capturetest.QuietOpener{LinkType: layers.LinkTypeIEEE80211Radio}
	stop := runCapture(t, wificapture.New(opener, &fakeSink{}, "wlan1", wificapture.WithEnabler(en)))
	waitFor(t, func() bool { return en.hopCount() >= 3 })
	stop()
}

func TestCaptureSwitchesACardOffAgain(t *testing.T) {
	frozen := func() time.Time { return time.Unix(1_700_000_000, 0) }
	var moved time.Duration
	spread := func() time.Time { moved += 21 * time.Second; return time.Unix(1_700_000_000, 0).Add(moved) }
	for name, tt := range map[string]struct {
		raises int
		clock  func() time.Time
	}{
		"six times at once":                    {6, frozen},
		"never seven times within two minutes": {30, spread},
	} {
		t.Run(name, func(t *testing.T) {
			en := &fakeEnabler{raises: tt.raises}
			opener := &capturetest.QuietOpener{LinkType: layers.LinkTypeIEEE80211Radio}
			stop := runCapture(t, wificapture.New(opener, &fakeSink{}, "wlan1",
				wificapture.WithEnabler(en), wificapture.WithClock(tt.clock)))
			waitFor(t, func() bool { return en.hopCount() >= 1 })
			stop()
			if got := en.takenAgain(); got != tt.raises {
				t.Errorf("switched off again %d times, want %d", got, tt.raises)
			}
		})
	}
}

// Whoever keeps switching the card on gets it.
func TestCaptureLeavesACardThatIsSwitchedOnOnceMore(t *testing.T) {
	en := &fakeEnabler{raises: 7}
	opener := &capturetest.QuietOpener{LinkType: layers.LinkTypeIEEE80211Radio}
	if err := wificapture.New(opener, &fakeSink{}, "wlan1", wificapture.WithEnabler(en)).Run(t.Context()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, back := en.counts(); back != 1 || en.takenAgain() != 6 {
		t.Errorf("given back %d times, switched off again %d times, want 1 and 6", back, en.takenAgain())
	}
}

func TestAStopLeavesACardThatJustCameUp(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	en := &fakeEnabler{raises: 1, onRaise: cancel}
	opener := &capturetest.QuietOpener{LinkType: layers.LinkTypeIEEE80211Radio}
	if err := wificapture.New(opener, &fakeSink{}, "wlan1", wificapture.WithEnabler(en)).Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, back := en.counts(); back != 1 || en.takenAgain() != 0 {
		t.Errorf("given back %d times, switched off again %d times, want 1 and 0", back, en.takenAgain())
	}
}

func TestCaptureEndsWhenTheCardDoesNotChangeChannel(t *testing.T) {
	en := &fakeEnabler{hopErr: io.ErrClosedPipe}
	opener := &capturetest.QuietOpener{LinkType: layers.LinkTypeIEEE80211Radio}
	sink := &fakeSink{}
	if err := wificapture.New(opener, sink, "wlan1", wificapture.WithEnabler(en)).Run(t.Context()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, restored := en.counts(); restored != 1 || !sink.cleared {
		t.Errorf("restored %d times, source cleared %v", restored, sink.cleared)
	}
}

func TestCaptureStopsWhenTheRadioCannotBeTaken(t *testing.T) {
	opener := &fakeOpener{handle: &fakeHandle{linkType: layers.LinkTypeIEEE80211Radio}}
	c := wificapture.New(opener, &fakeSink{}, "wlan1", wificapture.WithEnabler(&fakeEnabler{err: io.ErrClosedPipe}))
	if err := c.Run(t.Context()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if opener.calls != 0 {
		t.Error("capture opened an interface after the radio could not be taken")
	}
}

// panickingHandle panics on its second read and then behaves. It stands in for
// a frame the decoder cannot survive.
type panickingHandle struct {
	mu     sync.Mutex
	reads  int
	closed bool
}

func (h *panickingHandle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	h.mu.Lock()
	h.reads++
	n, closed := h.reads, h.closed
	h.mu.Unlock()
	if closed {
		return nil, gopacket.CaptureInfo{}, io.EOF
	}
	if n == 2 {
		panic("forced capture fault")
	}
	return beaconBytes("corp"), gopacket.CaptureInfo{}, nil
}

func (h *panickingHandle) LinkType() layers.LinkType    { return layers.LinkTypeIEEE80211Radio }
func (h *panickingHandle) WritePacketData([]byte) error { return nil }

func (h *panickingHandle) SetBPFFilter(string) error { return nil }

func (h *panickingHandle) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
}

func (h *panickingHandle) isClosed() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.closed
}

// TestRunReleasesTheInterfaceWhenTheLoopPanics: the supervisor restarts a
// faulted worker, so Run must hand the interface back on the way out of a
// panic. If it did not, the retry would open a second handle while the first
// was still held and the adapter still in monitor mode (#2748).
func TestRunReleasesTheInterfaceWhenTheLoopPanics(t *testing.T) {
	h := &panickingHandle{}
	en := &fakeEnabler{}
	sink := &fakeSink{}
	c := wificapture.New(&fakeOpener{handle: h}, sink, "wlan1", wificapture.WithEnabler(en))

	group := supervise.New(slog.New(slog.DiscardHandler))
	group.Add("wifi-capture", supervise.Fatal, c.Run)
	group.Start(t.Context())
	t.Cleanup(func() { _ = group.Stop(context.Background()) })

	waitFor(t, h.isClosed)
	waitFor(t, func() bool { _, restored := en.counts(); return restored == 1 })
	if !sink.cleared {
		t.Error("a panicking loop must clear the capture source on its way out")
	}
}
