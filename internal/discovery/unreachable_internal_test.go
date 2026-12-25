//go:build !windows

package discovery

import (
	"net"
	"testing"
	"time"

	"golang.org/x/net/ipv4"
)

// "Destination unreachable" ends a trace, but only the destination itself
// saying so means that it was reached.
func TestOnlyTheDestinationCompletesATrace(t *testing.T) {
	const target = "192.0.2.9"
	for _, tc := range []struct {
		from, state string
		completed   bool
	}{
		{target, hopStateReply, true},
		{"192.0.2.1", hopStateUnreachable, false},
	} {
		peer := &net.IPAddr{IP: net.ParseIP(tc.from)}
		tracer := NewTracer(time.Second, 5)
		for name, process := range map[string]func(*TracerouteResult) bool{
			"icmp": func(result *TracerouteResult) bool {
				return tracer.processStreamingICMPResponse(&TracerouteHop{TTL: 2}, icmpProbeResult{
					success: true, peer: peer, messageType: ipv4.ICMPTypeDestinationUnreachable,
				}, result, nil)
			},
			"udp": func(result *TracerouteResult) bool {
				return tracer.processUDPResponse(&TracerouteHop{TTL: 2}, udpProbeResult{
					success: true, peer: peer, messageType: ipv4.ICMPTypeDestinationUnreachable,
				}, result)
			},
		} {
			result := &TracerouteResult{TargetIP: target}
			if !process(result) || result.Completed != tc.completed ||
				len(result.Hops) != 1 || result.Hops[0].State != tc.state {
				t.Errorf("%s, %s says unreachable: %+v", name, tc.from, result)
			}
		}
	}
}
