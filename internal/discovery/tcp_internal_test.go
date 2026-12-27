// SPDX-License-Identifier: BUSL-1.1

//go:build !windows

package discovery

import (
	"net"
	"testing"
	"time"
)

// A destination that refuses the connection has been reached.
func TestTCPTracerouteArrivesAtAClosedPort(t *testing.T) {
	t.Parallel()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address = %v", listener.Addr())
	}
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	tracer := NewTracer(5*time.Second, 1)
	got := tracer.sendTCPProbe(t.Context(), &scriptedICMP{}, address.IP, address.Port, 64)
	if got.outcome != tcpProbeRefused {
		t.Errorf("outcome = %v, want refused", got.outcome)
	}
}
