package logging

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// TestDiskFullThrottle pins #4315: a full disk made one probe log 150,000
// warnings in an hour.
func TestDiskFullThrottle(t *testing.T) {
	t.Parallel()
	full := errors.New("upsert link: executing query: database or disk is full (13)")
	synctest.Test(t, func(t *testing.T) {
		var buf bytes.Buffer
		logger := slog.New(newDiskFullThrottle(slog.NewTextHandler(&buf, nil), diskFullWindow))
		lines := func() []string {
			out := strings.Split(strings.TrimSpace(buf.String()), "\n")
			buf.Reset()
			return out
		}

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
		require.Empty(t, buf.String())

		logger.Warn("link upsert failed", "error", full)
		require.Len(t, lines(), 1, "a new full disk is reported at once")
		time.Sleep(2 * diskFullWindow)
	})
}
