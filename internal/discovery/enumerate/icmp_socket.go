//go:build !windows

package enumerate

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const (
	// protocolICMP is the ICMP protocol number.
	protocolICMP = 1

	// Sequence number mask for 16-bit ICMP sequence numbers.
	seqNumMask = 0xffff

	// Read deadline for ICMP receiver loop.
	icmpReadDeadlineMs = 100
)

// pendingPing tracks an in-flight ping request.
type pendingPing struct {
	ip     string
	to     netip.Addr // without its zone
	seq    int
	start  time.Time
	result chan PingResult
}

// ICMPPinger provides raw socket ICMP ping functionality.
// Uses a dedicated receiver goroutine to properly handle concurrent pings.
type ICMPPinger struct {
	conn    *icmp.PacketConn
	timeout time.Duration
	id      int
	seq     uint32

	// privileged records which socket the constructor got. A datagram socket
	// has its echo ID rewritten by the kernel, so the reply match and the
	// destination address type both depend on this.
	privileged bool

	// ipv6 marks an ICMPv6 pinger. One pinger speaks one family: the echo
	// types, the reply parser and the hop-limit control message all differ.
	ipv6 bool

	// egress is the index of the interface every echo must leave through, or
	// zero for host routing. See NewICMPPingerOn.
	egress int

	// Pending pings tracked by sequence number
	pending   map[int]*pendingPing
	pendingMu sync.Mutex

	// Channels for coordinating
	stopCh    chan struct{}
	stopped   bool
	stoppedMu sync.Mutex

	// Jitter settings for IDS-aware scanning
	_ time.Duration // Reserved: jitterMin - Minimum delay between pings per worker
	_ time.Duration // Reserved: jitterMax - Maximum delay (actual delay is random between min and max)
}

func newICMPPinger(timeout time.Duration, ipv6Family bool, iface *net.Interface) (*ICMPPinger, error) {
	if timeout == 0 {
		timeout = defaultTimeout
	}

	p := &ICMPPinger{
		timeout: timeout,
		id:      int(randomNumber()),
		seq:     uint32(randomNumber()),
		ipv6:    ipv6Family,
		pending: make(map[int]*pendingPing),
		stopCh:  make(chan struct{}),
	}

	rawNetwork, datagramNetwork, wildcard := "ip4:icmp", "udp4", "0.0.0.0"
	if ipv6Family {
		rawNetwork, datagramNetwork, wildcard = "ip6:ipv6-icmp", "udp6", "::"
	}
	if iface != nil {
		local, err := interfaceAddress(iface, ipv6Family)
		if err != nil {
			return nil, err
		}
		wildcard = local
		p.egress = iface.Index
	}

	// A raw socket needs root or CAP_NET_RAW. Where it is refused, fall back to
	// the datagram ICMP socket, which is unprivileged on macOS and on any Linux
	// host whose net.ipv4.ping_group_range admits this process (seed#2629).
	// Without the fallback an unprivileged daemon sweeps nothing at all — and
	// the target networks an operator configured are reached only by the sweep.
	conn, err := icmp.ListenPacket(rawNetwork, wildcard)
	if err != nil {
		rawErr := err
		if conn, err = icmp.ListenPacket(datagramNetwork, wildcard); err != nil {
			return nil, fmt.Errorf("failed to open ICMP socket (raw: %w; datagram: %w)", rawErr, err)
		}
	} else {
		p.privileged = true
	}
	p.conn = conn

	// Enable TTL (hop limit) in control messages for OS fingerprinting
	var ctrlErr error
	if ipv6Family {
		ctrlErr = conn.IPv6PacketConn().SetControlMessage(ipv6.FlagHopLimit, true)
	} else {
		ctrlErr = conn.IPv4PacketConn().SetControlMessage(ipv4.FlagTTL, true)
	}
	if ctrlErr != nil {
		// Non-fatal - TTL extraction may not work but ping will still function
		logging.GetLogger().Warn("failed to enable TTL control message", "error", ctrlErr)
	}

	// Start the receiver goroutine
	go p.receiver()

	// Set finalizer to ensure cleanup if Close() is not called.
	// This prevents goroutine leaks if the pinger is abandoned.
	runtime.SetFinalizer(p, func(pinger *ICMPPinger) {
		if closeErr := pinger.Close(); closeErr != nil {
			logging.GetLogger().Debug("ICMPPinger finalizer close error", "error", closeErr)
		}
	})

	return p, nil
}

// randomNumber is an ID or a first sequence number for the echoes of one pinger. With the same
// ones, a pinger could take the reply to another for its own.
func randomNumber() uint16 {
	var number [2]byte
	_, _ = rand.Read(number[:]) // never fails
	return binary.NativeEndian.Uint16(number[:])
}

