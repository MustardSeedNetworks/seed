//go:build cgo || windows

// Package pcap is the libpcap-backed adapter for the capture port.
//
// The build constraint (cgo || windows) keeps this package out of CGO_ENABLED=0
// builds on non-Windows platforms, where libpcap cannot be linked — there the
// composition root selects the CGO-free no-op adapter (nullcapture) instead, and
// a CGO_ENABLED=0 `go build ./...` skips this package cleanly. On Windows
// gopacket/pcap is CGO-free (wpcap), so live capture is retained there.
//
// It is the ONLY package in seed that imports github.com/gopacket/gopacket/pcap,
// and therefore the only CGO-tainted (libpcap-linked) package. A depguard rule
// confines gopacket/pcap to this package so the taint cannot leak back into the
// domain. See docs/architecture/CGO_BUILD_STRATEGY.md.
package pcap

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcap"

	"github.com/MustardSeedNetworks/seed/internal/capture"
)

const (
	// reopenInterval spaces attempts to reopen a handle, so an interface that
	// stays gone costs one open per interval rather than one per read.
	reopenInterval = time.Second

	// linkPollInterval spaces link-state checks: readers time out every
	// 100 ms or so, and the link is looked up at most once per interval.
	linkPollInterval = time.Second
)

// errClosed is what a read or write on a closed handle returns. It is not a
// timeout, so a reader that loops past capture.ErrTimeout stops, and it is
// [io.EOF], as libpcap's closed handle is, so gopacket's PacketSource stops too.
var errClosed = fmt.Errorf("capture: handle closed: %w", io.EOF)

// Compile-time guarantee: this adapter implements the port.
var _ capture.Opener = Opener{}

// Opener is the libpcap-backed capture.Opener.
type Opener struct{}

// New returns a libpcap-backed capture.Opener.
func New() Opener { return Opener{} }

// OpenLive opens a live libpcap capture handle. It refuses a non-positive
// timeout, which gopacket would turn into a read that blocks Close. The
// handle it returns survives a link drop (see handle).
func (Opener) OpenLive(
	iface string,
	snaplen int32,
	promiscuous bool,
	timeout time.Duration,
) (capture.Handle, error) {
	if timeout <= 0 {
		return nil, capture.ErrNoReadTimeout
	}
	open := func() (source, error) {
		h, err := pcap.OpenLive(iface, snaplen, promiscuous, timeout)
		if err != nil {
			// An explicit nil interface, not a typed-nil *pcap.Handle.
			return nil, err
		}
		return h, nil
	}
	first, err := open()
	if err != nil {
		// Return an explicit nil interface (not a typed-nil *handle) so
		// callers' `handle == nil` checks behave. Callers add feature context.
		return nil, err
	}
	h := newHandle(iface, first, open)
	h.readTimeout = timeout
	return h, nil
}

// source is what the adapter uses of a *pcap.Handle; tests substitute it.
type source interface {
	ReadPacketData() ([]byte, gopacket.CaptureInfo, error)
	SetBPFFilter(filter string) error
	LinkType() layers.LinkType
	WritePacketData(data []byte) error
	Close()
}

// handle is a live capture that outlives a link drop (#4131, niac-go#3354).
// A read that fails, as a Linux socket's does when its interface goes down,
// closes the libpcap handle and opens a fresh one on the same interface with
// the same filter. A macOS BPF descriptor opened before a drop can instead go
// on timing out after the link returns, so the link is also polled, and a
// link that comes back, or an interface re-created under the same name, gets
// a fresh handle too. Reads made across the outage return
// capture.ErrInterrupted. Its read timeout is the port's capture.ErrTimeout.
type handle struct {
	iface       string
	readTimeout time.Duration
	linkType    layers.LinkType
	open        func() (source, error)
	link        func() (*net.Interface, error)
	now         func() time.Time
	sleep       func(time.Duration)

	// mu is held shared for a read or write on src, and exclusively to
	// replace or close it, so Close waits for a read in flight as libpcap's
	// own Close does.
	mu         sync.RWMutex
	src        source // nil while no fresh handle could be opened
	filter     string
	closed     bool
	lastReopen time.Time
	lastPoll   time.Time
	linkIndex  int
	linkDown   bool
}

func newHandle(iface string, first source, open func() (source, error)) *handle {
	return &handle{
		iface:    iface,
		linkType: first.LinkType(),
		open:     open,
		link:     func() (*net.Interface, error) { return net.InterfaceByName(iface) },
		now:      time.Now,
		sleep:    time.Sleep,
		src:      first,
	}
}

