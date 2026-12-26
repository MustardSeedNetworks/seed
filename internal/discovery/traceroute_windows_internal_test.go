//go:build windows

package discovery

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestTraceICMPReachesThisHost(t *testing.T) {
	var streamed []TracerouteHop
	result := NewTracer(time.Second, 5).TraceICMPStreaming(t.Context(), "127.0.0.1",
		func(hop TracerouteHop, _ *TracerouteResult) bool {
			streamed = append(streamed, hop)
			return true
		})
	if !result.Completed || result.Error != "" || len(result.Hops) != 1 || result.Hops[0].State != hopStateReply ||
		result.Hops[0].RTT <= 0 {
		t.Errorf("trace = %+v", result)
	}
	if len(streamed) != 1 || streamed[0] != result.Hops[0] {
		t.Errorf("streamed %+v, want the hops of the result", streamed)
	}
}

// Windows refuses this address: nothing was sent, so there is no hop.
func TestTraceICMPWithoutARoute(t *testing.T) {
	result := NewTracer(time.Second, 5).TraceICMP(t.Context(), "240.0.0.1")
	if result.Completed || len(result.Hops) != 0 || result.Error == "" {
		t.Errorf("trace = %+v", result)
	}
}

func TestNoRouteIsNamed(t *testing.T) {
	for _, code := range []error{windows.ERROR_NETWORK_UNREACHABLE, windows.ERROR_HOST_UNREACHABLE} {
		if got := noRoute(code).Error(); got != "no route to host" {
			t.Errorf("%v became %q", code, got)
		}
	}
	if other := errors.New("other"); !errors.Is(noRoute(other), other) {
		t.Error("another error is lost")
	}
}

func TestTraceTCPAndUDPAreRefused(t *testing.T) {
	tracer := NewTracer(time.Second, 5)
	for _, result := range []*TracerouteResult{
		tracer.TraceTCP(t.Context(), "127.0.0.1", 80), tracer.TraceUDP(t.Context(), "127.0.0.1", 33434),
	} {
		if result.Completed || result.Error != errOnlyICMP {
			t.Errorf("%s trace = %+v", result.Protocol, result)
		}
	}
}
