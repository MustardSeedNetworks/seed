package enumerate

import (
	"context"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv6"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// repliesOf reads as many answers as devices, each twice, as after a repeated packet.
func repliesOf(t *testing.T, devices int, payload []byte) func([]byte) (int, net.Addr, error) {
	t.Helper()
	reply := icmp.Message{Type: ipv6.ICMPTypeEchoReply, Body: &icmp.Echo{Seq: 1, Data: payload}}
	packet, err := reply.Marshal(nil)
	require.NoError(t, err)
	sent := 0
	return func(buffer []byte) (int, net.Addr, error) {
		if sent == 2*devices {
			return 0, nil, os.ErrDeadlineExceeded
		}
		ip := net.ParseIP("fe80::1:0:0")
		binary.BigEndian.PutUint32(ip[12:], uint32(sent/2+1))
		sent++
		return copy(buffer, packet), &net.UDPAddr{IP: ip}, nil
	}
}

func TestAnswersThatAreNotRead(t *testing.T) {
	payload := []byte("12345678")
	answered, err := readAnswers(repliesOf(t, ndpAnswersMax, payload), payload)
	require.NoError(t, err)
	require.Len(t, answered, ndpAnswersMax)

	answered, err = readAnswers(repliesOf(t, ndpAnswersMax+1, payload), payload)
	require.ErrorIs(t, err, errTooManyAnswers)
	require.Len(t, answered, ndpAnswersMax)

	answered, err = readAnswers(repliesOf(t, 3, payload), []byte("another"))
	require.NoError(t, err)
	require.Empty(t, answered, "to somebody else's question")
}

// Seed remembers all those that were read, so nothing else shows that one is left out.
func TestNobodysSilenceCountsIfAnAnswerWasNotRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		l := newLink()
		l.macs["fe80::b"] = phoneMAC
		ns := l.scanner()
		ns.everybody = func(context.Context, string, []netip.Prefix) ([]netip.Addr, error) {
			return []netip.Addr{netip.MustParseAddr("fe80::b")}, errTooManyAnswers
		}
		s := ns.sweep(t.Context(), "test0", l.remembers(discovery.IPv6Address{MAC: phoneMAC, Address: "fe80::b"}))
		require.Equal(t, []string{"fe80::b"}, heardAddresses(s))
		require.ErrorIs(t, s.err, errTooManyAnswers)
	})
}

func TestWhatIsAnAnswer(t *testing.T) {
	payload := []byte("12345678")
	packet := func(kind icmp.Type, body icmp.MessageBody) []byte {
		message := icmp.Message{Type: kind, Body: body}
		raw, err := message.Marshal(nil)
		require.NoError(t, err)
		return raw
	}
	require.True(t, isEchoReply(packet(ipv6.ICMPTypeEchoReply, &icmp.Echo{Data: payload}), payload))
	require.False(t, isEchoReply(packet(ipv6.ICMPTypeEchoRequest, &icmp.Echo{Data: payload}), payload))
	require.False(t, isEchoReply(packet(ipv6.ICMPTypeEchoReply, &icmp.Echo{Data: payload[1:]}), payload))
	require.False(t, isEchoReply(nil, payload))
}
