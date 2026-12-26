package enumerate

// ICMP ping support enables active probing of devices to verify reachability,
// measure latency, and identify responsive hosts on the network. Supports both
// sequential pinging and broadcast ping sweeps for network enumeration.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

const (
	// Default values.
	defaultTimeout = 1 * time.Second

	// protocolICMPv6 is the ICMPv6 protocol number.
	protocolICMPv6 = 58

	maxPacketSize = 1500

	// TTL-based OS detection results.
	ttlOSUnknown       = "Unknown"
	ttlOSLinuxMacOS    = "Linux/macOS"
	ttlOSWindows       = "Windows"
	ttlOSNetworkDevice = "Network Device"

	// TTL threshold values for OS detection.
	icmpTTLLinux   = 64  // Default TTL for Linux/macOS systems
	icmpTTLWindows = 128 // Default TTL for Windows systems
	icmpTTLNetwork = 255 // Default TTL for network devices

	// Default sweep configuration values.
	defaultSweepWorkers    = 50 // Number of concurrent workers for default sweep
	politeSweepWorkers     = 10 // Number of concurrent workers for polite sweep
	politeSweepJitterMinMs = 10 // Minimum jitter delay in milliseconds
	politeSweepJitterMaxMs = 50 // Maximum jitter delay in milliseconds
)

// PingResult contains the result of a single ICMP ping.
type PingResult struct {
	IP        string
	Reachable bool
	TTL       int
	RTT       time.Duration
	Error     error
}

// SweepConfig configures ping sweep behavior.
type SweepConfig struct {
	Workers   int           // Number of concurrent workers (default: 50)
	JitterMin time.Duration // Minimum jitter delay between pings (default: 0)
	JitterMax time.Duration // Maximum jitter delay between pings (default: 0)
}

// DefaultSweepConfig returns conservative defaults for network scanning.
func DefaultSweepConfig() *SweepConfig {
	return &SweepConfig{
		Workers:   defaultSweepWorkers,
		JitterMin: 0,
		JitterMax: 0,
	}
}

// PoliteSweepConfig returns IDS-friendly settings with jitter.
func PoliteSweepConfig() *SweepConfig {
	return &SweepConfig{
		Workers:   politeSweepWorkers,
		JitterMin: politeSweepJitterMinMs * time.Millisecond,
		JitterMax: politeSweepJitterMaxMs * time.Millisecond,
	}
}

// NewICMPPinger creates an ICMPv4 pinger. It prefers a raw socket and falls
// back to the unprivileged datagram socket where raw is refused (seed#2629).
// Requires root privileges or CAP_NET_RAW capability on Linux.
func NewICMPPinger(timeout time.Duration) (*ICMPPinger, error) {
	return newICMPPinger(timeout, false, nil)
}

// NewICMPv6Pinger creates an ICMPv6 pinger, with the same raw-then-datagram
// fallback: Linux's net.ipv4.ping_group_range governs the datagram socket of
// both families. Targets may carry a zone ("fe80::1%eth0"), which a
// link-local address needs to leave the host (seed#3251).
func NewICMPv6Pinger(timeout time.Duration) (*ICMPPinger, error) {
	return newICMPPinger(timeout, true, nil)
}

// NewICMPPingerOn creates a pinger of the given family whose echoes leave
// through iface whatever the host's routing says, so a target answers only if
// it is reachable over that link.
//
// Two mechanisms, because the platforms differ. The socket is bound to the
// interface's own address, which is enough on Windows (strong host model).
// Linux and macOS route a packet by destination whatever its source, so each
// echo also names the interface in its packet-info control message.
func NewICMPPingerOn(timeout time.Duration, ipv6Family bool, iface *net.Interface) (*ICMPPinger, error) {
	return newICMPPinger(timeout, ipv6Family, iface)
}

// interfaceAddress returns iface's source address for the requested family.
func interfaceAddress(iface *net.Interface, ipv6Family bool) (string, error) {
	addrs, err := iface.Addrs()
	if err != nil {
		return "", fmt.Errorf("read %s addresses: %w", iface.Name, err)
	}
	return sourceAddress(iface.Name, addrs, ipv6Family)
}

// sourceAddress picks the first address of the requested family, preferring
// one usable beyond the link: a link-local source cannot carry an echo to the
// internet.
func sourceAddress(name string, addrs []net.Addr, ipv6Family bool) (string, error) {
	var linkLocal string
	for _, a := range addrs {
		prefix, err := netip.ParsePrefix(a.String())
		if err != nil {
			continue
		}
		addr := prefix.Addr()
		if addr.Is4() == ipv6Family {
			continue
		}
		if !addr.IsLinkLocalUnicast() {
			return addr.String(), nil
		}
		if linkLocal == "" {
			linkLocal = addr.WithZone(name).String()
		}
	}
	if linkLocal != "" {
		return linkLocal, nil
	}
	family := "IPv4"
	if ipv6Family {
		family = "IPv6"
	}
	return "", fmt.Errorf("%s has no %s address", name, family)
}

// target parses ipStr, zone included, and checks it belongs to the pinger's
// family; an IPv4-mapped IPv6 address counts as IPv4, as [net.ParseIP] had it.
func (p *ICMPPinger) target(ipStr string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return netip.Addr{}, &net.ParseError{Type: "IP address", Text: ipStr}
	}
	if addr.Is4In6() {
		addr = addr.Unmap()
	}
	if addr.Is6() != p.ipv6 {
		return netip.Addr{}, &net.AddrError{Err: "address family does not match the pinger", Addr: ipStr}
	}
	return addr, nil
}

