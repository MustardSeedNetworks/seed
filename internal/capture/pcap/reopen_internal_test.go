//go:build cgo || windows

package pcap

import (
	"bytes"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	gpcap "github.com/gopacket/gopacket/pcap"

	"github.com/MustardSeedNetworks/seed/internal/capture"
)

var errDescriptorGone = errors.New("read: device not configured")

type readResult struct {
	data []byte
	err  error
}

// fakeSource is a libpcap handle that replays reads and records what was
// asked of it. Once its reads run out it times out, as a quiet link does.
type fakeSource struct {
	mu      sync.Mutex
	reads   []readResult
	readErr error // every read fails with this once reads run out, when set
	filters []string
	written [][]byte
	closed  int
}

func (f *fakeSource) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.reads) > 0 {
		r := f.reads[0]
		f.reads = f.reads[1:]
		return r.data, gopacket.CaptureInfo{CaptureLength: len(r.data), Length: len(r.data)}, r.err
	}
	if f.readErr != nil {
		return nil, gopacket.CaptureInfo{}, f.readErr
	}
	return nil, gopacket.CaptureInfo{}, gpcap.NextErrorTimeoutExpired
}

func (f *fakeSource) SetBPFFilter(filter string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.filters = append(f.filters, filter)
	return nil
}

func (*fakeSource) LinkType() layers.LinkType { return layers.LinkTypeEthernet }

func (f *fakeSource) WritePacketData(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.written = append(f.written, data)
	return nil
}

func (f *fakeSource) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed++
}

func (f *fakeSource) closeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closed
}

// fakeClock moves only when a test advances it, so reopen spacing and link
// polling are deterministic.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

// linkUp is fake0 up with carrier.
func linkUp() *net.Interface {
	return &net.Interface{Index: 22, Name: "fake0", Flags: net.FlagUp | net.FlagRunning}
}

// newTestHandle wraps first as the open handle on fake0, with a clock that
// stands still, no sleeping, and a link that stays up.
func newTestHandle(first source) (*handle, *fakeClock) {
	clock := &fakeClock{t: time.Unix(1_700_000_000, 0)}
	h := newHandle("fake0", first, func() (source, error) {
		return nil, errors.New("no reopen expected")
	})
	h.now = clock.now
	h.sleep = func(time.Duration) {}
	h.link = func() (*net.Interface, error) { return linkUp(), nil }
	return h, clock
}

// A handle whose reads start failing, as a Linux AF_PACKET socket does when
// its interface goes down, is replaced by a fresh one on the same interface
// carrying the old filter. The failed read reports the interruption as a
// read that delivered no frame, so a reader that loops past ErrTimeout keeps
// capturing, and the next read comes from the fresh handle.
func TestReadReopensAHandleWhoseReadsFail(t *testing.T) {
	t.Parallel()

	dead := &fakeSource{readErr: errDescriptorGone}
	h, _ := newTestHandle(dead)
	if err := h.SetBPFFilter("udp port 67"); err != nil {
		t.Fatalf("SetBPFFilter: %v", err)
	}
	frame := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 1, 2, 3, 4, 5, 6, 0x08, 0x06}
	fresh := &fakeSource{reads: []readResult{{data: frame}}}
	var opened int
	h.open = func() (source, error) {
		opened++
		return fresh, nil
	}

	_, _, err := h.ReadPacketData()
	if !errors.Is(err, capture.ErrInterrupted) || !errors.Is(err, capture.ErrTimeout) {
		t.Fatalf("failed read = %v, want ErrInterrupted that is also ErrTimeout", err)
	}
	var interrupted *capture.InterruptedError
	if !errors.As(err, &interrupted) || !errors.Is(interrupted.Cause, errDescriptorGone) {
		t.Errorf("failed read = %v, want it to carry the cause %v", err, errDescriptorGone)
	}
	if errors.Is(err, io.EOF) {
		t.Errorf("failed read = %v reads as io.EOF, which ends a gopacket PacketSource", err)
	}
	if opened != 1 || dead.closeCount() != 1 {
		t.Fatalf("opened %d, dead closed %d times; want 1 and 1", opened, dead.closeCount())
	}
	if len(fresh.filters) != 1 || fresh.filters[0] != "udp port 67" {
		t.Errorf("fresh handle filters = %q, want the old filter", fresh.filters)
	}

	data, _, err := h.ReadPacketData()
	if err != nil || !bytes.Equal(data, frame) {
		t.Fatalf("read after reopen = %x, %v; want the fresh handle's frame", data, err)
	}
	if err = h.WritePacketData(frame); err != nil {
		t.Fatalf("write after reopen: %v", err)
	}
	if len(fresh.written) != 1 || len(dead.written) != 0 {
		t.Errorf("write went to the wrong handle: fresh %d, dead %d", len(fresh.written), len(dead.written))
	}
}

