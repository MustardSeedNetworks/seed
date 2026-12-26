package enumerate

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

var errNoTable = errors.New("no table")

// link is a system's IPv6 neighbour table and the devices behind it. It behaves as macOS
// and Linux were measured to: 5 s after a datagram the system asks an idle neighbour, and
// 4 s later it gives up.
type link struct {
	table   map[string]*NDPNeighbor
	there   map[string]bool // addresses that answer
	askedAt map[string]time.Time
	fails   map[string]bool // addresses to which no datagram can be sent
	away    map[string]bool // addresses for which the system asks the gateway
	broken  time.Time       // from when on the table cannot be read
	changed time.Time       // when the table changes on its own
	change  func()          // how it does
	down    time.Time       // from when on the link is down
}

func newLink(addresses ...string) *link {
	l := &link{
		table: map[string]*NDPNeighbor{}, there: map[string]bool{}, askedAt: map[string]time.Time{},
		fails: map[string]bool{}, away: map[string]bool{},
	}
	for i, address := range addresses {
		l.add(address, fmt.Sprintf("02:00:00:00:%02x:%02x", i/256, i%256), neighStale)
	}
	return l
}

func (l *link) add(address, mac, state string) {
	l.table[address] = &NDPNeighbor{IPv6: address, MAC: mac, State: state}
}

func (l *link) changeIn(after time.Duration, change func()) {
	l.changed, l.change = time.Now().Add(after), change
}

func (l *link) scanner() *NDPScanner {
	return &NDPScanner{
		pace: ndpPace,
		prefixes: func(string) []netip.Prefix {
			if !l.down.IsZero() && !time.Now().Before(l.down) {
				return nil
			}
			return []netip.Prefix{netip.MustParsePrefix("fe80::ff/64"), netip.MustParsePrefix("2001:db8::ff/64")}
		},
		ask: func(_ string, addr netip.Addr) error {
			if l.fails[addr.String()] {
				return errors.New("no route")
			}
			if !l.away[addr.String()] {
				l.askedAt[addr.String()] = time.Now()
			}
			return nil
		},
		read: func(string) ([]NDPNeighbor, error) {
			if !l.broken.IsZero() && !time.Now().Before(l.broken) {
				return nil, errNoTable
			}
			if l.change != nil && !time.Now().Before(l.changed) {
				l.change()
				l.change = nil
			}
			var table []NDPNeighbor
			for address, n := range l.table {
				at, asked := l.askedAt[address]
				switch waited := time.Since(at); {
				case !asked:
				case waited < 5*time.Second:
					n.State = neighDelay
				case l.there[address]:
					n.State = neighReachable
				case waited < 9*time.Second:
					n.State = neighProbe
				default:
					n.State = neighFailed
				}
				table = append(table, *n)
			}
			return table, nil
		},
	}
}

func heardAddresses(s ndpSweep) []string {
	var heard []string
	for _, n := range s.neighbors {
		if !n.LastSeen.IsZero() {
			heard = append(heard, n.IPv6)
		}
	}
	return heard
}

func TestASweepAsksTheIdleIPv6Neighbours(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1", "fe80::2")
		l.there["fe80::1"] = true
		l.add("fe80::3", "02:00:00:00:00:C3", neighReachable)
		l.add("fe80::4", "02:00:00:00:00:C4", neighPermanent)
		l.add("fe80::5", "", "INCOMPLETE")
		l.add("fe80::ff", "02:00:00:00:00:C5", neighStale) // ourselves
		l.add("ff02::1", "33:33:00:00:00:01", neighStale)

		s := l.scanner().sweep(t.Context(), "test0")
		require.NoError(t, s.err)
		require.ElementsMatch(t, []string{"fe80::1", "fe80::3", "fe80::4"}, heardAddresses(s))
		require.Len(t, s.neighbors, 3, "the one that has gone is not listed")
		require.Empty(t, s.notAsked, "its silence counts")
		require.Len(t, l.askedAt, 2)
	})
}

// A phone leaves its old privacy addresses behind.
func TestADeviceIsHeardAtAnyOfItsIPv6Addresses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		for i, there := range []bool{false, true, false} {
			address := fmt.Sprintf("2001:db8::%d", i+1)
			l.add(address, "02:00:00:00:00:c1", neighStale)
			l.there[address] = there
		}
		l.fails["2001:db8::3"] = true
		s := l.scanner().sweep(t.Context(), "test0")
		require.Equal(t, []string{"2001:db8::2"}, heardAddresses(s))
		require.Empty(t, s.notAsked)
	})
}

// Only the silence of a device that was asked at all its addresses says something.
func TestWhoCouldNotBeAskedOverIPv6(t *testing.T) {
	const mac = "02:00:00:00:00:00"
	for name, tc := range map[string]struct {
		address string
		change  func(*link)
		time    time.Duration
	}{
		"the datagram cannot be sent": {"fe80::1", func(l *link) { l.fails["fe80::1"] = true }, time.Hour},
		"not on this link any more":   {"2001:db8:1::1", func(l *link) { l.away["2001:db8:1::1"] = true }, time.Hour},
		"the time runs out":           {"fe80::1", func(*link) {}, 6 * time.Second},
		"one of two cannot be asked": {"fe80::1", func(l *link) {
			l.add("2001:db8:1::2", mac, neighStale)
			l.away["2001:db8:1::2"] = true
		}, time.Hour},
		"somebody empties the table": {"fe80::1", func(l *link) {
			l.changeIn(2500*time.Millisecond, func() { clear(l.table) })
		}, time.Hour},
		"the link goes down": {"fe80::1", func(l *link) {
			l.down = time.Now().Add(2500 * time.Millisecond)
		}, time.Hour},
		"the link goes down at the end": {"fe80::1", func(l *link) {
			l.down = time.Now().Add(9 * time.Second)
		}, time.Hour},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newLink(tc.address)
				tc.change(l)
				ctx, cancel := context.WithTimeout(t.Context(), tc.time)
				defer cancel()
				s := l.scanner().sweep(ctx, "test0")
				require.Empty(t, heardAddresses(s))
				require.Equal(t, []string{mac}, s.notAsked)
			})
		})
	}
}