func (h *handle) ReadPacketData() ([]byte, gopacket.CaptureInfo, error) {
	h.mu.RLock()
	if h.closed {
		h.mu.RUnlock()
		return nil, gopacket.CaptureInfo{}, errClosed
	}
	src := h.src
	if src == nil {
		h.mu.RUnlock()
		return nil, gopacket.CaptureInfo{}, h.retry()
	}
	data, ci, err := src.ReadPacketData()
	linkDown := h.linkDown
	h.mu.RUnlock()
	err = portError(err)
	switch {
	case err == nil:
		if linkDown {
			h.framesFlow()
		}
		return data, ci, nil
	case errors.Is(err, capture.ErrTimeout):
		return nil, ci, h.watchLink(err)
	default:
		return nil, ci, h.replace(src, err)
	}
}

// framesFlow ends an outage the link poll saw: a frame on the old handle
// means its descriptor still delivers, so it needs no fresh one, and a quiet
// read before the next poll must not start a second outage.
func (h *handle) framesFlow() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.linkDown = false
}

// replace drops src after a failed read and tries a fresh handle at once. A
// closed handle's read error is returned as it is.
func (h *handle) replace(failed source, cause error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return cause
	}
	if h.src == failed {
		failed.Close()
		h.src = nil
	}
	h.reopenLocked()
	return &capture.InterruptedError{Cause: cause}
}

// retry is a read with no handle: it tries a fresh one when an attempt is
// due, and otherwise waits out the read timeout so the reader does not spin.
func (h *handle) retry() error {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return errClosed
	}
	reopened := h.reopenLocked()
	h.mu.Unlock()
	if !reopened {
		h.sleep(h.readTimeout)
	}
	return &capture.InterruptedError{}
}

// watchLink turns a timed-out read into an interrupted one while the link is
// down, and reopens the handle when the link comes back or the interface was
// re-created. An interface the host cannot look up by name, such as a
// Windows NPF device path, is not watched.
func (h *handle) watchLink(timeout error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errClosed
	}
	now := h.now()
	if !h.lastPoll.IsZero() && now.Sub(h.lastPoll) < linkPollInterval {
		if h.linkDown {
			return &capture.InterruptedError{}
		}
		return timeout
	}
	h.lastPoll = now
	ifc, err := h.link()
	if err != nil {
		return timeout
	}
	recreated := h.linkIndex != 0 && ifc.Index != h.linkIndex
	h.linkIndex = ifc.Index
	if ifc.Flags&net.FlagRunning == 0 {
		h.linkDown = true
		return &capture.InterruptedError{}
	}
	if !h.linkDown && !recreated {
		return timeout
	}
	h.linkDown = !h.reopenLocked()
	return &capture.InterruptedError{}
}

// reopenLocked replaces the handle with a fresh one carrying the filter, at
// most once per reopenInterval. h.mu is held.
func (h *handle) reopenLocked() bool {
	now := h.now()
	if !h.lastReopen.IsZero() && now.Sub(h.lastReopen) < reopenInterval {
		return false
	}
	h.lastReopen = now
	fresh, err := h.open()
	if err != nil {
		return false
	}
	if h.filter != "" {
		if err = fresh.SetBPFFilter(h.filter); err != nil {
			fresh.Close()
			return false
		}
	}
	if h.src != nil {
		h.src.Close()
	}
	h.src = fresh
	slog.Default().Warn("Reopened packet capture after a link interruption", "interface", h.iface)
	return true
}

// SetBPFFilter installs filter on the open handle and keeps it for any handle
// opened after a link drop.
func (h *handle) SetBPFFilter(filter string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return errClosed
	}
	if h.src != nil {
		if err := h.src.SetBPFFilter(filter); err != nil {
			return err
		}
	}
	h.filter = filter
	return nil
}

func (h *handle) LinkType() layers.LinkType { return h.linkType }

// WritePacketData injects data on the open handle. With no handle, while the
// link is gone, it is an interrupted write.
func (h *handle) WritePacketData(data []byte) error {
	h.mu.RLock()
	defer h.mu.RUnlock()
	switch {
	case h.closed:
		return errClosed
	case h.src == nil:
		return &capture.InterruptedError{}
	}
	return h.src.WritePacketData(data)
}

func (h *handle) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	if h.src != nil {
		h.src.Close()
	}
}

func portError(err error) error {
	if errors.Is(err, pcap.NextErrorTimeoutExpired) {
		return capture.ErrTimeout
	}
	return err
}