// PingSweep pings multiple hosts concurrently and returns results.
// For IDS-aware scanning with jitter, use PingSweepWithConfig.
func (p *ICMPPinger) PingSweep(ctx context.Context, ips []net.IP, workers int) []PingResult {
	cfg := DefaultSweepConfig()
	if workers > 0 {
		cfg.Workers = workers
	}
	return p.PingSweepWithConfig(ctx, ips, cfg)
}

// normalizeSweepConfig returns a valid sweep configuration with defaults applied.
func normalizeSweepConfig(cfg *SweepConfig) *SweepConfig {
	if cfg == nil {
		return DefaultSweepConfig()
	}
	normalized := *cfg
	if normalized.Workers <= 0 {
		normalized.Workers = 50
	}
	return &normalized
}

// createWorkChannel creates and populates a buffered channel with work indices.
func createWorkChannel(count int) chan int {
	work := make(chan int, count)
	for i := range count {
		work <- i
	}
	close(work)
	return work
}

// calculateJitter computes a random jitter duration within the configured range.
func calculateJitter(cfg *SweepConfig) time.Duration {
	span := int64(cfg.JitterMax - cfg.JitterMin)
	if span <= 0 {
		return cfg.JitterMin
	}
	n, err := rand.Int(rand.Reader, big.NewInt(span))
	if err != nil {
		// crypto/rand does not fail on any supported platform; the minimum
		// jitter still spaces the probes, it only loses the randomisation.
		return cfg.JitterMin
	}
	return cfg.JitterMin + time.Duration(n.Int64())
}

// applyJitterDelay waits for the jitter duration, respecting context cancellation.
// Returns true if the context was cancelled during the wait.
func applyJitterDelay(ctx context.Context, cfg *SweepConfig) bool {
	if cfg.JitterMax <= 0 {
		return false
	}

	jitter := calculateJitter(cfg)
	select {
	case <-ctx.Done():
		return true
	case <-time.After(jitter):
		return false
	}
}

// sweepWorkerState holds the shared state for sweep workers.
type sweepWorkerState struct {
	results   []PingResult
	resultsMu *sync.Mutex
	ips       []net.IP
	cfg       *SweepConfig
}

// runSweepWorker processes work items from the channel, pinging each IP.
func (p *ICMPPinger) runSweepWorker(ctx context.Context, work <-chan int, state *sweepWorkerState) {
	for idx := range work {
		if ctx.Err() != nil {
			return
		}

		result := p.Ping(ctx, state.ips[idx].String())

		state.resultsMu.Lock()
		state.results[idx] = result
		state.resultsMu.Unlock()

		if applyJitterDelay(ctx, state.cfg) {
			return
		}
	}
}

// countReachable counts the number of reachable hosts in the results.
func countReachable(results []PingResult) int {
	count := 0
	for _, r := range results {
		if r.Reachable {
			count++
		}
	}
	return count
}

// PingSweepWithConfig pings multiple hosts with configurable jitter for IDS-aware scanning.
func (p *ICMPPinger) PingSweepWithConfig(
	ctx context.Context,
	ips []net.IP,
	cfg *SweepConfig,
) []PingResult {
	cfg = normalizeSweepConfig(cfg)

	state := &sweepWorkerState{
		results:   make([]PingResult, len(ips)),
		resultsMu: &sync.Mutex{},
		ips:       ips,
		cfg:       cfg,
	}

	work := createWorkChannel(len(ips))

	var wg sync.WaitGroup
	wg.Add(cfg.Workers)

	for range cfg.Workers {
		go func() {
			defer wg.Done()
			p.runSweepWorker(ctx, work, state)
		}()
	}

	wg.Wait()

	logging.GetLogger().InfoContext(ctx, "Ping sweep complete",
		"reachable", countReachable(state.results),
		"total", len(ips))

	return state.results
}

// PingSweepReachable is a convenience method that returns only reachable hosts.
func (p *ICMPPinger) PingSweepReachable(
	ctx context.Context,
	ips []net.IP,
	workers int,
) []PingResult {
	all := p.PingSweep(ctx, ips, workers)
	reachable := make([]PingResult, 0, len(all))
	for _, r := range all {
		if r.Reachable {
			reachable = append(reachable, r)
		}
	}
	return reachable
}

// TTLToOS attempts to guess the operating system based on TTL value.
// Returns the OS name or "Unknown" if TTL doesn't match known patterns.
func TTLToOS(ttl int) string {
	switch {
	case ttl <= 0:
		return ttlOSUnknown
	case ttl <= icmpTTLLinux:
		return ttlOSLinuxMacOS
	case ttl <= icmpTTLWindows:
		return ttlOSWindows
	case ttl <= icmpTTLNetwork:
		return ttlOSNetworkDevice
	default:
		return ttlOSUnknown
	}
}

// ErrICMPPrivileges is returned when raw ICMP socket privileges are unavailable.
var ErrICMPPrivileges = errors.New("raw ICMP socket privileges unavailable")

// CheckICMPPrivilegesWithMessage checks if the current process has privileges to use raw ICMP sockets.
// Returns nil if privileged, a descriptive error otherwise.
func CheckICMPPrivilegesWithMessage() error {
	if err := CheckICMPPrivileges(); err != nil {
		return fmt.Errorf(
			"%w: %w (run with sudo or grant CAP_NET_RAW capability)",
			ErrICMPPrivileges,
			err,
		)
	}
	return nil
}
