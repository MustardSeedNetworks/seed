package logging

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// logBuffer is a log sink the throttle's timers and the test share.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// take returns what was logged since the last call.
func (b *logBuffer) take() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	defer b.buf.Reset()
	return b.buf.String()
}

// TestDiskFullThrottle pins #4315: a full disk made one probe log 150,000
// warnings in an hour.
func TestDiskFullThrottle(t *testing.T) {
	t.Parallel()
	full := errors.New("upsert link: executing query: database or disk is full (13)")
	synctest.Test(t, func(t *testing.T) {
		var out logBuffer
		logger := slog.New(newDiskFullThrottle(slog.NewTextHandler(&out, nil), diskFullWindow))
		lines := func() []string { return strings.Split(strings.TrimSpace(out.take()), "\n") }

		for range 1000 {
			logger.WarnContext(context.Background(), "link upsert failed", "error", full)
		}
		logger.Warn("arp upsert failed", "error", full)
		logger.Warn("link upsert failed", "error", errors.New("no such device"))
		require.Len(t, lines(), 3, "one per disk-full message, and every other error")

		time.Sleep(diskFullWindow + time.Second)
		synctest.Wait()
		got := lines()
		require.Len(t, got, 1)
		require.Contains(t, got[0], "link upsert failed")
		require.Contains(t, got[0], "suppressed=998")

		// The disk recovers: the window closes without a line.
		time.Sleep(2 * diskFullWindow)
		synctest.Wait()
		require.Empty(t, out.take())

		logger.Warn("link upsert failed", "error", full)
		require.Len(t, lines(), 1, "a new full disk is reported at once")
		time.Sleep(2 * diskFullWindow)
	})
}
