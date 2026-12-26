package enumerate

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv6"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const (
	// ndpEchoWait is long enough for a phone that saves power: the slowest took 0.6 s.
	ndpEchoWait    = 1500 * time.Millisecond
	ndpEchoPayload = 8
	// ndpAnswersMax is more than a sweep can ask, as it asks only those it does not
	// remember.
	ndpAnswersMax = 8 * ndpAskMax
)

var errTooManyAnswers = errors.New("more IPv6 devices answered than a scan reads")

// askEverybody sends one echo request to all devices on the link, and returns the
// addresses that answer. Linux, macOS and phones do, Windows does not. It has no answer
// where the interface has no link-local address.
func askEverybody(ctx context.Context, name string, own []netip.Prefix) ([]netip.Addr, error) {
	var source netip.Addr
	for _, prefix := range own {
		if prefix.Addr().IsLinkLocalUnicast() {
			source = prefix.Addr().WithZone("").WithZone(name)
			break
		}
	}
	if !source.IsValid() {
		return nil, nil
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, err
	}
	raw := true
	conn, err := icmp.ListenPacket("ip6:ipv6-icmp", source.String())
	if err != nil { // without the privilege; macOS and many Linux systems allow this one
		raw = false
		if conn, err = icmp.ListenPacket("udp6", source.String()); err != nil {
			return nil, err
		}
	}
	defer conn.Close()
	defer context.AfterFunc(ctx, func() { _ = conn.Close() })()

	payload := make([]byte, ndpEchoPayload)
	_, _ = rand.Read(payload)
	request := icmp.Message{Type: ipv6.ICMPTypeEchoRequest, Body: &icmp.Echo{Seq: 1, Data: payload}}
	packet, err := request.Marshal(nil)
	if err != nil {
		return nil, err
	}
	all := net.IPAddr{IP: net.IPv6linklocalallnodes, Zone: name}
	var to net.Addr = &all
	if !raw {
		to = &net.UDPAddr{IP: all.IP, Zone: name}
	}
	socket := conn.IPv6PacketConn()
	if err = socket.SetMulticastInterface(iface); err != nil {
		return nil, fmt.Errorf("choose the interface: %w", err)
	}
	if err = socket.SetMulticastHopLimit(1); err != nil {
		return nil, fmt.Errorf("set the hop limit: %w", err)
	}
	// Where the system has no such filter, readAnswers sorts out the rest.
	var replies ipv6.ICMPFilter
	replies.SetAll(true)
	replies.Accept(ipv6.ICMPTypeEchoReply)
	if err = socket.SetICMPFilter(&replies); err != nil {
		logging.GetLogger().DebugContext(ctx, "Cannot filter ICMPv6 answers", "interface", name, "error", err)
	}
	if err = conn.SetReadDeadline(time.Now().Add(ndpEchoWait)); err != nil {
		return nil, err
	}
	if _, err = conn.WriteTo(packet, to); err != nil {
		return nil, err
	}

	return readAnswers(conn.ReadFrom, payload)
}

// readAnswers returns the senders of the answers that arrive until read's deadline.
func readAnswers(read func([]byte) (int, net.Addr, error), payload []byte) ([]netip.Addr, error) {
	var answered []netip.Addr
	seen, buffer := map[netip.Addr]bool{}, make([]byte, maxPacketSize)
	for {
		n, from, err := read(buffer)
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return answered, nil
		}
		if err != nil {
			return answered, err
		}
		addr := echoSource(from)
		if addr.IsLinkLocalUnicast() && !seen[addr] && isEchoReply(buffer[:n], payload) {
			if len(answered) == ndpAnswersMax {
				return answered, errTooManyAnswers
			}
			seen[addr] = true
			answered = append(answered, addr)
		}
	}
}

func isEchoReply(packet, payload []byte) bool {
	message, err := icmp.ParseMessage(protocolICMPv6, packet)
	if err != nil || message.Type != ipv6.ICMPTypeEchoReply {
		return false
	}
	echo, ok := message.Body.(*icmp.Echo)
	return ok && bytes.Equal(echo.Data, payload)
}

// echoSource is the address of a packet's sender without its zone.
func echoSource(from net.Addr) netip.Addr {
	var ip net.IP
	switch from := from.(type) {
	case *net.IPAddr:
		ip = from.IP
	case *net.UDPAddr:
		ip = from.IP
	}
	addr, _ := netip.AddrFromSlice(ip)
	return addr
}
