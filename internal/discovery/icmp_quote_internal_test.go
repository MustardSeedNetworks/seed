//go:build !windows

package discovery

import (
	"bytes"
	"encoding/binary"
	"net"
	"net/netip"
	"os"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

// scriptedICMP hands out the packets that next gives, and then nothing until the deadline.
type scriptedICMP struct {
	next func() (packet []byte, from net.Addr) // nil packet: no more

	mu       sync.Mutex
	deadline *time.Timer
	passed   chan struct{}
}

func (s *scriptedICMP) SetReadDeadline(at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.deadline != nil && !s.deadline.Stop() {
		return nil // it has passed
	}
	if s.passed == nil {
		s.passed = make(chan struct{})
	}
	s.deadline = time.AfterFunc(time.Until(at), func() { close(s.passed) })
	return nil
}

func (s *scriptedICMP) ReadFrom(buffer []byte) (int, net.Addr, error) {
	s.mu.Lock()
	passed := s.passed
	s.mu.Unlock()
	select {
	case <-passed:
		return 0, nil, os.ErrDeadlineExceeded
	default:
	}
	if s.next != nil {
		if packet, from := s.next(); packet != nil {
			return copy(buffer, packet), from, nil
		}
	}
	<-passed
	return 0, nil, os.ErrDeadlineExceeded
}

// timeExceeded is what a router says about a packet of the flow.
func timeExceeded(t *testing.T, about flow) []byte {
	t.Helper()
	header := ipv4.Header{
		Version: ipv4.Version, Len: ipv4.HeaderLen, TotalLen: ipv4.HeaderLen + 8, TTL: 1,
		Protocol: about.protocol, Src: net.IPv4(192, 0, 2, 7), Dst: about.to.AsSlice(),
	}
	quoted, err := header.Marshal()
	require.NoError(t, err)
	quoted = binary.BigEndian.AppendUint16(quoted, uint16(about.fromPort))
	quoted = binary.BigEndian.AppendUint16(quoted, uint16(about.toPort))
	quoted = append(quoted, 0, 0, 0, 0)
	msg := icmp.Message{Type: ipv4.ICMPTypeTimeExceeded, Body: &icmp.TimeExceeded{Data: quoted}}
	packet, err := msg.Marshal(nil)
	require.NoError(t, err)
	return packet
}

func router() net.Addr { return &net.IPAddr{IP: net.IPv4(198, 51, 100, 1)} }

func TestAUDPProbePassesOverErrorsAboutOtherPackets(t *testing.T) {
	t.Parallel()
	conn, err := net.DialUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 33434})
	require.NoError(t, err)
	defer conn.Close()
	local := netip.MustParseAddrPort(conn.LocalAddr().String())
	own := flow{syscall.IPPROTO_UDP, netip.MustParseAddr("127.0.0.1"), int(local.Port()), 33434}
	echo, err := buildICMPEchoRequest(1, 1)
	require.NoError(t, err)
	stranger := &net.IPAddr{IP: net.IPv4(198, 51, 100, 9)}
	packets := [][]byte{echo, {0xff}}
	for _, change := range []func(*flow){
		func(f *flow) { f.protocol = syscall.IPPROTO_TCP },
		func(f *flow) { f.to = netip.MustParseAddr("192.0.2.9") },
		func(f *flow) { f.fromPort++ },
		func(f *flow) { f.toPort++ },
	} {
		other := own
		change(&other)
		packets = append(packets, timeExceeded(t, other))
	}
	source := &scriptedICMP{}
	source.next = func() ([]byte, net.Addr) {
		if len(packets) == 0 {
			source.next = nil
			return timeExceeded(t, own), router()
		}
		packet := packets[0]
		packets = packets[1:]
		return packet, stranger
	}
	got := NewTracer(5*time.Second, 1).sendUDPProbe(conn, source)
	require.True(t, got.success)
	require.Equal(t, router(), got.peer)
	require.Equal(t, ipv4.ICMPTypeTimeExceeded, got.messageType)
}

