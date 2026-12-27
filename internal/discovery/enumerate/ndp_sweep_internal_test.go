package enumerate

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"runtime"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

var errNoTable = errors.New("no table")

// link is a system's IPv6 neighbour table and the devices behind it. It behaves as macOS
// and Linux were measured to: 5 s after a datagram the system asks an idle neighbour, and
// 4 s later it gives up.
type link struct {
	table   map[string]*NDPNeighbor
	there   map[string]bool // addresses that answer
	askedAt map[string]time.Time
	fails   map[string]bool   // addresses to which no datagram can be sent
	away    map[string]bool   // addresses for which the system asks the gateway
	broken  time.Time         // from when on the table cannot be read
	changed time.Time         // when the table changes on its own
	change  func()            // how it does
	down    time.Time         // from when on the link is down
	macs    map[string]string // of the devices at addresses that the table does not list
	answers []netip.Addr      // to the question to all
	macOS   bool              // tells the sender, and does not list, that nobody is there
}

func newLink(addresses ...string) *link {
	l := &link{
		table: map[string]*NDPNeighbor{}, there: map[string]bool{}, askedAt: map[string]time.Time{},
		fails: map[string]bool{}, away: map[string]bool{}, macs: map[string]string{},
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

// settle moves the state of an entry on by the time since it was asked.
func (l *link) settle(address string, n *NDPNeighbor) {
	at, asked := l.askedAt[address]
	switch waited := time.Since(at); {
	case !asked || n.State == neighReachable || n.State == neighPermanent:
	case n.State == "INCOMPLETE" && n.MAC != "":
		n.State = neighReachable
	case n.State == "INCOMPLETE" && waited >= 3*time.Second:
		n.State = neighFailed
	case n.State == "INCOMPLETE" || n.MAC == "":
	case waited < 5*time.Second:
		n.State = neighDelay
	case l.there[address]:
		n.State = neighReachable
	case waited < 9*time.Second:
		n.State = neighProbe
	default:
		n.State = neighFailed
	}
}

func (l *link) ask(_ string, addr netip.Addr) (ndpQuestion, error) {
	if l.fails[addr.String()] {
		return ndpQuestion{}, errors.New("no route")
	}
	at := time.Now()
	if !l.away[addr.String()] {
		l.askedAt[addr.String()] = at
		if n := l.table[addr.String()]; n == nil || n.State == neighFailed {
			l.add(addr.String(), l.macs[addr.String()], "INCOMPLETE")
		}
	}
	return ndpQuestion{gaveUp: func() bool {
		n := l.table[addr.String()]
		return l.macOS && n != nil && n.State == neighFailed
	}, end: func() {}}, nil
}

func (l *link) scanner() *NDPScanner {
	return &NDPScanner{
		pace: ndpPace,
		everybody: func(context.Context, string, []netip.Prefix) ([]netip.Addr, error) {
			if l.answers == nil {
				return nil, errors.New("not permitted")
			}
			return l.answers, nil
		},
		prefixes: func(string) []netip.Prefix {
			if !l.down.IsZero() && !time.Now().Before(l.down) {
				return nil
			}
			return []netip.Prefix{netip.MustParsePrefix("fe80::ff/64"), netip.MustParsePrefix("2001:db8::ff/64")}
		},
		ask: l.ask,
		read: func(string) ([]NDPNeighbor, error) {
			if !l.broken.IsZero() && !time.Now().Before(l.broken) {
				return nil, errNoTable
			}
			if l.change != nil && !time.Now().Before(l.changed) {
				change := l.change
				l.change = nil
				change()
			}
			var table []NDPNeighbor
			for address, n := range l.table {
				l.settle(address, n)
				if n.MAC != "" || !l.macOS {
					table = append(table, *n)
				}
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

		s := l.scanner().sweep(t.Context(), "test0", nil)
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
		s := l.scanner().sweep(t.Context(), "test0", nil)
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
		"the gateway is asked":        {"2001:db8::1", func(l *link) { l.away["2001:db8::1"] = true }, time.Hour},
		"the time runs out":           {"fe80::1", func(*link) {}, 6 * time.Second},
		"one of two cannot be asked": {"fe80::1", func(l *link) {
			l.add("2001:db8::2", mac, neighStale)
			l.away["2001:db8::2"] = true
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
				l := newLink(tc.address, "fe80::1:c")
				l.table["fe80::1:c"].State = neighReachable
				l.there["fe80::1:c"] = true
				tc.change(l)
				ctx, cancel := context.WithTimeout(t.Context(), tc.time)
				defer cancel()
				s := l.scanner().sweep(ctx, "test0", nil)
				require.Equal(t, []string{"fe80::1:c"}, heardAddresses(s))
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
		s := l.scanner().sweep(t.Context(), "test0", nil)
		require.Equal(t, []string{"2001:db8:2::1"}, heardAddresses(s))
		require.Len(t, l.askedAt, 2)
	})
}

// macOS does not list an address on which it gave up, and Linux not for long.
func TestAnAddressThatDisappearsAfterTheQuestionHasGone(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows lists it")
	}
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1")
		l.add("fe80::c", otherMAC, neighReachable)
		l.changeIn(8500*time.Millisecond, func() { delete(l.table, "fe80::1") })
		s := l.scanner().sweep(t.Context(), "test0", nil)
		require.Equal(t, []string{"fe80::c"}, heardAddresses(s))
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
				s := l.scanner().sweep(t.Context(), "test0", nil)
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
	require.Equal(t, []string{"test0"}, swept)
	require.NoError(t, m.SetInterface(loopback.Name))
	swept = nil // what is there at the change
	require.NoError(t, m.Scan(t.Context()))
	require.Equal(t, []string{loopback.Name}, swept)
}

func TestATableThatCannotBeReadIsAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1")
		l.broken = time.Now()
		require.ErrorIs(t, l.scanner().sweep(t.Context(), "test0", nil).err, errNoTable)

		l.broken = time.Now().Add(3 * time.Second)
		require.ErrorIs(t, l.scanner().sweep(t.Context(), "test0", nil).err, errNoTable)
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
			s := ns.sweep(t.Context(), "test0", nil)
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
	question, err := sendEmpty(loopback.Name, netip.IPv6Loopback(), port)
	require.NoError(t, err)
	defer question.Close()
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

const goneMAC, phoneMAC, otherMAC = "02:00:00:00:00:0A", "02:00:00:00:00:0B", "02:00:00:00:00:0C"

func (l *link) remembers(addresses ...discovery.IPv6Address) func(context.Context) ([]discovery.IPv6Address, error) {
	return func(context.Context) ([]discovery.IPv6Address, error) { return addresses, nil }
}

func TestStoredAddressesAreAsked(t *testing.T) {
	gone, phone := discovery.IPv6Address{
		MAC:     goneMAC,
		Address: "fe80::a",
	}, discovery.IPv6Address{
		MAC:     phoneMAC,
		Address: "fe80::b",
	}
	oldPrefix := func(mac string) discovery.IPv6Address {
		return discovery.IPv6Address{MAC: mac, Address: "2001:db8:9::a"}
	}
	for name, tc := range map[string]struct {
		stored   []discovery.IPv6Address
		change   func(*link)
		heard    []string
		notAsked []string
	}{
		"one is there": {[]discovery.IPv6Address{gone, phone}, func(*link) {}, []string{phoneMAC}, nil},
		"only its answer to all tells": {nil, func(l *link) {
			l.answers = []netip.Addr{netip.MustParseAddr("fe80::b"), netip.MustParseAddr("fe80::ff")}
		}, []string{phoneMAC}, nil},
		"one that answered to all goes": {nil, func(l *link) {
			l.answers = []netip.Addr{netip.MustParseAddr("fe80::a")}
			l.add("fe80::c", otherMAC, neighReachable)
		}, []string{otherMAC}, nil},
		"nobody at all is heard": {[]discovery.IPv6Address{gone}, func(*link) {}, nil, []string{goneMAC}},
		"nobody but an entry made by hand": {[]discovery.IPv6Address{gone}, func(l *link) {
			l.add("fe80::c", otherMAC, neighPermanent)
		}, []string{otherMAC}, []string{goneMAC}},
		"the system gave up on it before": {[]discovery.IPv6Address{phone}, func(l *link) {
			l.add("fe80::b", "", neighFailed)
		}, []string{phoneMAC}, nil},
		"macOS does not list who is not there": {[]discovery.IPv6Address{gone, phone}, func(l *link) {
			l.macOS = true
		}, []string{phoneMAC}, nil},
		"another device has the address now": {[]discovery.IPv6Address{gone}, func(l *link) {
			l.macs["fe80::a"] = phoneMAC
		}, []string{phoneMAC}, nil},
		"it is listed already, at another device": {[]discovery.IPv6Address{gone}, func(l *link) {
			l.add("fe80::a", phoneMAC, neighReachable)
		}, []string{phoneMAC}, nil},
		"it cannot be asked": {[]discovery.IPv6Address{gone}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.add("fe80::a", "", neighFailed)
			l.fails["fe80::a"] = true
		}, []string{otherMAC}, []string{goneMAC}},
		"nothing shows that the system asked": {[]discovery.IPv6Address{gone}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.away["fe80::a"] = true
		}, []string{otherMAC}, []string{goneMAC}},
		"the system had given up before the question": {[]discovery.IPv6Address{gone}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.add("fe80::a", "", neighFailed)
			l.away["fe80::a"] = true
		}, []string{otherMAC}, []string{goneMAC}},
		"another address of today's range cannot be asked": {[]discovery.IPv6Address{
			gone, {MAC: goneMAC, Address: "2001:db8::a"},
		}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.fails["2001:db8::a"] = true
		}, []string{otherMAC}, []string{goneMAC}},
		"it left an address of today's range": {[]discovery.IPv6Address{
			gone, {MAC: goneMAC, Address: "2001:db8::a"},
		}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
		}, []string{otherMAC}, nil},
		"it is at its other link-local address": {[]discovery.IPv6Address{
			gone, {MAC: goneMAC, Address: "fe80::a2"},
		}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.macs["fe80::a2"] = goneMAC
		}, []string{otherMAC, goneMAC}, nil},
		"its other link-local address cannot be asked": {[]discovery.IPv6Address{
			gone, {MAC: goneMAC, Address: "fe80::a2"},
		}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.fails["fe80::a2"] = true
		}, []string{otherMAC}, []string{goneMAC}},
		"another device has one of its link-local addresses": {[]discovery.IPv6Address{
			{MAC: goneMAC, Address: "fe80::a1"}, gone, {MAC: goneMAC, Address: "fe80::a2"},
		}, func(l *link) {
			l.macs["fe80::a"] = phoneMAC
		}, []string{phoneMAC}, nil},
		"another device claims the address and is silent": {[]discovery.IPv6Address{gone, phone}, func(l *link) {
			l.add("fe80::a", phoneMAC, neighStale)
		}, []string{phoneMAC}, []string{goneMAC}},
		"somebody claims it with a MAC address of zeros": {[]discovery.IPv6Address{gone, phone}, func(l *link) {
			l.add("fe80::a", "", neighStale)
			l.changeIn(9*time.Second, func() { l.add("fe80::a", "", neighFailed) })
		}, []string{phoneMAC}, []string{goneMAC}},
		"Windows says PROBE while it finds nobody": {[]discovery.IPv6Address{gone, phone}, func(l *link) {
			l.changeIn(time.Second, func() {
				l.add("fe80::a", "", neighProbe)
				l.changeIn(2*time.Second, func() { l.add("fe80::a", "", neighFailed) })
			})
		}, []string{phoneMAC}, nil},
		"the system was asking already": {[]discovery.IPv6Address{gone, phone}, func(l *link) {
			l.add("fe80::a", "", neighProbe)
			l.changeIn(3*time.Second, func() { l.add("fe80::a", "", neighFailed) })
		}, []string{phoneMAC}, []string{goneMAC}},
		"another device claims it during the scan": {[]discovery.IPv6Address{gone, phone}, func(l *link) {
			l.changeIn(time.Second, func() { l.add("fe80::a", phoneMAC, neighStale) })
		}, []string{phoneMAC}, []string{goneMAC}},
		"the system gave up on one that answered to all": {[]discovery.IPv6Address{gone, phone}, func(l *link) {
			l.answers = []netip.Addr{netip.MustParseAddr("fe80::a")}
		}, []string{phoneMAC}, []string{goneMAC}},
		"another device has one of its addresses by hand": {[]discovery.IPv6Address{
			gone, {MAC: goneMAC, Address: "fe80::a2"},
		}, func(l *link) {
			l.add("fe80::a", phoneMAC, neighPermanent)
			l.add("fe80::c", otherMAC, neighReachable)
		}, []string{phoneMAC, otherMAC}, nil},
		"an entry made by hand answers to all": {[]discovery.IPv6Address{gone}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.add("fe80::d", phoneMAC, neighPermanent)
			l.answers = []netip.Addr{netip.MustParseAddr("fe80::d")}
		}, []string{otherMAC, phoneMAC}, nil},
		"it left a range that is not here any more": {[]discovery.IPv6Address{gone, oldPrefix(goneMAC)}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.fails["2001:db8:9::a"] = true
		}, []string{otherMAC}, nil},
		"the gateway is asked for the old range": {[]discovery.IPv6Address{gone, oldPrefix(goneMAC)}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.away["2001:db8:9::a"] = true
		}, []string{otherMAC}, nil},
		"the link goes down": {[]discovery.IPv6Address{gone, oldPrefix(phoneMAC)}, func(l *link) {
			l.add("fe80::c", otherMAC, neighReachable)
			l.down = time.Now().Add(1500 * time.Millisecond)
		}, []string{otherMAC}, []string{goneMAC, phoneMAC}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newLink()
				l.macs["fe80::b"] = phoneMAC
				tc.change(l)
				s := l.scanner().sweep(t.Context(), "test0", l.remembers(tc.stored...))
				require.NoError(t, s.err)
				var heard []string
				for _, n := range s.neighbors {
					if !n.LastSeen.IsZero() {
						heard = append(heard, n.MAC)
					}
				}
				require.ElementsMatch(t, tc.heard, heard)
				require.ElementsMatch(t, tc.notAsked, s.notAsked)
				var silent []string
				elsewhere := slices.ContainsFunc(s.neighbors, func(n NDPNeighbor) bool {
					return n.IPv6 == gone.Address && n.MAC != goneMAC && !n.LastSeen.IsZero()
				})
				if slices.Contains(tc.stored, gone) && !elsewhere &&
					!slices.Contains(slices.Concat(tc.heard, tc.notAsked), goneMAC) {
					silent = []string{goneMAC}
				}
				require.Equal(t, silent, s.linkLocalGone)
			})
		})
	}
}

