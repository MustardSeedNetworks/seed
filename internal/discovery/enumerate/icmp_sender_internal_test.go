//go:build !windows

package enumerate

import (
	"net"
	"net/netip"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTheSenderIsReadFromBothSockets(t *testing.T) {
	t.Parallel()
	ip4, ip6 := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("fe80::1")
	require.Equal(t, ip4, senderOf(&net.IPAddr{IP: net.ParseIP("192.0.2.1")}))
	require.Equal(t, ip4, senderOf(&net.UDPAddr{IP: net.IP{192, 0, 2, 1}}))
	require.Equal(t, ip6, senderOf(&net.IPAddr{IP: net.ParseIP("fe80::1"), Zone: "eth0"}))
	require.Equal(t, ip6, senderOf(&net.UDPAddr{IP: net.ParseIP("fe80::1"), Zone: "2"}))
	require.False(t, senderOf(nil).IsValid())
}

func TestPingersDoNotShareTheirNumbers(t *testing.T) {
	t.Parallel()
	numbers := make(map[uint16]bool)
	for range 20 {
		numbers[randomNumber()] = true
	}
	require.Greater(t, len(numbers), 10)
}
