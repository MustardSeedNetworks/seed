package enumerate

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// tableAt gives the ARP table of a scanner on 192.0.2.0/24 as it is some time after
// the sweep.
func tableAt(start time.Time, states func(time.Duration) map[string]string) func() ([]*ARPEntry, error) {
	return func() ([]*ARPEntry, error) {
		var entries []*ARPEntry
		for ip, state := range states(time.Since(start)) {
			entries = append(entries, &ARPEntry{IP: ip, MAC: "02:00:00:00:00:01", State: state})
		}
		return entries, nil
	}
}

func sweptScanner(swept map[string]bool) *ARPScanner {
	s := NewARPScanner("lo", nil)
	_, s.subnet, _ = net.ParseCIDR("192.0.2.0/24")
	s.swept = swept
	return s
}

// The steps measured on Linux and Windows after the ping of a sweep: a living device
// that ignores ping is asked again after 5 s and answers; one that has gone is given up.
func TestASweepWaitsUntilTheSystemHasAsked(t *testing.T) {
	const silent, gone, pinged, notSwept = "192.0.2.3", "192.0.2.4", "192.0.2.2", "192.0.2.5"
	synctest.Test(t, func(t *testing.T) {
		s := sweptScanner(map[string]bool{silent: false, gone: false, pinged: true})
		s.readNeighbours = tableAt(time.Now(), func(after time.Duration) map[string]string {
			table := map[string]string{pinged: neighDelay, silent: neighDelay, gone: neighDelay, notSwept: neighStale}
			if after >= 5*time.Second {
				table[silent], table[gone] = neighReachable, neighProbe
			}
			if after >= 8*time.Second {
				delete(table, gone)
			}
			return table
		})
		start := time.Now()
		entries, err := s.settledNeighbours(t.Context())
		require.NoError(t, err)
		require.Equal(t, 8*time.Second, time.Since(start))

		s.markHeard(entries, time.Now())
		heard := map[string]bool{}
		for _, entry := range entries {
			heard[entry.IP] = !entry.LastSeen.IsZero()
		}
		require.Equal(t, map[string]bool{pinged: true, silent: true, notSwept: false}, heard)
	})
}

func TestTheWaitForTheARPTableEnds(t *testing.T) {
	asking := func(time.Duration) map[string]string { return map[string]string{"192.0.2.4": neighProbe} }
	for name, tc := range map[string]struct {
		ctx   func(context.Context) (context.Context, context.CancelFunc)
		swept map[string]bool
		want  time.Duration
	}{
		"after 10 s": {context.WithCancel, map[string]bool{"192.0.2.4": false}, neighbourSettleMax},
		"not when the scan has used up its time": {func(ctx context.Context) (context.Context, context.CancelFunc) {
			return context.WithTimeout(ctx, time.Second)
		}, map[string]bool{"192.0.2.4": false}, neighbourSettleMax},
		"at once after a stop": {func(ctx context.Context) (context.Context, context.CancelFunc) {
			ctx, cancel := context.WithCancel(ctx)
			cancel()
			return ctx, cancel
		}, map[string]bool{"192.0.2.4": false}, 0},
		"at once for an address that answered":      {context.WithCancel, map[string]bool{"192.0.2.4": true}, 0},
		"at once for an address that was not swept": {context.WithCancel, map[string]bool{}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := tc.ctx(t.Context())
				defer cancel()
				s := sweptScanner(tc.swept)
				start := time.Now()
				s.readNeighbours = tableAt(start, asking)
				_, err := s.settledNeighbours(ctx)
				require.NoError(t, err)
				require.Equal(t, tc.want, time.Since(start))
			})
		})
	}
}

// An entry that is only left over neither makes a device nor keeps one alive.
func TestALeftoverARPEntryIsNoDevice(t *testing.T) {
	const known, mac = "02:00:00:00:00:05", "02:00:00:00:00:06"
	before := time.Now().Add(-time.Hour)
	d := NewDeviceDiscovery("lo")
	d.devices[known] = &DiscoveredDevice{MAC: known, IP: "192.0.2.5", LastSeen: before}
	d.arpScanner.entries = map[string]*ARPEntry{
		"192.0.2.9": {IP: "192.0.2.9", MAC: known, State: neighStale},
		"192.0.2.6": {IP: "192.0.2.6", MAC: mac, State: neighStale},
	}
	d.mergeARPResults(time.Now(), map[string]bool{})
	require.Len(t, d.devices, 1)
	require.Equal(t, before, d.devices[known].LastSeen)
	require.Equal(t, "192.0.2.5", d.devices[known].IP)
}

func TestAnUnreadableARPTableIsNoticed(t *testing.T) {
	own := []net.IP{net.ParseIP("192.0.2.7")}
	entry := func(state string) []*ARPEntry { return []*ARPEntry{{IP: "192.0.2.2", State: state}} }
	for name, tc := range map[string]struct {
		swept   map[string]bool
		entries []*ARPEntry
		err     error
		want    bool
	}{
		"error":                             {nil, nil, errors.New("no such call"), true},
		"empty, though a neighbour is here": {map[string]bool{"192.0.2.2": true}, nil, nil, true},
		"entry without a readable state":    {nil, entry(neighUnknown), nil, true},
		"complete":                          {map[string]bool{"192.0.2.2": true}, entry(neighReachable), nil, false},
		"nobody here":                       {map[string]bool{"192.0.2.2": false}, nil, nil, false},
		"only this computer answered":       {map[string]bool{"192.0.2.7": true}, nil, nil, false},
		"a device behind a router":          {map[string]bool{"198.51.100.2": true}, nil, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			s := sweptScanner(tc.swept)
			s.noteNeighbourTable(t.Context(), tc.entries, tc.err, own)
			require.Equal(t, tc.want, s.NeighbourTableUnreadable())
			s.noteNeighbourTable(t.Context(), entry(neighReachable), nil, append(own, net.ParseIP("192.0.2.2")))
			require.False(t, s.NeighbourTableUnreadable(), "the next sweep could read it")
		})
	}
}