// silentListener is an address where nobody answers a connection any more, as its queue is
// full.
func silentListener(t *testing.T) *net.TCPAddr {
	t.Helper()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	tcp, ok := listener.(*net.TCPListener)
	require.True(t, ok)
	raw, err := tcp.SyscallConn()
	require.NoError(t, err)
	require.NoError(t, raw.Control(func(fd uintptr) { err = syscall.Listen(int(fd), 1) }))
	require.NoError(t, err)
	dialer := net.Dialer{Timeout: 300 * time.Millisecond}
	for range 50 {
		conn, dialErr := dialer.DialContext(t.Context(), "tcp4", listener.Addr().String())
		if dialErr != nil {
			address, isTCP := listener.Addr().(*net.TCPAddr)
			require.True(t, isTCP)
			return address
		}
		t.Cleanup(func() { _ = conn.Close() })
	}
	t.Skip("this system never leaves a connection waiting")
	return nil
}

// The error of a router comes while the connection is still being tried.
func TestATCPProbeHearsOfTheRouterWhileItConnects(t *testing.T) {
	t.Parallel()
	address := silentListener(t)
	to := netip.MustParseAddr("127.0.0.1")
	foreign, fromPort := 100, 0
	source := &scriptedICMP{}
	source.next = func() ([]byte, net.Addr) {
		if foreign > 0 {
			foreign--
			other := flow{syscall.IPPROTO_TCP, netip.MustParseAddr("192.0.2.9"), 50000 + foreign, address.Port}
			return timeExceeded(t, other), &net.IPAddr{IP: net.IPv4(198, 51, 100, 9)}
		}
		// Only the probe knows its port, so one of these is about it.
		fromPort = fromPort%65535 + 1
		own := flow{syscall.IPPROTO_TCP, to, fromPort, address.Port}
		return timeExceeded(t, own), router()
	}
	got := NewTracer(5*time.Second, 1).sendTCPProbe(t.Context(), source, address.IP, address.Port, 1)
	require.Equal(t, tcpProbeICMP, got.outcome)
	require.Equal(t, router(), got.peer)
	require.Less(t, got.rtt, 5*time.Second)
}

func TestATCPProbePassesOverErrorsAboutOtherPackets(t *testing.T) {
	t.Parallel()
	address := silentListener(t)
	foreign := 1000
	source := &scriptedICMP{}
	source.next = func() ([]byte, net.Addr) {
		if foreign == 0 {
			return nil, nil
		}
		foreign--
		other := flow{syscall.IPPROTO_TCP, netip.MustParseAddr("192.0.2.9"), foreign, address.Port}
		return timeExceeded(t, other), router()
	}
	got := NewTracer(300*time.Millisecond, 1).sendTCPProbe(t.Context(), source, address.IP, address.Port, 1)
	require.Equal(t, tcpProbeTimeout, got.outcome)
}

// A router says at once that it cannot get there, so nobody has to wait for more.
func TestATCPProbeEndsOnceNobodyIsLeftToAnswer(t *testing.T) {
	t.Parallel()
	source := &scriptedICMP{}
	source.next = func() ([]byte, net.Addr) { return nil, nil }
	tracer := NewTracer(time.Minute, 1)
	require.NoError(t, source.SetReadDeadline(time.Now())) // the reading has ended
	require.Eventually(t, func() bool {
		_, _, err := source.ReadFrom(nil)
		return err != nil
	}, 5*time.Second, time.Millisecond)

	// A broadcast address refuses a connection right away, without a packet.
	start := time.Now()
	got := tracer.sendTCPProbe(t.Context(), source, net.IPv4bcast, 443, 1)
	require.Equal(t, tcpProbeTimeout, got.outcome)
	require.Less(t, time.Since(start), 10*time.Second)
}

func TestADamagedQuoteTellsNoFlow(t *testing.T) {
	t.Parallel()
	own := flow{syscall.IPPROTO_UDP, netip.MustParseAddr("192.0.2.1"), 50000, 33434}
	const icmpHeaderLen = 8
	whole := timeExceeded(t, own)[icmpHeaderLen:]
	told := func(quote []byte) bool {
		_, ok := quotedFlow(&icmp.Message{Type: ipv4.ICMPTypeTimeExceeded, Body: &icmp.TimeExceeded{Data: quote}})
		return ok
	}
	withHeaderWords := func(words byte) []byte {
		quote := bytes.Clone(whole)
		quote[0] = ipv4.Version<<4 | words
		return quote
	}
	require.True(t, told(whole))
	require.False(t, told(withHeaderWords(15)), "a header longer than the quote")
	require.False(t, told(withHeaderWords(4)), "a header shorter than any")
	require.False(t, told(withHeaderWords(0)))
	for n := range ipv4.HeaderLen + 4 {
		require.False(t, told(whole[:n]), n)
	}
}