// While reopening keeps failing each read waits out the caller's read timeout
// and reports the interruption, and attempts are spaced by reopenInterval:
// a dead descriptor costs one open per interval, not one per read.
func TestReadSpacesReopenAttemptsWhileTheLinkIsGone(t *testing.T) {
	t.Parallel()

	h, clock := newTestHandle(&fakeSource{readErr: errDescriptorGone})
	attempts := 0
	h.open = func() (source, error) {
		attempts++
		return nil, errDescriptorGone
	}
	var slept []time.Duration
	h.sleep = func(d time.Duration) { slept = append(slept, d) }
	h.readTimeout = 50 * time.Millisecond

	steps := []struct {
		advance      time.Duration
		wantAttempts int
	}{
		{0, 1},
		{100 * time.Millisecond, 1},
		{500 * time.Millisecond, 1},
		{reopenInterval, 2},
		{100 * time.Millisecond, 2},
	}
	for i, s := range steps {
		clock.advance(s.advance)
		if _, _, err := h.ReadPacketData(); !errors.Is(err, capture.ErrInterrupted) {
			t.Fatalf("read %d = %v, want ErrInterrupted", i, err)
		}
		if attempts != s.wantAttempts {
			t.Errorf("after read %d: %d reopen attempts, want %d", i, attempts, s.wantAttempts)
		}
	}
	// The first read failed on the live handle and returned at once; every
	// later read had no handle and waited out the read timeout instead.
	if len(slept) != len(steps)-1 {
		t.Errorf("slept %d times, want %d", len(slept), len(steps)-1)
	}
	for _, d := range slept {
		if d != h.readTimeout {
			t.Errorf("slept %v, want the read timeout %v", d, h.readTimeout)
		}
	}
}

// A closed handle is never reopened, and its reads are not timeouts, so a
// reader looping past ErrTimeout still stops when its owner closes it.
func TestReadDoesNotReopenAClosedHandle(t *testing.T) {
	t.Parallel()

	first := &fakeSource{readErr: errDescriptorGone}
	h, _ := newTestHandle(first)
	h.open = func() (source, error) {
		t.Error("reopened a closed handle")
		return nil, errDescriptorGone
	}
	h.Close()
	h.Close()

	if _, _, err := h.ReadPacketData(); !errors.Is(err, io.EOF) || errors.Is(err, capture.ErrTimeout) {
		t.Fatalf("read after Close = %v, want io.EOF and no timeout", err)
	}
	if first.closeCount() != 1 {
		t.Errorf("underlying handle closed %d times, want 1", first.closeCount())
	}
}

