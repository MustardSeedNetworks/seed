// Package wificapture is the monitor-mode 802.11 capture producer for the Wi-Fi
// visibility feature. It takes a Wi-Fi card, reads radiotap frames from it (via
// the CGO-confined internal/capture port), decodes them with roots pkg/dot11,
// and feeds them to a sink (the internal/wifi/visibility service). The
// Controller starts and stops that when the operator says so.
//
// The package is CGO-free: the libpcap binding is injected as a capture.Opener
// (DefaultOpener selects the real adapter on cgo/windows builds and a no-op stub
// otherwise), so the read→decode→ingest loop is exercised with a fake handle in
// tests.
package wificapture

import (
	"context"
	"errors"
	"fmt"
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

// Capture opens monitor-mode sessions that feed a Sink.
type Capture struct {
	opener  capture.Opener
	sink    Sink
	radio   Enabler
	snapLen int32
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

// New builds a capture that takes cards through radio, opens them with opener
// and feeds sink.
func New(opener capture.Opener, sink Sink, radio Enabler, opts ...Option) *Capture {
	c := &Capture{
		opener:  opener,
		sink:    sink,
		radio:   radio,
		snapLen: defaultSnapLen,
		now:     time.Now,
		log:     slog.Default(),
	}
	for _, o := range opts {
		o(c)
	}
	return c
}

// Session is a card Seed took and has open. Its Run must be called: that is
// what gives the card back.
type Session struct {
	capture *Capture
	card    string
	monitor Monitor
	handle  capture.Handle
	taken   []time.Time // when the card was switched off again, lately
}

// Open takes the radio of card and opens a capture on it. A card it cannot
// capture on goes back to its network before Open returns.
func (c *Capture) Open(ctx context.Context, card string) (*Session, error) {
	monitor, err := c.radio.Enable(ctx, card)
	if err != nil {
		return nil, fmt.Errorf("take the radio of %s: %w", card, err)
	}
	handle, err := c.opener.OpenLive(monitor.Name(), c.snapLen, true, readTimeout)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("open a capture on %s: %w (%w)", card, err, ErrCutOff), monitor.GiveBack())
	}
	if lt := handle.LinkType(); lt != layers.LinkTypeIEEE80211Radio {
		handle.Close()
		return nil, errors.Join(
			fmt.Errorf(
				"%s delivers %s frames, not 802.11 ones with radiotap (%w)",
				card,
				lt,
				ErrCutOff,
			),
			monitor.GiveBack(),
		)
	}
	return &Session{capture: c, card: card, monitor: monitor, handle: handle}, nil
}

// Run reads frames until ctx ends, which is no error, or the card or check
// fails, and then gives the card back. ErrNotGivenBack means it could not.
//
// It blocks rather than spawning: the read loop belongs to a supervised worker
// (#2748), so a frame the decoder cannot survive does not take the daemon down.
// One goroutine closes the handle on cancellation, another asks check.
func (s *Session) Run(ctx context.Context, check func() error) (err error) {
	c := s.capture
	c.sink.SetSource(s.card)

	running, end := context.WithCancelCause(ctx)
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		<-running.Done()
		s.handle.Close()
	}()
	go watch(running, end, check)

	// Deferred, not sequential: a panic in the loop unwinds through here before
	// the supervisor recovers it, so the card is back on its network before the
	// worker is restarted.
	defer func() {
		end(nil)
		<-closed
		c.sink.ClearSource()
		if back := s.monitor.GiveBack(); back != nil {
			c.log.ErrorContext(ctx, "the Wi-Fi card was not given back", "iface", s.card, "error", back)
			err = errors.Join(err, back)
		}
	}()

	err = s.loop(running)
	removed := err != nil && s.monitor.Removed(running)
	if ctx.Err() != nil {
		return nil // closing the handle is how a capture is stopped
	}
	if ended := context.Cause(running); ended != nil {
		return ended
	}
	if removed {
		return endedError(ProblemRemoved)
	}
	return err
}

// watch asks check now and every checkEvery whether the capture may go on, and
// ends it if not. Nothing waits for it: a check that hangs keeps neither the
// frames nor the card.
func watch(ctx context.Context, end context.CancelCauseFunc, check func() error) {
	defer func() {
		if r := recover(); r != nil {
			end(fmt.Errorf("check whether the Wi-Fi capture may go on: panic: %v", r))
		}
	}()
	for {
		if err := check(); err != nil {
			end(err)
			return
		}
		if !sleep(ctx, checkEvery) {
			return
		}
	}
}

// loop reads frames, moving to the next channel every dwell. A read returns
// within readTimeout, so a silent channel does not hold it. Undecodable frames
// (non-802.11 / malformed) are skipped, never fatal.
func (s *Session) loop(ctx context.Context) error {
	c := s.capture
	var moved time.Time
	for ctx.Err() == nil {
		if time.Since(moved) >= dwell {
			if err := s.hop(ctx); err != nil {
				return err
			}
			moved = time.Now()
		}
		data, _, err := s.handle.ReadPacketData()
		if errors.Is(err, capture.ErrTimeout) {
			continue
		}
		if err != nil {
			return fmt.Errorf("read frames from %s: %w", s.card, err)
		}
		frame, derr := dot11.Decode(data)
		if derr != nil || frame.Radio.BadFCS {
			// A corrupt frame would put a garbled BSSID or SSID in the model.
			continue
		}
		c.sink.Ingest(frame, c.now())
	}
	return nil
}

// hop moves to the next channel. A card that was switched on again goes off
// again, unless that happened too often lately.
func (s *Session) hop(ctx context.Context) error {
	for {
		err := s.monitor.NextChannel(ctx)
		if err == nil {
			return nil
		}
		if !errors.Is(err, ErrCardUp) {
			return fmt.Errorf("change the channel of %s: %w", s.card, err)
		}
		if ctx.Err() != nil {
			return ctx.Err() // the card is about to go back anyway
		}
		now := s.capture.now()
		s.taken = slices.DeleteFunc(s.taken, func(at time.Time) bool { return now.Sub(at) >= takenWithin })
		if len(s.taken) == maxTakenAgain {
			return endedError(ProblemSwitchedOn)
		}
		s.taken = append(s.taken, now)
		s.capture.log.WarnContext(ctx, "the Wi-Fi card was switched on during the capture; switching it off again",
			"iface", s.card, "time", len(s.taken), "of", maxTakenAgain, "within", takenWithin)
		if err = s.monitor.TakeAgain(ctx); err != nil {
			return fmt.Errorf("switch %s off again: %w", s.card, err)
		}
	}
}
