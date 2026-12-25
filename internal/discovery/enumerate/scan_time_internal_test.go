package enumerate

import (
	"context"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

const quietSweep = 6 * time.Second // what a /24 takes in which nobody answers

// timedScanner is on 192.0.2.0/24, where .2 answers, and has the target networks
// 198.18.0.0/24 up to 198.18.<targets-1>.0/24, where only .9 answers.
func timedScanner(t *testing.T, targets int) *ARPScanner {
	t.Helper()
	s := NewARPScanner("test0", nil)
	s.localIP = net.ParseIP("192.0.2.7").To4()
	_, subnet, err := net.ParseCIDR("192.0.2.0/24")
	require.NoError(t, err)
	s.subnet = subnet
	s.readNeighbours = func() ([]*ARPEntry, error) { return nil, nil }
	var cidrs []string
	for i := range targets {
		cidrs = append(cidrs, target(i))
	}
	require.NoError(t, s.SetTargetNetworks(cidrs))
	s.echo = func(ctx context.Context, ips []net.IP) ([]PingResult, error) {
		results := make([]PingResult, len(ips))
		for i, ip := range ips {
			if i%pingSweepWorkers == 0 && i > 0 || i == len(ips)-1 {
				select {
				case <-ctx.Done():
					return results, nil
				case <-time.After(time.Second):
				}
			}
			answers := ip.String() == "192.0.2.2" || strings.HasSuffix(ip.String(), ".9")
			results[i] = PingResult{IP: ip.String(), Reachable: answers}
		}
		return results, nil
	}
	return s
}

func target(i int) string {
	return (&net.IPNet{IP: net.IPv4(198, 18, byte(i), 0), Mask: net.CIDRMask(24, 32)}).String()
}

// scanFor scans for at most limit and returns the networks that were not finished.
func scanFor(t *testing.T, s *ARPScanner, limit time.Duration) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	defer cancel()
	_, err := s.sweepNetworks(ctx, s.subnet, s.targetNetworks)
	require.NoError(t, err)
	unfinished := []string{}
	for _, network := range s.LastSweepCoverage() {
		if network.Unfinished {
			unfinished = append(unfinished, network.Subnet)
		}
	}
	return unfinished
}

func TestAScanThatRunsOutOfTimeKeepsWhatItFound(t *testing.T) {
	s := timedScanner(t, 6)
	s.readNeighbours = func() ([]*ARPEntry, error) {
		return []*ARPEntry{{IP: "192.0.2.1", MAC: gatewayMAC, State: neighReachable}}, nil
	}
	s.echo = func(ctx context.Context, ips []net.IP) ([]PingResult, error) {
		results := make([]PingResult, len(ips))
		if ips[0].String() == "198.18.4.1" {
			<-ctx.Done() // the time runs out while the fifth is swept
			ips = ips[:100]
		}
		for i, ip := range ips {
			answers := ip.String() == "192.0.2.2" || strings.HasSuffix(ip.String(), ".9")
			results[i] = PingResult{IP: ip.String(), Reachable: answers}
		}
		return results, nil
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	require.NoError(t, s.scanNetworks(ctx, s.subnet, s.localIP, s.targetNetworks))
	d, stored := NewDeviceDiscovery("test0"), &sweepRecorder{}
	d.arpScanner = s
	d.SetDBWriter(stored)
	d.SetGatewayLookup(func(string) (string, error) { return "192.0.2.1", nil })
	d.aggregateResults()

	require.Len(t, stored.sweeps, 1)
	var saved, covered []string
	for device := range stored.sweeps[0].Heard {
		saved = append(saved, device.IP)
	}
	for _, network := range stored.sweeps[0].Covered {
		covered = append(covered, network.Prefix)
	}
	require.ElementsMatch(t, []string{
		"192.0.2.1", "192.0.2.2", "192.0.2.9", "198.18.0.9", "198.18.1.9", "198.18.2.9", "198.18.3.9", "198.18.4.9",
	}, saved)
	// An unfinished network counts no missed day.
	require.ElementsMatch(t, []string{"192.0.2.0/24", target(0), target(1), target(2), target(3)}, covered)
	require.Equal(t, []SweepCoverage{
		{Subnet: target(4), Total: 254, Unfinished: true},
		{Subnet: target(5), Total: 254, Unfinished: true},
	}, s.LastSweepCoverage()[5:])
}

func TestEveryNetworkThatFitsGetsItsTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for targets := 1; targets <= 9; targets++ {
			for _, limit := range []time.Duration{
				2*quietSweep + 1, 2*quietSweep + quietSweep/2, 3*quietSweep + 1, 3*quietSweep + quietSweep/2, 5 * quietSweep,
			} {
				s := timedScanner(t, targets)
				waiting := make(map[string]int) // the scans since a network was finished
				for range 40 {
					unfinished := scanFor(t, s, limit)
					for i := range targets {
						waiting[target(i)]++
						if !slices.Contains(unfinished, target(i)) {
							waiting[target(i)] = 0
						}
						require.LessOrEqual(
							t,
							waiting[target(i)],
							2*targets,
							"%s of %d in %s",
							target(i),
							targets,
							limit,
						)
					}
				}
			}
		}
	})
}

func TestANetworkThatNeverFitsDoesNotKeepOthersFromTheirTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := timedScanner(t, 2)
		for scan := range 4 {
			scanFor(t, s, quietSweep+quietSweep/2)
			require.Contains(t, s.swept, []string{"198.18.0.9", "198.18.1.9"}[scan%2])
			require.NotContains(t, s.swept, []string{"198.18.1.9", "198.18.0.9"}[scan%2])
			clear(s.swept)
		}
	})
}

func TestAStoppedScanKeepsNothing(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := timedScanner(t, 3)
		ctx, cancel := context.WithCancel(t.Context())
		time.AfterFunc(2*quietSweep, cancel)
		require.ErrorIs(t, s.scanNetworks(ctx, s.subnet, s.localIP, s.targetNetworks), context.Canceled)
		require.Empty(t, s.entries)
	})
}

func TestHostsIn(t *testing.T) {
	for cidr, want := range map[string]int{
		"10.0.0.0/22": 1016, "10.0.0.0/24": 254, "10.0.0.0/30": 2, "10.0.0.0/31": 0, "10.0.0.1/32": 0, "fd00::/64": 0,
	} {
		_, subnet, err := net.ParseCIDR(cidr)
		require.NoError(t, err)
		require.Equal(t, want, hostsIn(subnet), cidr)
	}
}