// Close closes the ICMP socket and stops the receiver.
// Fixes #894: Drain pending pings to prevent goroutines waiting forever.
func (p *ICMPPinger) Close() error {
	p.stoppedMu.Lock()
	if !p.stopped {
		p.stopped = true
		close(p.stopCh)
	}
	p.stoppedMu.Unlock()

	// Fixes #894: Drain pending pings so waiting goroutines can complete
	p.pendingMu.Lock()
	for seq, pp := range p.pending {
		// Send timeout result to unblock waiting goroutines
		select {
		case pp.result <- PingResult{IP: pp.ip, TTL: -1, Error: context.Canceled}:
		default:
		}
		delete(p.pending, seq)
	}
	p.pendingMu.Unlock()

	if p.conn != nil {
		if err := p.conn.Close(); err != nil {
			return fmt.Errorf("failed to close ICMP connection: %w", err)
		}
	}
	return nil
}

// write sends one echo, naming the egress interface when the pinger has one.
func (p *ICMPPinger) write(msg []byte, dst net.Addr) error {
	var err error
	switch {
	case p.egress == 0:
		_, err = p.conn.WriteTo(msg, dst)
	case p.ipv6:
		_, err = p.conn.IPv6PacketConn().WriteTo(msg, &ipv6.ControlMessage{IfIndex: p.egress}, dst)
	default:
		_, err = p.conn.IPv4PacketConn().WriteTo(msg, &ipv4.ControlMessage{IfIndex: p.egress}, dst)
	}
	return err
}

// Privileged reports whether the pinger holds a raw ICMP socket. False means it
// fell back to the unprivileged datagram socket (seed#2629).
func (p *ICMPPinger) Privileged() bool { return p.privileged }

// nextSeq returns the next sequence number.
func (p *ICMPPinger) nextSeq() int {
	return int(atomic.AddUint32(&p.seq, 1) & seqNumMask)
}

// receiverReadResult represents the outcome of a single packet read attempt.
// ttl is the reply's TTL or hop limit, -1 when the kernel did not report it.
type receiverReadResult struct {
	n          int
	ttl        int
	from       netip.Addr // without its zone
	shouldExit bool
}

// readPacket attempts to read a single ICMP packet from the connection.
// Returns the read result and whether to continue the receiver loop.
// It does not look at the interface the packet came in on: the sender, the ID and the
// sequence number tell whose reply it is.
func (p *ICMPPinger) readPacket(reply []byte) (receiverReadResult, bool) {
	// Set a short read deadline so we can check stopCh periodically
	if err := p.conn.SetReadDeadline(time.Now().Add(icmpReadDeadlineMs * time.Millisecond)); err != nil {
		logging.GetLogger().Error("failed to set ICMP read deadline", "error", err)
		return receiverReadResult{}, true // continue loop
	}

	if p.ipv6 {
		n, cm, from, err := p.conn.IPv6PacketConn().ReadFrom(reply)
		if err != nil {
			return p.handleReadError(err)
		}
		if cm == nil {
			return receiverReadResult{n: n, ttl: -1, from: senderOf(from)}, true
		}
		return receiverReadResult{n: n, ttl: cm.HopLimit, from: senderOf(from)}, true
	}

	n, cm, from, err := p.conn.IPv4PacketConn().ReadFrom(reply)
	if err != nil {
		return p.handleReadError(err)
	}
	if cm == nil {
		return receiverReadResult{n: n, ttl: -1, from: senderOf(from)}, true
	}
	return receiverReadResult{n: n, ttl: cm.TTL, from: senderOf(from)}, true
}

// senderOf is the address in from without its zone, as the socket may name that otherwise
// than who asked for the ping.
func senderOf(from net.Addr) netip.Addr {
	var ip net.IP
	switch from := from.(type) {
	case *net.IPAddr: // raw socket
		ip = from.IP
	case *net.UDPAddr: // datagram socket
		ip = from.IP
	}
	addr, _ := netip.AddrFromSlice(ip)
	return addr.Unmap()
}

// handleReadError processes errors from packet reads.
// Returns the result and whether to continue the receiver loop.
func (p *ICMPPinger) handleReadError(err error) (receiverReadResult, bool) {
	// Timeout is expected, just continue
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return receiverReadResult{}, true // continue loop
	}
	// Socket closed - signal exit
	return receiverReadResult{shouldExit: true}, false
}

// extractEchoReply parses an ICMP message and extracts the echo reply if valid.
// Returns the echo body and whether it's a valid echo reply for this pinger.
func (p *ICMPPinger) extractEchoReply(data []byte) (*icmp.Echo, bool) {
	proto, echoReply := protocolICMP, icmp.Type(ipv4.ICMPTypeEchoReply)
	if p.ipv6 {
		proto, echoReply = protocolICMPv6, ipv6.ICMPTypeEchoReply
	}
	rm, err := icmp.ParseMessage(proto, data)
	if err != nil {
		return nil, false
	}

	if rm.Type != echoReply {
		return nil, false
	}

	echo, ok := rm.Body.(*icmp.Echo)
	if !ok {
		return nil, false
	}
	// A raw socket sees every process's replies, so the ID is what tells ours
	// apart. A datagram socket is demultiplexed by the kernel, which also
	// assigns the ID it sent — comparing it there rejects every real reply.
	if p.privileged && echo.ID != p.id {
		return nil, false
	}

	return echo, true
}

