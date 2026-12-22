package logging

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
)

// diskFullWindow is how often one message about a full disk may repeat.
const diskFullWindow = 5 * time.Minute

// diskFullText is SQLite's message for SQLITE_FULL. Only internal/database may
// import the driver, so this package goes by the text.
const diskFullText = "database or disk is full"

// diskFullThrottle passes the first record of each message that carries a
// "database or disk is full" error, then at most one per window with the
// number held back. Every writer fails on every row while the disk is full:
// one probe logged 150,000 of these in an hour, on the disk that was full
// (#4315). It sits outside the redactor, which turns errors into text.
type diskFullThrottle struct {
	next  slog.Handler
	state *diskFullState
}

type diskFullState struct {
	window time.Duration

	mu   sync.Mutex
	held map[string]*heldRecord // by message, while its window is open
}

// heldRecord is the newest record held back in the current window.
type heldRecord struct {
	next   slog.Handler
	record slog.Record
	count  int
}

func newDiskFullThrottle(next slog.Handler, window time.Duration) *diskFullThrottle {
	return &diskFullThrottle{next: next, state: &diskFullState{window: window, held: map[string]*heldRecord{}}}
}

func (h *diskFullThrottle) Enabled(ctx context.Context, level slog.Level) bool {
	return h.next.Enabled(ctx, level)
}

func (h *diskFullThrottle) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &diskFullThrottle{next: h.next.WithAttrs(attrs), state: h.state}
}

func (h *diskFullThrottle) WithGroup(name string) slog.Handler {
	return &diskFullThrottle{next: h.next.WithGroup(name), state: h.state}
}

func (h *diskFullThrottle) Handle(ctx context.Context, r slog.Record) error {
	if carriesDiskFull(r) && h.state.hold(h.next, r) {
		return nil
	}
	return h.next.Handle(ctx, r)
}

// hold keeps r back when its message already passed in this window, and
// otherwise opens a window for it.
func (s *diskFullState) hold(next slog.Handler, r slog.Record) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if held, open := s.held[r.Message]; open {
		held.next, held.record = next, r.Clone()
		held.count++
		return true
	}
	s.held[r.Message] = &heldRecord{}
	time.AfterFunc(s.window, func() { s.release(r.Message) })
	return false
}

// release ends message's window: it logs the newest record held back, with
// the count, and opens the next window, or forgets the message if none was.
func (s *diskFullState) release(message string) {
	s.mu.Lock()
	held := s.held[message]
	if held.count == 0 {
		delete(s.held, message)
		s.mu.Unlock()
		return
	}
	s.held[message] = &heldRecord{}
	time.AfterFunc(s.window, func() { s.release(message) })
	s.mu.Unlock()

	held.record.AddAttrs(slog.Int("suppressed", held.count-1))
	_ = held.next.Handle(context.Background(), held.record)
}

func carriesDiskFull(r slog.Record) bool {
	full := false
	r.Attrs(func(a slog.Attr) bool {
		if err, ok := a.Value.Any().(error); ok {
			full = strings.Contains(err.Error(), diskFullText)
		}
		return !full
	})
	return full
}