// A link that drops and comes back gets a fresh handle once it is up again,
// even though no read failed: a macOS BPF descriptor opened before the drop
// can go on timing out after the link returns (niac-go#3354). An interface
// re-created under the same name with a new index does too. While the link is
// down, reads report the interruption.
func TestReadReopensWhenTheLinkComesBack(t *testing.T) {
	t.Parallel()

	up := linkUp()
	down := &net.Interface{Index: 22, Name: "fake0", Flags: net.FlagUp}
	recreated := &net.Interface{Index: 31, Name: "fake0", Flags: net.FlagUp | net.FlagRunning}
	cases := []struct {
		name            string
		steps           []*net.Interface
		wantReopens     int
		wantInterrupted []bool
	}{
		{
			name:            "steady link",
			steps:           []*net.Interface{up, up, up},
			wantInterrupted: []bool{false, false, false},
		},
		{
			name:            "link drops and returns",
			steps:           []*net.Interface{up, down, down, up},
			wantReopens:     1,
			wantInterrupted: []bool{false, true, true, true},
		},
		{
			name:            "interface re-created",
			steps:           []*net.Interface{up, recreated},
			wantReopens:     1,
			wantInterrupted: []bool{false, true},
		},
		{
			name:            "link still down",
			steps:           []*net.Interface{up, down, down},
			wantInterrupted: []bool{false, true, true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, clock := newTestHandle(&fakeSource{})
			reopens := 0
			h.open = func() (source, error) {
				reopens++
				return &fakeSource{}, nil
			}
			for i, iface := range tc.steps {
				h.link = func() (*net.Interface, error) { return iface, nil }
				clock.advance(linkPollInterval)
				_, _, err := h.ReadPacketData()
				if !errors.Is(err, capture.ErrTimeout) {
					t.Fatalf("read %d = %v, want a timeout", i, err)
				}
				if got := errors.Is(err, capture.ErrInterrupted); got != tc.wantInterrupted[i] {
					t.Errorf("read %d interrupted = %v, want %v (err %v)", i, got, tc.wantInterrupted[i], err)
				}
			}
			if reopens != tc.wantReopens {
				t.Errorf("%d reopens, want %d", reopens, tc.wantReopens)
			}
		})
	}
}

// Link state is polled at most once per linkPollInterval, not on every
// timed-out read: readers time out every 100 ms or so.
func TestReadPollsTheLinkAtMostOncePerInterval(t *testing.T) {
	t.Parallel()

	h, clock := newTestHandle(&fakeSource{})
	polls := 0
	h.link = func() (*net.Interface, error) {
		polls++
		return linkUp(), nil
	}
	for range 5 {
		clock.advance(linkPollInterval / 5)
		if _, _, err := h.ReadPacketData(); !errors.Is(err, capture.ErrTimeout) {
			t.Fatalf("read = %v, want a timeout", err)
		}
	}
	if polls != 1 {
		t.Errorf("%d link polls in one interval, want 1", polls)
	}
}

// An interface the host cannot look up by name, such as a Windows NPF device
// path, is not watched: its reads are plain timeouts and it is never
// reopened for want of a link state.
func TestReadIgnoresAnInterfaceItCannotLookUp(t *testing.T) {
	t.Parallel()

	h, clock := newTestHandle(&fakeSource{})
	h.link = func() (*net.Interface, error) { return nil, errors.New("no such network interface") }
	for range 3 {
		clock.advance(linkPollInterval)
		_, _, err := h.ReadPacketData()
		if !errors.Is(err, capture.ErrTimeout) || errors.Is(err, capture.ErrInterrupted) {
			t.Fatalf("read = %v, want a plain timeout", err)
		}
	}
}

// A frame read on the old handle while the link was last seen down means the
// descriptor still delivers: the outage is over, and a quiet read before the
// next link poll is a plain timeout, so one drop is reported once.
func TestReadEndsAnOutageWhenFramesFlowAgain(t *testing.T) {
	t.Parallel()

	frame := []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 1, 2, 3, 4, 5, 6, 0x08, 0x06}
	src := &fakeSource{}
	h, clock := newTestHandle(src)
	down := &net.Interface{Index: 22, Name: "fake0", Flags: net.FlagUp}
	h.link = func() (*net.Interface, error) { return down, nil }
	h.open = func() (source, error) {
		t.Error("reopened a handle that still delivers frames")
		return nil, errDescriptorGone
	}

	clock.advance(linkPollInterval)
	if _, _, err := h.ReadPacketData(); !errors.Is(err, capture.ErrInterrupted) {
		t.Fatalf("read with the link down = %v, want ErrInterrupted", err)
	}
	src.reads = []readResult{{data: frame}}
	if data, _, err := h.ReadPacketData(); err != nil || !bytes.Equal(data, frame) {
		t.Fatalf("frame read = %x, %v; want the frame", data, err)
	}
	h.link = func() (*net.Interface, error) { return linkUp(), nil }
	_, _, err := h.ReadPacketData()
	if !errors.Is(err, capture.ErrTimeout) || errors.Is(err, capture.ErrInterrupted) {
		t.Fatalf("quiet read after frames resumed = %v, want a plain timeout", err)
	}
}