// A claim and the silence after it say nothing in the scan that sees them. The next one asks
// everybody again, as the system lists the address at nobody any more.
func TestAClaimInOneScanAndTheNext(t *testing.T) {
	stored := []discovery.IPv6Address{{MAC: goneMAC, Address: "fe80::a"}, {MAC: phoneMAC, Address: "fe80::b"}}
	claim := func(l *link) {
		l.add("fe80::a", phoneMAC, neighStale)
		delete(l.askedAt, "fe80::a")
	}
	for name, tc := range map[string]struct {
		between               func(*link)
		heard, notAsked, gone []string
	}{
		"the device is there": {func(l *link) { l.macs["fe80::a"] = goneMAC }, []string{phoneMAC, goneMAC}, nil, nil},
		"it has gone":         {func(*link) {}, []string{phoneMAC}, nil, []string{goneMAC}},
		"claimed again":       {claim, []string{phoneMAC}, []string{goneMAC}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newLink()
				l.macs["fe80::b"] = phoneMAC
				claim(l)
				ns := l.scanner()
				first := ns.sweep(t.Context(), "test0", l.remembers(stored...))
				require.Equal(t, []string{goneMAC}, first.notAsked)
				require.Empty(t, first.linkLocalGone)

				tc.between(l)
				second := ns.sweep(t.Context(), "test0", l.remembers(stored...))
				require.NoError(t, second.err)
				var heard []string
				for _, n := range second.neighbors {
					if !n.LastSeen.IsZero() {
						heard = append(heard, n.MAC)
					}
				}
				require.ElementsMatch(t, tc.heard, heard)
				require.Equal(t, tc.notAsked, second.notAsked)
				require.Equal(t, tc.gone, second.linkLocalGone)
			})
		})
	}
}

