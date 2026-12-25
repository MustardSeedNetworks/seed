// SPDX-License-Identifier: BUSL-1.1

//go:build windows

package tcpprobe

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"golang.org/x/sys/windows"
)

// The first packet is lost and the port is open: the second attempt says so.
func TestALostPacketDoesNotHideAnOpenPort(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ours, theirs := net.Pipe()
		defer func() { _ = theirs.Close() }()
		var tried atomic.Int32
		start := time.Now()
		conn, err := dialTwice(t.Context(), time.Second, func(ctx context.Context) (net.Conn, error) {
			if tried.Add(1) == 1 {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return ours, nil
		})
		if err != nil || conn != ours || time.Since(start) != time.Second/attempts {
			t.Errorf("%v, %v after %v", conn, err, time.Since(start))
		}
		_ = conn.Close()
	})
}

// An answer to the first attempt counts even if it comes after the second began,
// and a connection of the other one is closed.
func TestASlowAnswerCounts(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		first, _ := net.Pipe()
		second, _ := net.Pipe()
		var tried atomic.Int32
		conn, err := dialTwice(t.Context(), time.Second, func(context.Context) (net.Conn, error) {
			if tried.Add(1) == 1 {
				time.Sleep(700 * time.Millisecond)
				return first, nil
			}
			time.Sleep(300 * time.Millisecond)
			return second, nil
		})
		if err != nil || conn != first {
			t.Errorf("%v, %v", conn, err)
		}
		time.Sleep(time.Second)
		synctest.Wait()
		if _, err = second.Write([]byte("x")); err == nil {
			t.Error("the second connection is still open")
		}
	})
}

func TestARefusalAndSilenceEnd(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		if _, err := dialTwice(t.Context(), time.Second, func(context.Context) (net.Conn, error) {
			return nil, windows.WSAECONNREFUSED
		}); !errors.Is(err, windows.WSAECONNREFUSED) || time.Since(start) != 0 {
			t.Errorf("refused: %v after %v", err, time.Since(start))
		}
		if _, err := dialTwice(t.Context(), time.Second, func(ctx context.Context) (net.Conn, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != time.Second {
			t.Errorf("silent: %v after %v", err, time.Since(start))
		}
	})
}
