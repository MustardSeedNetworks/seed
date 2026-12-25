//go:build windows

package discovery

import (
	"os"
	"strings"
	"testing"
	"time"
)

func hops(result *TracerouteResult) string {
	var s []string
	for _, h := range result.Hops {
		s = append(s, h.State+" "+h.IP)
	}
	return strings.Join(s, ", ")
}

func TestProofProduct(t *testing.T) {
	first := os.Getenv("FIRST_HOP")
	if first == "" {
		t.Skip("no routers")
	}
	tracer := NewTracer(time.Second, 6)
	for _, tc := range []struct {
		to, hops  string
		completed bool
	}{
		{"10.201.3.2", "reply " + first + ", reply 10.201.1.2, timeout , reply 10.201.3.2", true},
		{"10.201.3.99", "reply " + first + ", reply 10.201.1.2, timeout , ", false},
		{"10.201.9.9", "reply " + first + ", unreachable 10.201.1.2", false},
		{"240.0.0.1", "", false},
	} {
		began := time.Now()
		result := tracer.TraceICMP(t.Context(), tc.to)
		got := hops(result)
		t.Logf("%s: %s; completed %v, error %q, %v", tc.to, got, result.Completed, result.Error, time.Since(began))
		if !strings.HasPrefix(got, tc.hops) || result.Completed != tc.completed {
			t.Errorf("%s: want %s, completed %v", tc.to, tc.hops, tc.completed)
		}
		if tc.to == "240.0.0.1" && result.Error != "no route to host" {
			t.Errorf("error %q", result.Error)
		}
		if tc.to == "10.201.3.99" && len(result.Hops) != 6 {
			t.Errorf("%d hops, want 6", len(result.Hops))
		}
	}
	monitor := NewPathMonitor("10.201.3.2")
	for range 3 {
		monitor.Observe(tracer.TraceICMP(t.Context(), "10.201.3.2"))
	}
	snapshot := monitor.Snapshot()
	for _, h := range snapshot.Hops {
		t.Logf("monitor hop %d: %v, loss %v%%", h.TTL, h.Addresses, h.LossPct)
	}
	if len(snapshot.Hops) != 4 || snapshot.Hops[2].LossPct != 100 || snapshot.Hops[1].Addresses[0].IP != "10.201.1.2" {
		t.Errorf("monitor = %+v", snapshot)
	}
}
