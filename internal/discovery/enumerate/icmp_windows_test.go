package enumerate_test

import (
	"context"
	"net"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
)

// The system is guessed from the TTL, which a socket read from Go does not give here.
func TestAnAnswerSaysItsTTL(t *testing.T) {
	p, err := enumerate.NewICMPPinger(time.Second)
	require.NoError(t, err)
	defer func() { _ = p.Close() }()

	targets := []string{"127.0.0.1"}
	addrs, err := net.InterfaceAddrs()
	require.NoError(t, err)
	for _, addr := range addrs {
		if n, ok := addr.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
			targets = append(targets, n.IP.String())
		}
	}
	for _, target := range targets {
		res := p.Ping(t.Context(), target)
		require.NoError(t, res.Error, target)
		require.True(t, res.Reachable, target)
		require.Equal(t, ttlOfPing(t, target), res.TTL, target)
		t.Logf("%s: TTL %d, %v", target, res.TTL, res.RTT)
		require.Positive(t, res.RTT)
		require.Less(t, res.RTT, time.Second)
	}
}

// ttlOfPing is the TTL that Windows' own ping prints; the word is the same in every
// language.
func ttlOfPing(t *testing.T, target string) int {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "ping", "-n", "1", target).CombinedOutput()
	require.NoError(t, err, "%s", out)
	found := regexp.MustCompile(`TTL=(\d+)`).FindSubmatch(out)
	require.NotNil(t, found, "%s", out)
	ttl, err := strconv.Atoi(string(found[1]))
	require.NoError(t, err)
	return ttl
}

func TestSilenceHasNoTTL(t *testing.T) {
	p, err := enumerate.NewICMPPinger(500 * time.Millisecond)
	require.NoError(t, err)
	defer func() { _ = p.Close() }()

	res := p.Ping(t.Context(), "192.0.2.1")
	require.False(t, res.Reachable)
	require.Equal(t, -1, res.TTL)
	require.Equal(t, "Unknown", enumerate.TTLToOS(res.TTL))
}

func TestIPv6EchoesLeaveFromAnyAddressOrTheInterface(t *testing.T) {
	any6, err := enumerate.NewICMPv6Pinger(time.Second)
	require.NoError(t, err)
	res := any6.Ping(t.Context(), "::1")
	require.NoError(t, res.Error)
	require.True(t, res.Reachable)
	require.Equal(t, -1, res.TTL, "Windows does not say it for IPv6")

	pinged := 0
	interfaces, err := net.Interfaces()
	require.NoError(t, err)
	for i := range interfaces {
		iface := &interfaces[i]
		addrs, addrErr := iface.Addrs()
		require.NoError(t, addrErr)
		for _, addr := range addrs {
			n, ok := addr.(*net.IPNet)
			if !ok || iface.Flags&net.FlagUp == 0 || !n.IP.IsLinkLocalUnicast() || n.IP.To4() != nil {
				continue
			}
			on, onErr := enumerate.NewICMPPingerOn(time.Second, true, iface)
			require.NoError(t, onErr)
			res = on.Ping(t.Context(), n.IP.String()+"%"+iface.Name)
			require.NoError(t, res.Error, iface.Name)
			require.True(t, res.Reachable, iface.Name)
			pinged++
		}
	}
	t.Logf("pinged %d link-local addresses", pinged)
}

func TestAPingEndsWithItsContextOrThePinger(t *testing.T) {
	const silent = "192.0.2.1"
	p, err := enumerate.NewICMPPinger(time.Minute)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	require.False(t, p.Ping(ctx, silent).Reachable)

	time.AfterFunc(100*time.Millisecond, func() { _ = p.Close() })
	require.False(t, p.Ping(t.Context(), silent).Reachable)
	require.Less(t, time.Since(start), 30*time.Second)
}

// An answer from this computer comes sooner than Windows finds an adapter by its name,
// so the time must not include that.
func TestTheRoundTripIsOnlyTheRoundTrip(t *testing.T) {
	p, err := enumerate.NewICMPv6Pinger(time.Second)
	require.NoError(t, err)
	defer func() { _ = p.Close() }()
	ping := func(target string) time.Duration {
		res := p.Ping(t.Context(), target)
		require.NoError(t, res.Error, target)
		require.True(t, res.Reachable, target)
		return res.RTT
	}

	compared := 0
	interfaces, err := net.Interfaces()
	require.NoError(t, err)
	for _, iface := range interfaces {
		addrs, addrErr := iface.Addrs()
		require.NoError(t, addrErr)
		for _, addr := range addrs {
			n, ok := addr.(*net.IPNet)
			if !ok || iface.Flags&net.FlagUp == 0 || !n.IP.IsLinkLocalUnicast() || n.IP.To4() != nil {
				continue
			}
			started := time.Now()
			_, err = net.InterfaceByName(iface.Name)
			require.NoError(t, err)
			lookup := time.Since(started)
			// The fastest of each, taken in turns: other tests keep the computer busy.
			number, name := time.Hour, time.Hour
			for range 30 {
				number = min(number, ping(n.IP.String()+"%"+strconv.Itoa(iface.Index)))
				name = min(name, ping(n.IP.String()+"%"+iface.Name))
			}
			t.Logf("%s: %v by number, %v by name; finding the name takes about %v", iface.Name, number, name, lookup)
			require.Less(t, name, 3*number+200*time.Microsecond)
			compared++
		}
	}
	t.Logf("compared %d link-local addresses", compared)
}