// The system asked the device that claimed the address, so the stored one has its turn yet.
func TestAClaimedAddressKeepsItsTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		l.add("fe80::c", otherMAC, neighReachable)
		l.add("2001:db8::a", phoneMAC, neighStale)
		claimed := discovery.IPv6Address{MAC: goneMAC, Address: "2001:db8::a"}
		free := discovery.IPv6Address{MAC: goneMAC, Address: "2001:db8::a2"}
		s := l.scanner().sweep(t.Context(), "test0", l.remembers(claimed, free))
		require.NoError(t, s.err)
		require.Equal(t, []string{goneMAC}, s.notAsked)
		require.Equal(t, []discovery.IPv6Address{free}, s.asked)

		again := l.scanner().sweep(t.Context(), "test0", l.remembers(claimed, free))
		require.Empty(t, again.notAsked, "the system lists it at nobody any more")
	})
}

// Without its link-local address nobody can tell whether a device left the others.
func TestADeviceWithoutALinkLocalAddress(t *testing.T) {
	inRange, oldRange := "2001:db8::a", "2001:db8:9::a"
	for name, tc := range map[string]struct {
		address  string
		change   func(*link)
		notAsked []string
	}{
		"nobody is at the address": {inRange, func(*link) {}, nil},
		"it cannot be asked":       {inRange, func(l *link) { l.fails[inRange] = true }, []string{goneMAC}},
		"the gateway is asked":     {oldRange, func(l *link) { l.away[oldRange] = true }, nil},
		"it is there":              {inRange, func(l *link) { l.macs[inRange] = goneMAC }, nil},
		"the address is ours now":  {"fe80::ff", func(*link) {}, nil},
		"the link goes down": {inRange, func(l *link) {
			l.down = time.Now().Add(1500 * time.Millisecond)
		}, []string{goneMAC}},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				l := newLink()
				l.add("fe80::c", otherMAC, neighReachable)
				tc.change(l)
				stored := discovery.IPv6Address{MAC: goneMAC, Address: tc.address}
				s := l.scanner().sweep(t.Context(), "test0", l.remembers(stored))
				require.NoError(t, s.err)
				require.Equal(t, tc.notAsked, s.notAsked)
				require.Empty(t, s.linkLocalGone)
				require.Equal(t, []discovery.IPv6Address{stored}, s.asked, "others have their turn now")
			})
		})
	}
}

