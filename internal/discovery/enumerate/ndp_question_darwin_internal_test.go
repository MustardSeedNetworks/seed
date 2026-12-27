//go:build darwin

package enumerate

import (
	"fmt"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// It sends a datagram to an address on this computer's network that nobody has.
func TestTheSenderIsToldThatNobodyIsThere(t *testing.T) {
	if os.Getenv("SEED_NEIGHBOURS_VISIBLE") == "" {
		t.Skip("needs a network with IPv6")
	}
	ifaces, err := net.Interfaces()
	require.NoError(t, err)
	nobody := netip.MustParseAddr(fmt.Sprintf("fe80::5eed:%x:%x", rand.N(0xffff), rand.N(0xffff)))
	for _, iface := range ifaces {
		own := interfacePrefixes(iface.Name)
		if iface.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 || len(iface.HardwareAddr) == 0 || len(own) == 0 {
			continue
		}
		conn, sendErr := sendEmpty(iface.Name, nobody, discardPort)
		if sendErr != nil {
			continue
		}
		sent, question := time.Now(), newNDPQuestion(conn)
		defer question.end()
		require.False(t, question.gaveUp(), "macOS asks for 3 s")
		require.Eventually(t, question.gaveUp, ndpSettleMax, 200*time.Millisecond, iface.Name)
		t.Logf("told after %v on %s", time.Since(sent), iface.Name)
		return
	}
	t.Skip("no network with IPv6")
}

// A program without the Local Network permission is refused at once.
func TestARefusalToSendIsNotSilence(t *testing.T) {
	require.False(t, nobodyThere(10*time.Millisecond, unix.EHOSTUNREACH))
	require.False(t, nobodyThere(1900*time.Millisecond, unix.EHOSTUNREACH))
	require.False(t, nobodyThere(3*time.Second, unix.ECONNREFUSED))
	require.False(t, nobodyThere(3*time.Second, nil))
	require.True(t, nobodyThere(3*time.Second, unix.EHOSTUNREACH))
}
