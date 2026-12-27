package enumerate

import (
	"net/netip"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// The system goes on calling a device reachable that was heard before the link changed.
func TestAnIPv6NeighbourOfTheNetworkBeforeDoesNotCount(t *testing.T) {
	// One is on the link, the other has an address elsewhere, whose silence says something
	// once it was asked.
	const beforeMAC, routedMAC, newMAC = "02:00:00:00:00:1A", "02:00:00:00:00:1B", "02:00:00:00:00:1C"
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		l.add("fe80::1", beforeMAC, neighReachable)
		l.add("2001:db8:1::2", routedMAC, neighReachable)
		scanner := l.scanner()
		heard := func(s ndpSweep) []string {
			var macs []string
			for _, n := range s.neighbors {
				if !n.LastSeen.IsZero() {
					macs = append(macs, n.MAC)
				}
			}
			return macs
		}
		sweep := func() ndpSweep { return scanner.sweep(t.Context(), "test0", nil) }
		require.ElementsMatch(t, []string{beforeMAC, routedMAC}, heard(sweep()))

		scanner.leftOvers.doubt()
		scanner.noteLeftOvers("test0")
		l.add("fe80::3", newMAC, neighReachable)
		got := sweep()
		require.Equal(t, []string{newMAC}, heard(got), "it was not there before")
		require.ElementsMatch(t, []string{beforeMAC, routedMAC}, got.notAsked, "so nobody is taken for gone")

		// The state runs out, and the system asks again.
		l.askedAt, l.there["fe80::1"] = map[string]time.Time{}, true
		l.table["fe80::1"].State = neighStale
		require.ElementsMatch(t, []string{beforeMAC, newMAC}, heard(sweep()), "it answered since")
		require.ElementsMatch(t, []string{beforeMAC, newMAC}, heard(sweep()))

		time.Sleep(leftOverTime)
		require.ElementsMatch(t, []string{beforeMAC, routedMAC, newMAC}, heard(sweep()),
			"no system keeps the state for so long")
	})
}

func TestAChangeOfTheNetworkDoubtsIPv6NeighboursToo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := newMovingComputer(t)
		entry := ndpEntry{netip.MustParseAddr("fe80::1"), normalizeMac(oldDevice)}
		m.ndpScanner.read = func(string) ([]NDPNeighbor, error) {
			return []NDPNeighbor{{IPv6: "fe80::1", MAC: oldDevice, State: neighReachable}}, nil
		}
		require.False(t, m.ndpScanner.leftOvers.has(entry))
		m.StartOver()
		require.True(t, m.ndpScanner.leftOvers.has(entry))
		require.False(t, m.ndpScanner.leftOvers.has(ndpEntry{entry.addr, normalizeMac(newDevice)}))
		time.Sleep(leftOverTime)
		require.False(t, m.ndpScanner.leftOvers.has(entry))
	})
}