// Seed offers other addresses of a device at each sweep, so it looks as if it had never
// been asked. It must not take the turn of the others.
func TestADeviceWithManyAddressesLeavesTheOthersTheirTurn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		l.add("fe80::c", otherMAC, neighReachable)
		ns, asked, round := l.scanner(), map[string]bool{}, 0
		for range 6 {
			round++
			var stored []discovery.IPv6Address
			for i := range 400 {
				mac := fmt.Sprintf("02:00:00:00:%02X:%02X", i/256, i%256)
				for n := range 4 {
					address := fmt.Sprintf("2001:db8::%x:%x:%x", round, n+1, i+1)
					stored = append(stored, discovery.IPv6Address{MAC: mac, Address: address})
				}
				stored = append(stored, discovery.IPv6Address{
					MAC: fmt.Sprintf("02:00:00:01:%02X:%02X", i/256, i%256), Address: fmt.Sprintf("fe80::1:%x", i+1),
				})
			}
			s := ns.sweep(t.Context(), "test0", l.remembers(stored...))
			require.Len(t, s.asked, ndpAskMax, "an address that was cut off keeps its turn")
			for _, a := range s.asked {
				asked[a.MAC] = true
			}
		}
		require.Len(t, asked, 800)
	})
}

// The device's other address may be on the link although none of our ranges has it, and
// is not asked in this sweep.
func TestADeviceThatIsCutOffWasNotAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		other := discovery.IPv6Address{MAC: goneMAC, Address: "2001:db8:9::a"}
		l := newLink()
		l.add("fe80::c", otherMAC, neighReachable)
		stored := []discovery.IPv6Address{{MAC: goneMAC, Address: "fe80::1:ffff"}, other}
		for i := range ndpAskMax - 1 {
			stored = append(stored, discovery.IPv6Address{
				MAC: fmt.Sprintf("02:00:00:01:%02X:%02X", i/256, i%256), Address: fmt.Sprintf("fe80::1:%x", i+1),
			})
		}
		ns := l.scanner()
		ns.prefixes = func(string) []netip.Prefix {
			return []netip.Prefix{netip.MustParsePrefix("fe80::ff/64"), netip.MustParsePrefix("2001:db8::ff/128")}
		}
		ns.turns.took(netip.MustParseAddr(other.Address))
		ns.deviceTurns.took(goneMAC) // so it comes last now
		s := ns.sweep(t.Context(), "test0", l.remembers(stored...))
		require.Len(t, s.asked, ndpAskMax)
		require.NotContains(t, s.asked, other)
		require.Equal(t, []string{goneMAC}, s.notAsked)
	})
}

