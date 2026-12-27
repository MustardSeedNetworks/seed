//go:build !windows

package discovery

import (
	"encoding/binary"
	"net"
	"net/netip"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

// icmpSource is where the ICMP packets that reach the host are read from.
type icmpSource interface {
	ReadFrom(buffer []byte) (int, net.Addr, error)
	SetReadDeadline(deadline time.Time) error
}

// flow tells a UDP or TCP probe from everything else that the host sends.
type flow struct {
	protocol         int
	to               netip.Addr
	fromPort, toPort int
}

// quotedFlow is the flow of the packet that an ICMP error quotes.
func quotedFlow(msg *icmp.Message) (flow, bool) {
	var quoted []byte
	switch body := msg.Body.(type) {
	case *icmp.TimeExceeded:
		quoted = body.Data
	case *icmp.DstUnreach:
		quoted = body.Data
	default:
		return flow{}, false
	}
	header, err := icmp.ParseIPv4Header(quoted)
	if err != nil || header.Len < ipv4.HeaderLen {
		return flow{}, false
	}
	const portsLen = 4 // UDP and TCP both begin with them
	inner := quoted[header.Len:]
	to, ok := netip.AddrFromSlice(header.Dst.To4())
	if !ok || len(inner) < portsLen {
		return flow{}, false
	}
	return flow{
		protocol: header.Protocol, to: to,
		fromPort: int(binary.BigEndian.Uint16(inner[:2])), toPort: int(binary.BigEndian.Uint16(inner[2:portsLen])),
	}, true
}

// awaitICMPError reads until the error about the probe comes that mine tells, or the read
// deadline passes. A raw listener receives every ICMP packet of the host.
func awaitICMPError(source icmpSource, mine func(flow) bool) (net.Addr, ipv4.ICMPType, bool) {
	buffer := make([]byte, traceICMPBufferSize)
	for {
		n, peer, err := source.ReadFrom(buffer)
		if err != nil {
			return nil, 0, false
		}
		msg, err := icmp.ParseMessage(protocolICMP, buffer[:n])
		if err != nil {
			continue
		}
		about, isError := quotedFlow(msg)
		msgType, isIPv4 := msg.Type.(ipv4.ICMPType)
		if isError && isIPv4 && mine(about) {
			return peer, msgType, true
		}
	}
}
