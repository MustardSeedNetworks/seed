//go:build !windows

package discovery

import (
	"context"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"

	"github.com/MustardSeedNetworks/roots/pkg/stopwatch"

	"github.com/MustardSeedNetworks/seed/internal/platform/neterr"
)

// tcpProbeOutcome represents the result of a TCP probe attempt.
type tcpProbeOutcome int

const (
	tcpProbeTimeout   tcpProbeOutcome = iota // No response received
	tcpProbeConnected                        // TCP connection succeeded (destination reached)
	tcpProbeRefused                          // Connection refused (destination reached)
	tcpProbeICMP                             // ICMP TTL exceeded received (intermediate hop)
)

// tcpProbeResult holds the result of a TCP probe.
type tcpProbeResult struct {
	outcome tcpProbeOutcome
	rtt     time.Duration
	peer    net.Addr // For ICMP responses
}

// createTCPDialer creates a [net.Dialer] with the specified TTL. It stores the port that it
// sends from, by which the ICMP errors about the probe are told, before anything is sent.
func (t *Tracer) createTCPDialer(ttl int, fromPort *atomic.Int64) net.Dialer {
	return net.Dialer{
		Timeout: t.timeout,
		Control: func(_, _ string, c syscall.RawConn) error {
			var setErr error
			if ctrlErr := c.Control(func(fd uintptr) {
				setErr = prepareTCPProbe(int(fd), ttl, fromPort)
			}); ctrlErr != nil {
				return ctrlErr
			}
			return setErr
		},
	}
}

func prepareTCPProbe(fd, ttl int, fromPort *atomic.Int64) error {
	if err := syscall.SetsockoptInt(fd, syscall.IPPROTO_IP, syscall.IP_TTL, ttl); err != nil {
		return err
	}
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{}); err != nil {
		return err
	}
	local, err := syscall.Getsockname(fd)
	if err != nil {
		return err
	}
	if ip4, ok := local.(*syscall.SockaddrInet4); ok {
		fromPort.Store(int64(ip4.Port))
	}
	return nil
}

// sendTCPProbe tries to connect, and waits for whichever comes first: the answer of the
// destination, or the ICMP error of the router where the TTL ran out.
func (t *Tracer) sendTCPProbe(
	ctx context.Context,
	source icmpSource,
	targetIP net.IP,
	port, ttl int,
) tcpProbeResult {
	if err := source.SetReadDeadline(time.Now().Add(t.timeout)); err != nil {
		return tcpProbeResult{outcome: tcpProbeTimeout}
	}
	ctx, cancel := context.WithTimeout(ctx, t.timeout)
	to, _ := netip.AddrFromSlice(targetIP.To4())
	var (
		fromPort atomic.Int64
		asking   sync.WaitGroup
	)
	dialer := t.createTCPDialer(ttl, &fromPort)
	const askers = 2
	answers := make(chan tcpProbeResult, askers) // neither has to wait
	start := stopwatch.Start()
	asking.Go(func() {
		conn, err := dialer.DialContext(ctx, "tcp4", net.JoinHostPort(to.String(), strconv.Itoa(port)))
		switch {
		case err == nil:
			answers <- tcpProbeResult{outcome: tcpProbeConnected, rtt: start.Elapsed()}
			_ = conn.Close()
		case neterr.Refused(err):
			answers <- tcpProbeResult{outcome: tcpProbeRefused, rtt: start.Elapsed()}
		}
	})
	asking.Go(func() {
		peer, msgType, ok := awaitICMPError(source, func(about flow) bool {
			return about == flow{
				protocol: syscall.IPPROTO_TCP, to: to,
				fromPort: int(fromPort.Load()), toPort: port,
			}
		})
		if ok && msgType == ipv4.ICMPTypeTimeExceeded {
			answers <- tcpProbeResult{outcome: tcpProbeICMP, rtt: start.Elapsed(), peer: peer}
		}
	})
	go func() {
		asking.Wait()
		close(answers) // which reads as tcpProbeTimeout, if neither had one
	}()
	defer asking.Wait()
	defer func() { _ = source.SetReadDeadline(time.Now()) }() // ends the reading
	defer cancel()

	select {
	case answer := <-answers:
		return answer
	case <-ctx.Done():
		return tcpProbeResult{outcome: tcpProbeTimeout}
	}
}

// processTCPProbeResult updates hop based on probe result.
// Returns true if destination was reached and traceroute should complete.
func (t *Tracer) processTCPProbeResult(
	hop *TracerouteHop,
	probe tcpProbeResult,
	result *TracerouteResult,
	targetIP string,
) bool {
	hop.RTT = probe.rtt

	switch probe.outcome {
	case tcpProbeConnected, tcpProbeRefused:
		hop.IP = targetIP
		hop.Hostname = t.resolveHostname(hop.IP)
		hop.State = hopStateReply
		result.Hops = append(result.Hops, *hop)
		result.Completed = true
		return true

	case tcpProbeICMP:
		t.setHopFromPeer(hop, probe.peer)
		hop.State = hopStateReply
		return false

	case tcpProbeTimeout:
		return false
	}

	return false
}

// probeTCPWithRetries performs TCP probing with retries for a single TTL.
// Returns (gotResponse, destinationReached).
func (t *Tracer) probeTCPWithRetries(
	ctx context.Context,
	hop *TracerouteHop,
	result *TracerouteResult,
	targetIP net.IP,
	port int,
	ttl int,
	icmpConn *icmp.PacketConn,
) bool {
	for range t.retries {
		probe := t.sendTCPProbe(ctx, icmpConn, targetIP, port, ttl)

		if probe.outcome == tcpProbeTimeout {
			continue
		}

		if t.processTCPProbeResult(hop, probe, result, targetIP.String()) {
			return true
		}

		// Got ICMP response, stop retrying
		break
	}

	return false
}

// TraceTCP performs a TCP-based traceroute using SYN packets.
func (t *Tracer) TraceTCP(ctx context.Context, target string, port int) *TracerouteResult {
	if port == 0 {
		port = 80 // Default to HTTP
	}
	result := t.initTracerouteResult(target, "tcp", port)

	targetIP := resolveTracerouteTarget(target, result)
	if targetIP == nil {
		return result
	}

	icmpConn := createRawICMPConnection(result)
	if icmpConn == nil {
		return result
	}
	defer func() { _ = icmpConn.Close() }()

	for ttl := 1; ttl <= t.maxHops; ttl++ {
		if checkContextCanceled(ctx, result) {
			return result
		}

		hop := TracerouteHop{TTL: ttl, State: hopStateTimeout}

		if t.probeTCPWithRetries(ctx, &hop, result, targetIP, port, ttl, icmpConn) {
			return result
		}

		result.Hops = append(result.Hops, hop)
	}

	return result
}