// The kernel gives up on everybody when the link goes down, and the sweep can end before
// it looks at the link.
func TestTheLinkGoesDownAsTheSystemGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1")
		l.add("fe80::c", otherMAC, neighReachable)
		ns := l.scanner()
		read := ns.read
		ns.read = func(iface string) ([]NDPNeighbor, error) {
			table, err := read(iface)
			if l.table["fe80::1"].State == neighFailed {
				l.down = time.Now()
			}
			return table, err
		}
		s := ns.sweep(t.Context(), "test0", nil)
		require.False(t, l.down.IsZero())
		require.Equal(t, []string{"02:00:00:00:00:00"}, s.notAsked)
	})
}

// What the system tells about an address is no answer to a question that it refused.
func TestAnotherProgramAsks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1", "fe80::2")
		l.add("fe80::c", otherMAC, neighReachable)
		l.fails["fe80::1"] = true
		l.changeIn(2*time.Second, func() { l.table["fe80::1"].State = neighFailed })
		s := l.scanner().sweep(t.Context(), "test0", nil)
		require.Equal(t, []string{"02:00:00:00:00:00"}, s.notAsked)
	})
}

// The system gave up on one of its addresses, and the time ran out for the other.
func TestTheTimeRunsOutForADevicesLastAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink("fe80::1")
		l.add("fe80::c", otherMAC, neighReachable)
		l.away["2001:db8:9::a"] = true
		ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
		defer cancel()
		s := l.scanner().sweep(ctx, "test0", l.remembers(
			discovery.IPv6Address{MAC: goneMAC, Address: "fe80::a"},
			discovery.IPv6Address{MAC: goneMAC, Address: "2001:db8:9::a"},
		))
		require.ElementsMatch(t, []string{goneMAC, "02:00:00:00:00:00"}, s.notAsked)
	})
}

