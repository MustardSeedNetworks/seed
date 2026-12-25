//go:build windows

package fingerprint

import (
	"net"
	"os"
	"testing"
	"time"
)

func TestProofPorts(t *testing.T) {
	if os.Getenv("FIRST_HOP") == "" {
		t.Skip("no routers")
	}
	for _, timeout := range []time.Duration{time.Second, 5 * time.Second} {
		prober, err := NewTCPProber(timeout)
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			ip   string
			port int
			want PortState
		}{
			{"10.201.3.2", 8080, PortOpen}, {"10.201.3.2", 81, PortClosed},
			{"10.201.3.2", 8090, PortOpen}, {"10.201.3.2", 8090, PortOpen}, {"10.201.3.99", 80, PortFiltered},
		} {
			began := time.Now()
			got := prober.ProbeTCP(t.Context(), tc.ip, tc.port)
			t.Logf("limit %v, %s:%d: %v, RTT %v, after %v", timeout, tc.ip, tc.port, got.State, got.RTT, time.Since(began).Round(time.Millisecond))
			if got.State != tc.want {
				t.Errorf("want %v", tc.want)
			}
		}
		for _, ip := range []string{"10.201.3.2", "10.201.3.99"} {
			var ports []int
			for p := 1000; p < 2000; p++ {
				ports = append(ports, p)
			}
			began, count := time.Now(), map[PortState]int{}
			for _, r := range prober.ScanPorts(t.Context(), ip, ports, 50) {
				count[r.State]++
			}
			t.Logf("1000 ports of %s, 50 at a time, limit %v: %v, %v", ip, timeout, time.Since(began).Round(time.Millisecond), count)
			if timeout > time.Second {
				break
			}
		}
	}
	_ = net.IP{}
}