// completePendingPing finds and completes the pending ping to from with a sequence number.
// A reply of another device leaves the ping pending.
// Returns the pending ping if found and removed from the map.
func (p *ICMPPinger) completePendingPing(seq int, from netip.Addr) (*pendingPing, bool) {
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()

	pp, found := p.pending[seq]
	if !found || pp.to != from {
		return nil, false
	}
	delete(p.pending, seq)
	return pp, true
}

// sendPingResult constructs and sends the ping result to the waiting goroutine.
func (p *ICMPPinger) sendPingResult(pp *pendingPing, ttl int) {
	result := PingResult{
		IP:        pp.ip,
		Reachable: true,
		RTT:       time.Since(pp.start),
		TTL:       ttl,
	}

	select {
	case pp.result <- result:
	default:
	}
}

// processReceivedPacket handles a successfully received ICMP packet.
func (p *ICMPPinger) processReceivedPacket(reply []byte, readResult receiverReadResult) {
	echo, valid := p.extractEchoReply(reply[:readResult.n])
	if !valid {
		return
	}

	pp, found := p.completePendingPing(echo.Seq, readResult.from)
	if !found {
		return
	}

	p.sendPingResult(pp, readResult.ttl)
}

// receiver runs in a goroutine and dispatches received ICMP replies.
func (p *ICMPPinger) receiver() {
	reply := make([]byte, maxPacketSize)

	for {
		select {
		case <-p.stopCh:
			return
		default:
		}

		readResult, shouldContinue := p.readPacket(reply)
		if readResult.shouldExit {
			return
		}
		if !shouldContinue || readResult.n == 0 {
			continue
		}

		p.processReceivedPacket(reply, readResult)
	}
}

// destination returns the address type the pinger's socket accepts: a raw
// socket writes to an IPAddr, a datagram socket to a UDPAddr (port unused).
func (p *ICMPPinger) destination(addr netip.Addr) net.Addr {
	ip, zone := net.IP(addr.AsSlice()), addr.Zone()
	if p.privileged {
		return &net.IPAddr{IP: ip, Zone: zone}
	}
	return &net.UDPAddr{IP: ip, Zone: zone}
}

// Ping sends an ICMP echo request to the specified IP and waits for a reply.
func (p *ICMPPinger) Ping(ctx context.Context, ipStr string) PingResult {
	result := PingResult{
		IP:  ipStr,
		TTL: -1,
	}

	addr, err := p.target(ipStr)
	if err != nil {
		result.Error = err
		return result
	}

	dst := p.destination(addr)
	seq := p.nextSeq()

	// Create result channel
	resultCh := make(chan PingResult, 1)

	// Register pending ping
	pp := &pendingPing{
		ip:     ipStr,
		to:     addr.WithZone(""),
		seq:    seq,
		start:  time.Now(),
		result: resultCh,
	}

	p.pendingMu.Lock()
	p.pending[seq] = pp
	p.pendingMu.Unlock()

	// Cleanup on exit
	defer func() {
		p.pendingMu.Lock()
		delete(p.pending, seq)
		p.pendingMu.Unlock()
	}()

	// Build ICMP echo request. The kernel fills in the ICMPv6 checksum, which
	// covers a pseudo-header only it knows the source address of.
	echoRequest := icmp.Type(ipv4.ICMPTypeEcho)
	if p.ipv6 {
		echoRequest = ipv6.ICMPTypeEchoRequest
	}
	msg := icmp.Message{
		Type: echoRequest,
		Code: 0,
		Body: &icmp.Echo{
			ID:   p.id,
			Seq:  seq,
			Data: []byte("seed"),
		},
	}

	msgBytes, err := msg.Marshal(nil)
	if err != nil {
		result.Error = err
		return result
	}

	if writeErr := p.write(msgBytes, dst); writeErr != nil {
		result.Error = writeErr
		return result
	}

	// Wait for reply or timeout
	timeout := p.timeout
	if d, ok := ctx.Deadline(); ok {
		remaining := time.Until(d)
		if remaining < timeout {
			timeout = remaining
		}
	}

	select {
	case r := <-resultCh:
		return r
	case <-time.After(timeout):
		// Timeout - host not reachable
		return result
	case <-ctx.Done():
		result.Error = ctx.Err()
		return result
	}
}

// CheckICMPPrivileges checks if the current process has privileges to use raw ICMP sockets.
// Returns nil if privileged, error otherwise.
func CheckICMPPrivileges() error {
	conn, err := icmp.ListenPacket("ip4:icmp", "0.0.0.0")
	if err != nil {
		return fmt.Errorf("failed to create ICMP socket: %w", err)
	}
	_ = conn.Close()
	return nil
}