// The range of an address from DHCPv6 is the address itself.
func TestAnAddressOutsideOurRangesIsAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink("2001:db8:2::1", "2001:db8:2::2")
		l.there["2001:db8:2::1"] = true
		s := l.scanner().sweep(t.Context(), "test0")
		require.Equal(t, []string{"2001:db8:2::1"}, heardAddresses(s))
		require.Empty(t, s.notAsked, "the silence of the other one counts")
	})
}

// macOS does not list an address on which it gave up, and Linux not for long.
func TestAnAddressThatDisappearsAfterTheQuestionHasGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows lists it")
	}
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1")
		l.changeIn(8500*time.Millisecond, func() { clear(l.table) })
		s := l.scanner().sweep(t.Context(), "test0")
		require.Empty(t, s.neighbors)
		require.Empty(t, s.notAsked)
	})
}

// An address goes on to another device during the sweep.
func TestTheDeviceThatHadTheAddressBefore(t *testing.T) {
	for state, notAsked := range map[string][]string{
		neighReachable: nil, // it was heard already
		neighStale:     {"02:00:00:00:00:0A"},
	} {
		t.Run(state, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newLink("fe80::2")
				l.add("fe80::1", "02:00:00:00:00:0A", state)
				l.there["fe80::1"] = true
				l.changeIn(2500*time.Millisecond, func() { l.add("fe80::1", "02:00:00:00:00:0B", neighReachable) })
				s := l.scanner().sweep(t.Context(), "test0")
				require.Equal(t, notAsked, s.notAsked)
				var heard []string
				for _, n := range s.neighbors {
					if !n.LastSeen.IsZero() {
						heard = append(heard, n.MAC)
					}
				}
				require.Contains(t, heard, "02:00:00:00:00:0B")
			})
		})
	}
}

// The interface can be changed in Settings.
func TestTheSweepIsOnTheInterfaceOfNow(t *testing.T) {
	loopback, err := net.InterfaceByIndex(1)
	require.NoError(t, err)
	m := newMovingComputer(t)
	var swept []string
	m.ndpScanner.read = func(iface string) ([]NDPNeighbor, error) {
		swept = append(swept, iface)
		return nil, nil
	}
	require.NoError(t, m.Scan(t.Context()))
	require.NoError(t, m.SetInterface(loopback.Name))
	require.NoError(t, m.Scan(t.Context()))
	require.Equal(t, []string{"test0", loopback.Name}, swept)
}

func TestATableThatCannotBeReadIsAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1")
		l.broken = time.Now()
		require.ErrorIs(t, l.scanner().sweep(t.Context(), "test0").err, errNoTable)

		l.broken = time.Now().Add(3 * time.Second)
		require.ErrorIs(t, l.scanner().sweep(t.Context(), "test0").err, errNoTable)
	})
}

// The time to settle counts from the last question, so the last ones are heard too.
func TestALargeTableIsAskedInTurns(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var addresses []string
		for i := range 2*ndpAskMax + 100 {
			addresses = append(addresses, fmt.Sprintf("2001:db8::1:%x", i+1))
		}
		l := newLink(addresses...)
		for _, address := range addresses {
			l.there[address] = true
		}
		ns, heard := l.scanner(), map[string]bool{}
		for range 3 {
			clear(l.askedAt)
			for _, n := range l.table {
				n.State = neighStale
			}
			s := ns.sweep(t.Context(), "test0")
			now := heardAddresses(s)
			require.Len(t, now, ndpAskMax)
			require.Len(t, s.notAsked, len(addresses)-ndpAskMax)
			for _, address := range now {
				heard[address] = true
			}
		}
		require.Len(t, heard, len(addresses))
	})
}

func TestAnEmptyDatagramIsSent(t *testing.T) {
	loopback, err := net.InterfaceByIndex(1)
	require.NoError(t, err)
	conn, err := net.ListenUDP("udp6", &net.UDPAddr{IP: net.IPv6loopback})
	if err != nil {
		t.Skipf("no IPv6 here: %v", err)
	}
	defer conn.Close()
	port := conn.LocalAddr().(*net.UDPAddr).AddrPort().Port()
	require.NoError(t, sendEmpty(loopback.Name, netip.IPv6Loopback(), port))
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	n, _, err := conn.ReadFromUDP(make([]byte, 9))
	require.NoError(t, err)
	require.Zero(t, n)
}

func TestOwnPrefixesAreIPv6(t *testing.T) {
	require.Empty(t, interfacePrefixes("no such interface"))
	loopback, err := net.InterfaceByIndex(1)
	require.NoError(t, err)
	prefixes := interfacePrefixes(loopback.Name)
	require.False(t, slices.ContainsFunc(prefixes, func(p netip.Prefix) bool { return p.Addr().Is4() }))
}
