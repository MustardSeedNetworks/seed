//go:build linux

package netif

import "testing"

// Loopback has no driver statistics: ethtool answers EOPNOTSUPP. That is a
// driver with nothing to count, not a failure to read one (#4170).
func TestDriverStatsOnAnInterfaceWithoutThem(t *testing.T) {
	t.Parallel()

	stats, err := DriverStats("lo")
	if err != nil {
		t.Fatalf("DriverStats(lo) = %v, want no counters and no error", err)
	}
	if len(stats) != 0 {
		t.Errorf("DriverStats(lo) = %v, want no counters", stats)
	}
}
