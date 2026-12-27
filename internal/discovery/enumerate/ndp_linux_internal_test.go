//go:build linux

package enumerate

import (
	"context"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// TestIPv6NeighboursOnLinux runs in a network namespace of its own, with a second one as
// the other computer: scripts/test-ipv6-neighbours.sh. It compares the reader with
// "ip -6 neigh", and takes the other computer away.
func TestIPv6NeighboursOnLinux(t *testing.T) {
	if os.Getenv("SEED_NETNS") == "" {
		t.Skip("run scripts/test-ipv6-neighbours.sh")
	}
	const (
		first, second = "2001:db8::2", "2001:db8::3" // of the other computer
		quiet, byHand = "2001:db8::9", "2001:db8::7" // nobody has these
		quietMAC      = "02:00:00:00:00:09"
	)
	ip := func(args string) string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "ip", strings.Fields(args)...).CombinedOutput()
		require.NoError(t, err, "ip %s: %s", args, out)
		return string(out)
	}
	ip("netns add other")
	defer ip("netns del other")
	ip("link add seed0 type veth peer name other0 netns other")
	ip("link set seed0 up")
	ip("addr add 2001:db8::1/64 dev seed0 nodad")
	ip("-n other link set other0 address 02:00:00:00:00:02 up")
	// Somebody has to answer, or nobody's silence counts.
	const third = "fe80::ff:fe00:3"
	ip("-n other link add other1 link other0 address 02:00:00:00:00:03 type macvlan mode bridge")
	ip("-n other link set other1 up")
	ip("-n other addr add " + first + "/64 dev other0 nodad")
	ip("-n other addr add " + second + "/64 dev other0 nodad")

	// As with DHCPv6: the range of the link is only in the routing table.
	ip("addr add 2001:db8:2::1/128 dev seed0 nodad")
	ip("-6 route add 2001:db8:2::/64 dev seed0")

	ns := NewNDPScanner()
	idle := func() {
		for _, address := range []string{first, second} {
			ip("-6 neigh replace " + address + " lladdr 02:00:00:00:00:02 dev seed0 nud stale")
		}
		// A device's link-local address is the one it cannot leave.
		ip("-6 neigh replace fe80::ff:fe00:2 lladdr 02:00:00:00:00:02 dev seed0 nud stale")
		ip("-6 neigh replace fe80::9 lladdr " + quietMAC + " dev seed0 nud stale")
		ip("-6 neigh replace " + quiet + " lladdr " + quietMAC + " dev seed0 nud stale")
		ip("-6 neigh replace 2001:db8:2::9 lladdr " + quietMAC + " dev seed0 nud stale")
		ip("-6 neigh replace " + byHand + " lladdr 02:00:00:00:00:07 dev seed0 nud permanent")
	}
	sameAsIP := func() {
		t.Helper()
		got, want := map[string]string{}, map[string]string{}
		table, err := ns.read("seed0")
		require.NoError(t, err)
		for _, n := range table {
			addr := netip.MustParseAddr(n.IPv6)
			if !addr.IsMulticast() && !addr.IsLinkLocalUnicast() {
				got[n.IPv6] = n.State
			}
		}
		for line := range strings.Lines(ip("-6 neigh show dev seed0")) {
			fields := strings.Fields(line)
			if !strings.HasPrefix(fields[0], "fe80:") {
				want[fields[0]] = fields[len(fields)-1]
			}
		}
		require.Equal(t, want, got)
	}

	idle()
	sameAsIP()
	table, err := ns.read("seed0")
	require.NoError(t, err)
	require.NotEmpty(t, table)
	s := ns.sweep(t.Context(), "seed0", nil)
	require.NoError(t, s.err)
	require.Subset(t, heardAddresses(s), []string{first, second, byHand})
	require.NotContains(t, heardAddresses(s), quiet)
	require.Empty(t, s.notAsked)
	sameAsIP()

	// After a restart nobody is listed, and the other computer never sends anything.
	remembered := func(context.Context) ([]discovery.IPv6Address, error) {
		return []discovery.IPv6Address{{MAC: "02:00:00:00:00:02", Address: "fe80::ff:fe00:2"}}, nil
	}
	quietly := NewNDPScanner()
	quietly.everybody = func(context.Context, string, []netip.Prefix) ([]netip.Addr, error) { return nil, nil }
	ip("-6 neigh flush dev seed0")
	s = quietly.sweep(t.Context(), "seed0", nil)
	require.NoError(t, s.err)
	require.NotContains(t, heardAddresses(s), "fe80::ff:fe00:2")
	s = quietly.sweep(t.Context(), "seed0", remembered)
	require.NoError(t, s.err)
	require.Contains(t, heardAddresses(s), "fe80::ff:fe00:2")

	// Nor does Seed have to know it: it answers the question to all.
	ip("-6 neigh flush dev seed0")
	s = ns.sweep(t.Context(), "seed0", nil)
	require.NoError(t, s.err)
	require.Contains(t, heardAddresses(s), "fe80::ff:fe00:2")

	ip("-n other addr flush dev other0")
	for _, listed := range []bool{false, true} { // the second time as FAILED
		if !listed {
			ip("-6 neigh flush dev seed0")
		}
		s = ns.sweep(t.Context(), "seed0", remembered)
		require.NoError(t, s.err)
		require.NotContains(t, heardAddresses(s), "fe80::ff:fe00:2")
		require.Contains(t, heardAddresses(s), third)
		require.Empty(t, s.notAsked, "nobody is there")
	}
	ip("-6 neigh flush dev seed0")
	idle()
	s = ns.sweep(t.Context(), "seed0", nil)
	require.NoError(t, s.err)
	require.ElementsMatch(t, []string{byHand, third}, heardAddresses(s), "the other computer has gone")
	require.Empty(t, s.notAsked, "so its silence counts")
	sameAsIP()

	// Whom the kernel forgets with the link says nothing about the devices.
	idle()
	time.AfterFunc(
		2*time.Second,
		func() { _ = exec.CommandContext(t.Context(), "ip", "link", "set", "seed0", "down").Run() },
	)
	s = ns.sweep(t.Context(), "seed0", nil)
	require.NoError(t, s.err)
	require.Contains(t, s.notAsked, quietMAC)
}
