// SPDX-License-Identifier: BUSL-1.1

package tcpprobe_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/platform/neterr"
	"github.com/MustardSeedNetworks/seed/internal/platform/tcpprobe"
)

func TestDial(t *testing.T) {
	t.Parallel()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	conn, err := tcpprobe.Dial(t.Context(), address, time.Second)
	if err != nil {
		t.Fatalf("open port: %v", err)
	}
	_ = conn.Close()
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	conn, err = tcpprobe.Dial(t.Context(), address, time.Second)
	if conn != nil || !neterr.Refused(err) {
		t.Errorf("closed port: %v, %v", conn, err)
	}
	if took := time.Since(start); took > time.Second/2 {
		t.Errorf("a closed port took %v, want an answer at once", took)
	}

	done, cancel := context.WithCancel(t.Context())
	cancel()
	if conn, err = tcpprobe.Dial(done, address, time.Second); conn != nil || err == nil {
		t.Errorf("after the end: %v, %v", conn, err)
	}
}
