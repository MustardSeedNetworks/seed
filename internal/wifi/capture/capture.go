// Package wificapture is the monitor-mode 802.11 capture producer for the Wi-Fi
// visibility feature. It opens a live-capture handle on a monitor-capable
// interface (via the CGO-confined internal/capture port), reads radiotap frames,
// decodes them with roots pkg/dot11, and feeds the decoded frames to a sink
// (the internal/wifi/visibility service).
//
// The package is CGO-free: the libpcap binding is injected as a capture.Opener
// (DefaultOpener selects the real adapter on cgo/windows builds and a no-op stub
// otherwise), so the read→decode→ingest loop is exercised with a fake handle in
// tests. Capture degrades gracefully — a missing interface, an open failure, or a
// non-monitor (non-radiotap) link type disables capture with a log line rather
// than an error, leaving the visibility endpoints to serve an empty airspace.
package wificapture

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/gopacket/gopacket/layers"

	"github.com/MustardSeedNetworks/roots/pkg/dot11"

	"github.com/MustardSeedNetworks/seed/internal/capture"
)

// defaultSnapLen is the per-packet capture length. Radiotap + a full management
// frame with its information elements fits comfortably; data frames are captured
// only far enough to attribute a client to its BSSID.
const defaultSnapLen = 65535

// readTimeout bounds each read so cancellation can close the handle on a quiet
// channel (see capture.ErrTimeout).
const readTimeout = 100 * time.Millisecond

// dwell is how long capture listens on one channel. Access points send a beacon
// about every 100 ms, so each has two chances to be heard per visit, and a
// round of some forty channels takes ten seconds.
const dwell = 250 * time.Millisecond

// maxTakenAgain is how often within takenWithin a capture switches off a card
// that was switched on meanwhile. NetworkManager does that when it takes the
// lost link for a failure: four times in 67 s as measured, and hardly after
// that. A person does it when they want their Wi-Fi back.
const (
	maxTakenAgain = 6
	takenWithin   = 2 * time.Minute
)

// Sink receives decoded frames and capture-source lifecycle signals. The
// visibility service satisfies it.
type Sink interface {
	Ingest(f *dot11.Frame, at time.Time)
	SetSource(name string)
	ClearSource()
}

// Capture owns a monitor-mode read loop feeding a Sink. Lifecycle (Start/Stop)
// mirrors the other background components; all methods are concurrency-safe.
type Capture struct {
	opener  capture.Opener
	sink    Sink
	iface   string
	snapLen int32
	enabler Enabler
	now     func() time.Time
	log     *slog.Logger
}

// Option configures a Capture.
type Option func(*Capture)

// WithClock overrides the timestamp source (for tests).
func WithClock(now func() time.Time) Option {
	return func(c *Capture) {
		if now != nil {
			c.now = now
		}
	}
}

// WithLogger sets the logger.
func WithLogger(l *slog.Logger) Option {
	return func(c *Capture) {
		if l != nil {
			c.log = l
		}
	}
}

// WithSnapLen overrides the per-packet capture length.
func WithSnapLen(n int32) Option {
	return func(c *Capture) {
		if n > 0 {
			c.snapLen = n
		}
	}
}

// WithEnabler installs an Enabler that takes the interface's radio for monitor
// mode before capture and gives it back afterwards. Without one, capture is
// bring-your-own monitor (the interface must already be in monitor mode).
func WithEnabler(e Enabler) Option {
	return func(c *Capture) {
		if e != nil {
			c.enabler = e
		}
	}
}