func TestNobodysSilenceCountsIfOneThatAnsweredWasNotAsked(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		for i := range ndpAskMax + 1 {
			l.answers = append(l.answers, netip.MustParseAddr(fmt.Sprintf("fe80::1:%x", i)))
			l.macs[l.answers[i].String()] = fmt.Sprintf("02:00:00:01:%02X:%02X", i/256, i%256)
		}
		ns, stored := l.scanner(), map[string]discovery.IPv6Address{}
		scan := func() ndpSweep {
			clear(l.table) // the system does not keep them either
			clear(l.askedAt)
			s := ns.sweep(t.Context(), "test0", l.remembers(slices.Collect(maps.Values(stored))...))
			for _, n := range s.neighbors {
				stored[n.MAC] = discovery.IPv6Address{MAC: n.MAC, Address: n.IPv6}
			}
			return s
		}
		s := scan()
		require.ErrorIs(t, s.err, errNotAllKnown)
		require.Len(t, heardAddresses(s), ndpAskMax)
		s = scan()
		require.NoError(t, s.err)
		require.Len(t, stored, ndpAskMax+1, "the last one had its turn")
		require.Len(t, s.notAsked, 1, "the others can count from now on")
	})
}

// macOS hides its table from a program without the Local Network permission, and the
// question to all is answered even so.
func TestNobodysSilenceCountsIfTheTableIsHidden(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		l.answers = []netip.Addr{netip.MustParseAddr("fe80::b")}
		ns := l.scanner()
		ns.read = func(string) ([]NDPNeighbor, error) { return nil, nil }
		stored := l.remembers(discovery.IPv6Address{MAC: goneMAC, Address: "fe80::a"})
		require.ErrorIs(t, ns.sweep(t.Context(), "test0", stored).err, errNotAllKnown)
		l.answers = nil
		s := ns.sweep(t.Context(), "test0", stored)
		require.NoError(t, s.err)
		require.Equal(t, []string{goneMAC}, s.notAsked)
	})
}

func TestNobodysSilenceCountsIfTheStoredAddressesCannotBeRead(t *testing.T) {
	s := newLink().scanner().sweep(t.Context(), "test0", func(context.Context) ([]discovery.IPv6Address, error) {
		return nil, errNoTable
	})
	require.ErrorIs(t, s.err, errNoTable)
}

// Of more addresses than one sweep asks, every device has all of its own asked in one.
func TestTheAddressesOfADeviceAreAskedInOneSweep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		l.add("fe80::c", "02:00:00:01:00:0C", neighReachable)
		var stored []discovery.IPv6Address
		for i := range 700 {
			mac := fmt.Sprintf("02:00:00:00:%02X:%02X", i/256, i%256)
			for n := range 3 {
				stored = append(stored, discovery.IPv6Address{MAC: mac, Address: fmt.Sprintf("fe80::%x:%x", n+1, i+1)})
			}
		}
		ns, silent := l.scanner(), map[string]bool{}
		for range 4 {
			s := ns.sweep(t.Context(), "test0", l.remembers(stored...))
			for _, a := range stored {
				if !slices.Contains(s.notAsked, a.MAC) {
					silent[a.MAC] = true
				}
			}
		}
		require.Len(t, silent, 700)
	})
}
