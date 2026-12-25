//go:build windows

package discovery

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// Traceroute timing constants.
const (
	traceDNSResolveTimeoutS = 5 // Timeout in seconds for DNS resolution
	tracePTRResolveTimeoutS = 2 // Timeout in seconds for PTR lookup

	// defaultMaxHops is used when the caller passes 0 (unset).
	defaultMaxHops = 30
	// maxAllowedHops bounds Tracer.maxHops so it can never grow unbounded
	// from a caller-supplied value (CWE-770). Kept in sync with the
	// non-Windows traceroute.go clamp.
	maxAllowedHops = 64
)

// TracerouteHop represents a single hop in a traceroute.
type TracerouteHop struct {
	TTL      int           `json:"ttl"`
	IP       string        `json:"ip,omitempty"`
	Hostname string        `json:"hostname,omitempty"`
	RTT      time.Duration `json:"rtt"`
	State    string        `json:"state"` // "reply", "timeout", "unreachable"
}

// TracerouteResult contains the complete traceroute result.
type TracerouteResult struct {
	Target    string          `json:"target"`
	TargetIP  string          `json:"targetIp"`
	Protocol  string          `json:"protocol"` // "icmp", "udp", "tcp"
	Port      int             `json:"port,omitempty"`
	Hops      []TracerouteHop `json:"hops"`
	Completed bool            `json:"completed"`
	Error     string          `json:"error,omitempty"`
}

// Tracer provides traceroute functionality.
type Tracer struct {
	timeout    time.Duration
	maxHops    int
	retries    int
	resolvePtr bool
}

// HopCallback is called for each hop discovered during streaming traceroute.
// The callback receives the hop info and the current result state.
// Return false to stop the traceroute.
type HopCallback func(hop TracerouteHop, result *TracerouteResult) bool

// NewTracer creates a new Tracer instance.
func NewTracer(timeout time.Duration, maxHops int) *Tracer {
	if timeout == 0 {
		timeout = 1 * time.Second
	}
	if maxHops <= 0 || maxHops > maxAllowedHops {
		maxHops = defaultMaxHops
	}
	return &Tracer{
		timeout:    timeout,
		maxHops:    maxHops,
		retries:    1,
		resolvePtr: false,
	}
}

// NewTracerWithPTR creates a Tracer with reverse DNS lookups enabled.
func NewTracerWithPTR(timeout time.Duration, maxHops int) *Tracer {
	t := NewTracer(timeout, maxHops)
	t.resolvePtr = true
	return t
}

// resolveIPv4Windows resolves a target hostname to its first IPv4 address.
func resolveIPv4Windows(target string) (net.IP, error) {
	ctx, cancel := context.WithTimeout(context.Background(), traceDNSResolveTimeoutS*time.Second)
	defer cancel()
	resolver := &net.Resolver{}
	ips, err := resolver.LookupIP(ctx, "ip", target)
	if err != nil {
		return nil, fmt.Errorf("failed to resolve target: %w", err)
	}
	if len(ips) == 0 {
		return nil, errors.New("failed to resolve target: no addresses found")
	}
	for _, ip := range ips {
		if ip4 := ip.To4(); ip4 != nil {
			return ip4, nil
		}
	}
	return nil, errors.New("no IPv4 address found for target")
}

// resolveHostname performs a reverse DNS lookup if PTR resolution is enabled.
func (t *Tracer) resolveHostname(ip string) string {
	if !t.resolvePtr {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), tracePTRResolveTimeoutS*time.Second)
	defer cancel()
	resolver := &net.Resolver{}
	if names, err := resolver.LookupAddr(ctx, ip); err == nil && len(names) > 0 {
		return strings.TrimSuffix(names[0], ".")
	}
	return ""
}

// TraceFlow reports that this platform cannot hold a trace's flow identifier
// fixed: the ICMP API the Windows tracer uses picks its own, so the attempts
// DiscoverPaths compares would not differ in the field a load balancer hashes.
func TraceFlow(_ context.Context, _ string, _, _ int, _ time.Duration) (*TracerouteResult, error) {
	return nil, ErrMultiPathUnsupported
}