// New builds a capture bound to opener, feeding sink from iface (the monitor
// interface name; empty disables capture).
func New(opener capture.Opener, sink Sink, iface string, opts ...Option) *Capture {
	c := &Capture{
		opener:  opener,
		sink:    sink,
		iface:   iface,
		snapLen: defaultSnapLen,
		now:     time.Now,
		log:     slog.Default(),
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Interface is the monitor interface the capture reads, empty when disabled.
func (c *Capture) Interface() string { return c.iface }

// Run opens the capture handle and reads frames until ctx is cancelled. It
// returns nil immediately and leaves capture disabled (with a log line) when no
// interface is configured, the handle cannot be opened, or the interface is not
// in monitor mode — these are normal degraded states, not startup failures.
//
// It blocks rather than spawning: the read loop is a supervised worker (#2748),
// and the `go c.loop` it replaced put frame decoding outside the supervisor's
// recover, so one malformed-frame panic took the daemon down. The one goroutine
// that remains closes the handle on cancellation; it does no decoding and
// cannot fault.
func (c *Capture) Run(ctx context.Context) error {
	if c.iface == "" {
		c.log.InfoContext(ctx, "wifi capture disabled: no monitor interface configured")
		return nil
	}

	var monitor Monitor = ownMonitor(c.iface)
	if c.enabler != nil {
		var err error
		if monitor, err = c.enabler.Enable(ctx, c.iface); err != nil {
			c.log.WarnContext(ctx, "wifi capture unavailable: cannot take the radio",
				"iface", c.iface, "error", err)
			return nil
		}
	}

	handle, err := c.opener.OpenLive(monitor.Name(), c.snapLen, true, readTimeout)
	if err != nil {
		c.giveBack(monitor)
		c.log.WarnContext(ctx, "wifi capture unavailable: cannot open interface",
			"iface", c.iface, "error", err)
		return nil
	}
	if lt := handle.LinkType(); lt != layers.LinkTypeIEEE80211Radio {
		handle.Close()
		c.giveBack(monitor)
		c.log.WarnContext(ctx, "wifi capture unavailable: interface is not in monitor mode (radiotap required)",
			"iface", c.iface, "linkType", lt.String())
		return nil
	}

	c.sink.SetSource(c.iface)
	c.log.InfoContext(ctx, "wifi monitor capture started", "iface", c.iface)

	// The closer also watches the loop's own exit: a read error ends the loop
	// with ctx still live, and a closer parked on ctx.Done() alone would never
	// return, so Run could not.
	stopped := make(chan struct{})
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		select {
		case <-ctx.Done():
		case <-stopped:
		}
		handle.Close()
	}()

	// Deferred, not sequential: a panic in the loop unwinds through here before
	// the supervisor recovers it, so the handle is closed and the interface
	// restored before Run is retried. Without it a restart would open a second
	// handle while the first is still held and the interface still in monitor
	// mode.
	defer func() {
		close(stopped)
		<-closed
		c.sink.ClearSource()
		c.giveBack(monitor)
	}()

	c.loop(ctx, handle, monitor)
	return nil
}

// giveBack returns the radio. Until that succeeds the card is off its network;
// the error says how to do it by hand.
func (c *Capture) giveBack(monitor Monitor) {
	if err := monitor.GiveBack(); err != nil {
		c.log.Error("the Wi-Fi card is still off its network", "iface", c.iface, "error", err)
	}
}

// loop reads frames, moving to the next channel every dwell, until the handle
// is closed (by Stop), a read error occurs or the radio cannot be moved. A read
// returns within readTimeout, so a silent channel does not hold it.
// Undecodable frames (non-802.11 / malformed) are skipped, never fatal.
func (c *Capture) loop(ctx context.Context, handle capture.Handle, monitor Monitor) {
	var moved time.Time
	var taken []time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		if time.Since(moved) >= dwell {
			if err := c.hop(ctx, monitor, &taken); err != nil {
				if ctx.Err() == nil {
					c.log.ErrorContext(ctx, "wifi capture stopped: the card does not change channel",
						"iface", c.iface, "error", err)
				}
				return
			}
			moved = time.Now()
		}
		data, _, err := handle.ReadPacketData()
		if errors.Is(err, capture.ErrTimeout) {
			continue
		}
		if err != nil {
			// Closed handle (Stop) or a fatal read error ends the loop.
			return
		}
		frame, derr := dot11.Decode(data)
		if derr != nil || frame.Radio.BadFCS {
			// A corrupt frame would put a garbled BSSID or SSID in the model.
			continue
		}
		c.sink.Ingest(frame, c.now())
	}
}

// hop moves to the next channel. A card that was switched on again goes off
// again, unless that happened too often lately; taken is when.
func (c *Capture) hop(ctx context.Context, monitor Monitor, taken *[]time.Time) error {
	for {
		err := monitor.NextChannel(ctx)
		if !errors.Is(err, ErrCardUp) {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err() // the card is about to go back anyway
		}
		now := c.now()
		*taken = slices.DeleteFunc(*taken, func(at time.Time) bool { return now.Sub(at) >= takenWithin })
		if len(*taken) == maxTakenAgain {
			return err
		}
		*taken = append(*taken, now)
		c.log.WarnContext(ctx, "the Wi-Fi card was switched on during the capture; switching it off again",
			"iface", c.iface, "time", len(*taken), "of", maxTakenAgain, "within", takenWithin)
		if err = monitor.TakeAgain(ctx); err != nil {
			return err
		}
	}
}