// A sweep that was stopped did not ask everybody.
func TestAStoppedSweepCoversNothing(t *testing.T) {
	requireAPingSweepIsPossible(t)
	s := NewARPScanner("lo", nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, subnet, err := net.ParseCIDR("127.0.0.0/29")
	require.NoError(t, err)
	_, coverage, err := s.pingSweep(ctx, subnet)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, coverage.Swept)
}

// Windows lists the broadcast address of the subnet among its permanent entries.
func TestABroadcastAddressIsNoNeighbour(t *testing.T) {
	s := sweptScanner(nil)
	s.readNeighbours = func() ([]*ARPEntry, error) {
		return []*ARPEntry{
			{IP: "192.0.2.255", MAC: "FF:FF:FF:FF:FF:FF", State: neighPermanent},
			{IP: "192.0.2.2", MAC: "02:00:00:00:00:01", State: neighReachable},
		}, nil
	}
	entries, err := s.readARPTable()
	require.NoError(t, err)
	require.Len(t, entries, 1)
}

// A device that ignores ping is asked for once, while its own network is swept. By the
// end of a sweep of several networks, its entry is an old one.
func TestADeviceHeardEarlyInALongSweepCounts(t *testing.T) {
	const early, gone = "192.0.2.3", "192.0.2.4"
	synctest.Test(t, func(t *testing.T) {
		s := sweptScanner(map[string]bool{early: false, gone: false})
		s.readNeighbours = tableAt(time.Now(), func(after time.Duration) map[string]string {
			if after >= 6*time.Second && after < 21*time.Second {
				return map[string]string{early: neighReachable, gone: neighStale}
			}
			return map[string]string{early: neighStale, gone: neighStale}
		})
		start := time.Now()
		heard := s.neighboursHeardDuring(func() { time.Sleep(42 * time.Second) })
		require.Equal(t, 42*time.Second, time.Since(start), "it costs no time")

		entries, err := s.settledNeighbours(t.Context())
		require.NoError(t, err)
		s.markHeard(entries, time.Now())
		got := map[string]time.Time{}
		for _, entry := range oneForEachAddress(append(entries, heard...)) {
			got[entry.IP] = entry.LastSeen
		}
		require.Equal(t, map[string]time.Time{early: start.Add(20 * time.Second), gone: {}}, got)
	})
}

// The settings can be saved at any time.
func TestTheNetworksCanChangeWhileTheTableIsRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := sweptScanner(nil)
		s.readNeighbours = func() ([]*ARPEntry, error) {
			return []*ARPEntry{{IP: "10.1.0.2", MAC: "02:00:00:00:00:01", State: neighReachable}}, nil
		}
		heard := s.neighboursHeardDuring(func() {
			for i := range 10 {
				time.Sleep(neighbourPoll)
				s.SetInterface(fmt.Sprintf("test%d", i))
				require.NoError(t, s.SetTargetNetworks([]string{"10.1.0.0/24"}))
			}
		})
		require.Len(t, heard, 1)
	})
}

// synctest fails if a goroutine is left behind.
func TestTheReaderStopsWhenTheSweepPanics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		require.PanicsWithValue(t, "sweep", func() {
			sweptScanner(nil).neighboursHeardDuring(func() { panic("sweep") })
		})
	})
}

func TestWhichOfTwoEntriesSpeaksForAnAddress(t *testing.T) {
	now := time.Now()
	entry := func(mac, state string, heard time.Time) *ARPEntry {
		return &ARPEntry{IP: "192.0.2.3", MAC: mac, State: state, LastSeen: heard}
	}
	for name, tc := range map[string]struct{ right, wrong *ARPEntry }{
		"heard before not heard": {entry("A", neighReachable, now), entry("B", neighStale, time.Time{})},
		"heard early in the sweep before not heard": {
			entry("A", neighReachable, now.Add(-time.Minute)), entry("B", neighStale, time.Time{}),
		},
		// A ping answer counts for the address, so for both.
		"the one just asked when the address answered a ping": {
			entry("A", neighDelay, now), entry("B", neighStale, now),
		},
		"the device that has the address now": {
			entry("A", neighReachable, now), entry("B", neighReachable, now.Add(-time.Minute)),
		},
		"always the same of two equal ones": {entry("B", neighReachable, now), entry("A", neighReachable, now)},
	} {
		t.Run(name, func(t *testing.T) {
			for _, entries := range [][]*ARPEntry{{tc.right, tc.wrong}, {tc.wrong, tc.right}} {
				require.Equal(t, []*ARPEntry{tc.right}, oneForEachAddress(entries))
			}
		})
	}
}