// TraceICMP performs an ICMP-based traceroute.
func (t *Tracer) TraceICMP(ctx context.Context, target string) *TracerouteResult {
	return t.TraceICMPStreaming(ctx, target, nil)
}

// TraceICMPStreaming performs an ICMP-based traceroute with per-hop callbacks.
func (t *Tracer) TraceICMPStreaming(ctx context.Context, target string, onHop HopCallback) *TracerouteResult {
	result := &TracerouteResult{Target: target, Protocol: "icmp", Hops: []TracerouteHop{}}
	ip, err := resolveIPv4Windows(target)
	if err != nil {
		result.Error = err.Error()
		return result
	}
	to := netip.AddrFrom4([net.IPv4len]byte(ip))
	result.TargetIP = to.String()

	for ttl := 1; ttl <= t.maxHops; ttl++ {
		if ctx.Err() != nil {
			result.Error = "traceroute cancelled"
			return result
		}
		hop, last, hopErr := t.echoHop(to, ttl)
		if hopErr != nil {
			result.Error = hopErr.Error()
			return result
		}
		result.Hops = append(result.Hops, hop)
		result.Completed = last && hop.IP == result.TargetIP
		if (onHop != nil && !onHop(hop, result)) || last {
			return result
		}
	}
	return result
}

// echoHop asks who is ttl hops away, and reports whether the trace ends there.
// An error means that Windows did not send the request.
func (t *Tracer) echoHop(to netip.Addr, ttl int) (TracerouteHop, bool, error) {
	hop := TracerouteHop{TTL: ttl, State: hopStateTimeout}
	for range t.retries {
		start := time.Now()
		answer, err := winnet.SendEcho(to, ttl, t.timeout)
		if errors.Is(err, winnet.ErrNoEcho) {
			continue
		}
		if err != nil {
			return hop, false, noRoute(err)
		}
		hop.RTT = time.Since(start)
		hop.IP = answer.From.String()
		hop.Hostname = t.resolveHostname(hop.IP)
		switch {
		case answer.Status == winnet.EchoReply:
			hop.State = hopStateReply
			return hop, true, nil
		case answer.Status == winnet.EchoExpired:
			hop.State = hopStateReply
		case answer.Status.Unreachable() && answer.From == to:
			hop.State = hopStateReply
			return hop, true, nil
		case answer.Status.Unreachable():
			hop.State = hopStateUnreachable
			return hop, true, nil
		default:
			hop.State = hopStateError
		}
		return hop, false, nil
	}
	return hop, false, nil
}

// noRoute names a missing route in the words the API explains: Windows' own
// text is in the language of the system.
func noRoute(err error) error {
	if errors.Is(err, windows.ERROR_NETWORK_UNREACHABLE) || errors.Is(err, windows.ERROR_HOST_UNREACHABLE) {
		return errors.New("no route to host")
	}
	return err
}

// errOnlyICMP: Windows does not tell a program which router answered its TCP or
// UDP probe, so these two are not offered (capabilities.TracerouteTCPUDP).
const errOnlyICMP = "TCP and UDP traceroute are not available on Windows; use ICMP"

// TraceUDP reports that this platform has no UDP traceroute.
func (t *Tracer) TraceUDP(_ context.Context, target string, port int) *TracerouteResult {
	return &TracerouteResult{Target: target, Protocol: "udp", Port: port, Hops: []TracerouteHop{}, Error: errOnlyICMP}
}

// TraceTCP reports that this platform has no TCP traceroute.
func (t *Tracer) TraceTCP(_ context.Context, target string, port int) *TracerouteResult {
	return &TracerouteResult{Target: target, Protocol: "tcp", Port: port, Hops: []TracerouteHop{}, Error: errOnlyICMP}
}
