package enumerate

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// pingHopLimit is what Windows itself gives a packet.
const pingHopLimit = 128

// ICMPPinger pings through Windows' own echo service. It needs no privilege, and it
// says with how many hops left an IPv4 answer arrived, which a socket read from Go
// cannot. For IPv6 the service does not say it (ICMPV6_ECHO_REPLY has no such field),
// so there a result's TTL stays -1.
type ICMPPinger struct {
	timeout time.Duration
	ipv6    bool

	// source is the address every echo leaves from, and Windows sends from an address
	// only through its own interface. Without one the routing decides.
	source netip.Addr

	closeOnce sync.Once
	closed    chan struct{}
}

func newICMPPinger(timeout time.Duration, ipv6Family bool, iface *net.Interface) (*ICMPPinger, error) {
	if timeout == 0 {
		timeout = defaultTimeout
	}
	p := &ICMPPinger{timeout: timeout, ipv6: ipv6Family, closed: make(chan struct{})}
	if iface != nil {
		local, err := interfaceAddress(iface, ipv6Family)
		if err != nil {
			return nil, err
		}
		if p.source, err = netip.ParseAddr(local); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// Close ends the pings that wait for an answer.
func (p *ICMPPinger) Close() error {
	p.closeOnce.Do(func() { close(p.closed) })
	return nil
}

// Privileged reports whether the pinger holds a raw ICMP socket.
func (p *ICMPPinger) Privileged() bool { return false }

// Ping sends an ICMP echo request to the specified IP and waits for a reply.
func (p *ICMPPinger) Ping(ctx context.Context, ipStr string) PingResult {
	result := PingResult{IP: ipStr, TTL: -1}
	addr, err := p.target(ipStr)
	if err != nil {
		result.Error = err
		return result
	}
	if result.Error = ctx.Err(); result.Error != nil {
		return result
	}
	timeout := p.timeout
	if deadline, ok := ctx.Deadline(); ok {
		timeout = min(timeout, time.Until(deadline))
	}

	// The call cannot be interrupted, so what it finds after an end is not waited for.
	answered := make(chan PingResult, 1)
	go func() { answered <- p.echo(addr, result, timeout) }()
	select {
	case result = <-answered:
	case <-ctx.Done():
		result.Error = ctx.Err()
	case <-p.closed:
		result.Error = context.Canceled
	}
	return result
}

func (p *ICMPPinger) echo(to netip.Addr, result PingResult, timeout time.Duration) PingResult {
	answer, err := winnet.SendEcho(p.source, to, pingHopLimit, timeout)
	var code windows.Errno
	switch {
	case errors.Is(err, winnet.ErrNoEcho):
	case errors.As(err, &code) && winnet.EchoStatus(code).Unreachable():
	case err != nil:
		result.Error = err
	case answer.Status == winnet.EchoReply:
		result.Reachable, result.RTT, result.TTL = true, answer.RTT, answer.HopLimit
	}
	return result
}

// CheckICMPPrivileges returns nil: Windows lets every process ping.
func CheckICMPPrivileges() error { return nil }
