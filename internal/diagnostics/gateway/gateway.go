package gateway

// Implements ICMP-based ping tests to verify gateway connectivity, measure round-trip times,
// and detect gateway availability issues. Supports sequential and continuous gateway monitoring.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
)

// Status represents the status of a gateway ping operation.
type Status string

// Gateway ping status constants.
const (
	StatusSuccess Status = "success"
	StatusWarning Status = "warning"
	StatusError   Status = "error"
	StatusUnknown Status = "unknown"
)

// Source names where a detected gateway address came from, so the operator
// can tell a router the kernel routes through from one a DHCP lease names.
type Source string

// Gateway source constants.
const (
	// SourceRoute is the next hop of a default route in this host's routing
	// table.
	SourceRoute Source = "route"
	// SourceLease is the router option of the interface's DHCP lease, used
	// when the kernel installed no default route over the interface.
	SourceLease Source = "lease"
)

// ErrNoGateway reports that detection found no gateway: the host has no
// default route of the family asked for or, for a selected interface, neither
// a default route over it nor a DHCP lease naming a router. It is an answer,
// not a failed read, and every detector returns it in place of an empty
// address.
var ErrNoGateway = errors.New("no gateway")

// Why a ping has no answer, where the network gave no error of its own.
var (
	ErrNoReply    = errors.New("ping timeout")
	ErrBadAddress = errors.New("invalid gateway address")
	ErrNoPinger   = errors.New("ICMP pinger unavailable - requires CAP_NET_RAW")

	errNotConfigured = errors.New("no gateway configured")
)

// Route families as RouteInfo.Family spells them.
const (
	familyIPv4 = "inet"
	familyIPv6 = "inet6"
)

// Time conversion and threshold constants.
const (
	// microsecondsPerMillisecond is the number of microseconds in one millisecond,
	// used for converting [time.Duration.Microseconds]() to milliseconds.
	microsecondsPerMillisecond = 1000.0

	// pingIntervalDelay is the delay between consecutive ping packets
	// to avoid flooding the network and allow for accurate timing measurements.
	pingIntervalDelay = 200 * time.Millisecond

	// defaultWarningLatencyMs is the default latency threshold (in ms) for warning status.
	defaultWarningLatencyMs = 50

	// defaultCriticalLatencyMs is the default latency threshold (in ms) for critical status.
	defaultCriticalLatencyMs = 200

	// defaultLossWarningPercent is the default packet loss percentage for warning status.
	defaultLossWarningPercent = 5.0

	// defaultLossCriticalPercent is the default packet loss percentage for critical status.
	defaultLossCriticalPercent = 20.0

	// defaultPingCount is the number of ping probes sent per test cycle.
	defaultPingCount = 3

	// defaultPingTimeoutSec is the timeout in seconds for each ping probe.
	defaultPingTimeoutSec = 2

	// percentMultiplier converts a ratio to percentage (0-100 scale).
	percentMultiplier = 100
)

// PingResult contains the result of a single ping.
type PingResult struct {
	Sequence int           `json:"sequence"`
	Time     time.Duration `json:"time"`
	TimeMs   float64       `json:"timeMs"`
	Success  bool          `json:"success"`
	Error    string        `json:"error,omitempty"`
	Err      error         `json:"-"` // what Error says
}

// fail records err as the ping's result.
func (r *PingResult) fail(err error) *PingResult {
	r.Success, r.Error, r.Err = false, err.Error(), err
	return r
}

// PingStats contains aggregated ping statistics.
type PingStats struct {
	Gateway     string       `json:"gateway"`
	Source      Source       `json:"source,omitempty"`
	Sent        int          `json:"sent"`
	Received    int          `json:"received"`
	Lost        int          `json:"lost"`
	LossPercent float64      `json:"lossPercent"`
	MinTime     float64      `json:"minTime"`  // ms
	MaxTime     float64      `json:"maxTime"`  // ms
	AvgTime     float64      `json:"avgTime"`  // ms
	LastTime    float64      `json:"lastTime"` // ms
	Status      Status       `json:"status"`
	Reachable   bool         `json:"reachable"`
	Results     []PingResult `json:"results,omitempty"`
	LastUpdated time.Time    `json:"lastUpdated"`
	IPv6        *PingStats   `json:"ipv6,omitempty"` // IPv6 gateway stats
}

// Thresholds defines timing thresholds for gateway ping.
type Thresholds struct {
	Warning  time.Duration // Latency threshold for warning
	Critical time.Duration // Latency threshold for error
	LossWarn float64       // Packet loss % threshold for warning
	LossCrit float64       // Packet loss % threshold for error
}

// DefaultThresholds returns reasonable default thresholds.
func DefaultThresholds() Thresholds {
	return Thresholds{
		Warning:  defaultWarningLatencyMs * time.Millisecond,
		Critical: defaultCriticalLatencyMs * time.Millisecond,
		LossWarn: defaultLossWarningPercent,
		LossCrit: defaultLossCriticalPercent,
	}
}

// Tester performs gateway ping tests.
type Tester struct {
	gateway     string
	source      Source
	thresholds  Thresholds
	pingCount   int
	pingTimeout time.Duration
	stats       *PingStats
	mu          sync.RWMutex
	running     bool
	stop        context.CancelFunc // ends the background test, set while running
	// wg tracks the background StartContinuous goroutine so StopContinuous can
	// block until it has actually returned, instead of merely signaling it to
	// stop. Without this, StopContinuous could return while the goroutine was
	// still mid-callback, racing any state the callback touches (observed as
	// an intermittent `go test -race` failure in TestStartContinuousCallback).
	wg sync.WaitGroup
	// pinger and pinger6 are the ICMPv4 and ICMPv6 pingers, each nil when its
	// socket could not be opened. The gateway's family picks one.
	pinger  *enumerate.ICMPPinger
	pinger6 *enumerate.ICMPPinger
	// iface is the interface the operator selected. Detection is scoped to it
	// so the tester cannot report another link's gateway (#2690); empty means
	// no selection, and detection stays system-wide.
	iface   string
	routing routingReader
}

// NewTester creates a new gateway tester.
func NewTester(thresholds Thresholds) *Tester {
	t := &Tester{
		thresholds:  thresholds,
		pingCount:   defaultPingCount,
		pingTimeout: defaultPingTimeoutSec * time.Second,
		stats:       &PingStats{Status: StatusUnknown},
		routing:     systemRouting(),
	}

	// Try to create the ICMP pingers. Raw needs CAP_NET_RAW or root; each constructor
	// falls back to the unprivileged datagram socket where it can (seed#2629).
	if pinger, err := enumerate.NewICMPPinger(t.pingTimeout); err == nil {
		t.pinger = pinger
	}
	if pinger6, err := enumerate.NewICMPv6Pinger(t.pingTimeout); err == nil {
		t.pinger6 = pinger6
	}

	return t
}

// NewTesterForInterface creates a tester whose detection is scoped to iface,
// the way the other per-interface diagnostics take the active interface at
// construction. An empty name keeps the system-wide answer, which is right
// when nothing has been selected yet.
//
// Callers pass the configured interface rather than a network manager's view
// of it: startup resolves the configured name against the host and writes the
// interface it settled on back to the config before the server is built, and
// NewServer tolerates a nil manager, so reading one here would segfault a
// hand-built server for a value that is already correct.
func NewTesterForInterface(thresholds Thresholds, iface string) *Tester {
	t := NewTester(thresholds)
	t.SetInterface(iface)
	return t
}

// SetGateway updates the gateway address to ping. An address given here was
// not detected, so it carries no Source.
func (t *Tester) SetGateway(gateway string) {
	t.setGateway(gateway, "")
}

func (t *Tester) setGateway(gateway string, source Source) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.gateway = gateway
	t.source = source
}

// SetInterface scopes detection to the interface the operator selected.
//
// A gateway detected for the previous interface is dropped, because it is the
// answer to a different question: the Network page showed the system default
// route's gateway while the active interface was another one, then pinged it
// and reported 100 % loss as a fault of the selected link (#2690).
func (t *Tester) SetInterface(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.iface == name {
		return
	}
	t.iface = name
	t.gateway = ""
	t.source = ""
	// The cached stats describe the previous interface's gateway, and
	// collectGatewayData serves them straight to the card — leaving them would
	// show the old router's loss under the new interface until the next tick,
	// which is the defect this scoping exists to remove.
	t.stats = &PingStats{Status: StatusUnknown}
}

// GetInterface returns the interface detection is scoped to.
func (t *Tester) GetInterface() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.iface
}

// GetGateway returns the current gateway address.
func (t *Tester) GetGateway() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.gateway
}

// GetStats returns the current ping statistics.
func (t *Tester) GetStats() *PingStats {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if t.stats == nil {
		return &PingStats{Status: StatusUnknown}
	}
	// Return a copy
	statsCopy := *t.stats
	return &statsCopy
}

// DetectGateway returns the next hop of the host's IPv4 default route, or
// ErrNoGateway when there is none.
func DetectGateway() (string, error) {
	return detectGatewayPlatform()
}

// routingReader holds the reads the interface-scoping rule needs. The Tester
// carries one so the rule can be exercised without a host whose routing table
// and leases happen to say the right thing; production is always built from
// systemRouting.
type routingReader struct {
	routes            func() ([]RouteInfo, error)
	systemGateway     func() (string, error)
	systemGatewayIPv6 func() (string, error)
	leaseRouter       func(iface string) (string, error)
}

func systemRouting() routingReader {
	return routingReader{
		routes:            GetAllRoutes,
		systemGateway:     DetectGateway,
		systemGatewayIPv6: DetectGatewayIPv6,
		leaseRouter:       leaseRouter,
	}
}

// gatewayForInterface returns the IPv4 gateway reachable over iface and where
// it came from.
//
// A default route over iface wins: it is the router the kernel actually sends
// through. Without one, the router option of iface's DHCP lease is the next
// best answer — a lease can name a router the kernel installed no default
// route for — and it is labelled as such. Neither means iface has no gateway
// of its own, which is reported as ErrNoGateway rather than borrowing the
// system default, the answer that showed a Wi-Fi gateway at 100 % loss for a
// probe pinned to a virtual link (#2690, #2759). An empty iface means no
// selection and keeps the system answer.
func (r routingReader) gatewayForInterface(iface string) (string, Source, error) {
	if iface == "" {
		gw, err := r.systemGateway()
		return gw, SourceRoute, err
	}

	routes, err := r.routes()
	if err != nil {
		return "", "", fmt.Errorf("routing table: %w", err)
	}
	if gw := defaultGatewayOn(routes, iface, familyIPv4); gw != "" {
		return gw, SourceRoute, nil
	}

	gw, err := r.leaseRouter(iface)
	if err != nil {
		return "", "", fmt.Errorf("DHCP lease on %s: %w", iface, err)
	}
	if gw == "" {
		return "", "", ErrNoGateway
	}
	return gw, SourceLease, nil
}

// ipv6GatewayForInterface returns the IPv6 gateway reachable over iface. Only
// the routing table can name one: DHCPv6 has no router option, and the router
// advertisements that do name routers are what install the default route.
func (r routingReader) ipv6GatewayForInterface(iface string) (string, error) {
	if iface == "" {
		return r.systemGatewayIPv6()
	}

	routes, err := r.routes()
	if err != nil {
		return "", fmt.Errorf("routing table: %w", err)
	}
	if gw := defaultGatewayOn(routes, iface, familyIPv6); gw != "" {
		return gw, nil
	}
	return "", ErrNoGateway
}

// defaultGatewayOn returns the next hop of a default route of family over
// iface, or "" when iface carries none. Of several IPv6 default routes a
// global next hop is preferred over a link-local one, as the system-wide
// detection does.
func defaultGatewayOn(routes []RouteInfo, iface, family string) string {
	var linkLocal string
	for i := range routes {
		route := &routes[i]
		if route.Family != family || route.Interface != iface || route.Prefix != 0 || route.Gateway == "" {
			continue
		}
		dst := net.ParseIP(route.Destination)
		gw := net.ParseIP(route.Gateway)
		if dst == nil || !dst.IsUnspecified() || gw == nil {
			continue
		}
		if !gw.IsLinkLocalUnicast() {
			return route.Gateway
		}
		if linkLocal == "" {
			linkLocal = withZone(route.Gateway, iface)
		}
	}
	return linkLocal
}

// withZone qualifies a link-local IPv6 gateway with the interface its route
// leaves by ("fe80::1%eth0"). Every link has its own fe80::/10, so the bare
// address names no particular router: an echo sent to it never reaches the
// one the default route points at (seed#3251). Any other address is returned
// as it is.
func withZone(gateway, iface string) string {
	addr, err := netip.ParseAddr(gateway)
	if err != nil || !addr.Is6() || !addr.IsLinkLocalUnicast() || addr.Zone() != "" || iface == "" {
		return gateway
	}
	return addr.WithZone(iface).String()
}

// leaseRouter returns the router option of iface's current DHCP lease.
func leaseRouter(iface string) (string, error) {
	lease, err := dhcp.CurrentLease(iface)
	return routerOfLease(lease, err, time.Now())
}

// routerOfLease returns the router a lease read names, or "" when the
// interface holds no lease, the lease names no router, or the lease has
// expired — a dhclient lease file outlives its lease, and a router it named
// then is not this interface's gateway now. Any other read failure is
// returned rather than reported as an absence.
func routerOfLease(lease *dhcp.LeaseInfo, err error, now time.Time) (string, error) {
	if noLease := (*dhcp.InterfaceError)(nil); errors.As(err, &noLease) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !lease.Expiry.IsZero() && lease.Expiry.Before(now) {
		return "", nil
	}
	return lease.Gateway, nil
}

// DetectGatewayForInterface returns the IPv4 gateway reachable over iface.
func DetectGatewayForInterface(iface string) (string, error) {
	gw, _, err := systemRouting().gatewayForInterface(iface)
	return gw, err
}

// DetectGatewayIPv6ForInterface returns the IPv6 gateway reachable over iface,
// or the system default when iface is empty; ErrNoGateway when there is none.
func DetectGatewayIPv6ForInterface(iface string) (string, error) {
	return systemRouting().ipv6GatewayForInterface(iface)
}

// DetectGatewayIPv6 returns the next hop of the host's IPv6 default route, or
// ErrNoGateway when there is none.
func DetectGatewayIPv6() (string, error) {
	return detectGatewayIPv6Platform()
}

// Ping performs a single ping to the gateway using raw ICMP sockets.
func (t *Tester) Ping(ctx context.Context) *PingResult {
	t.mu.RLock()
	gateway := t.gateway
	timeout := t.pingTimeout
	pinger, pinger6 := t.pinger, t.pinger6
	t.mu.RUnlock()

	if gateway == "" {
		return (&PingResult{}).fail(errNotConfigured)
	}

	result := &PingResult{
		Sequence: 1,
	}

	addr, err := netip.ParseAddr(gateway)
	if err != nil {
		return result.fail(ErrBadAddress)
	}
	if addr.Unmap().Is6() {
		pinger = pinger6
	}

	// Fallback: pinger unavailable (no CAP_NET_RAW)
	if pinger == nil {
		return result.fail(ErrNoPinger)
	}

	// Use raw ICMP pinger
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	pingResult := pinger.Ping(ctx, gateway)
	if !pingResult.Reachable {
		return result.fail(pingError(pingResult.Error))
	}

	result.Success = true
	result.Time = pingResult.RTT
	result.TimeMs = float64(pingResult.RTT.Microseconds()) / microsecondsPerMillisecond
	return result
}

// pingError is why a ping got no answer; silence has no error of its own.
func pingError(err error) error {
	return cmp.Or(err, ErrNoReply)
}

// Test performs a complete ping test with multiple packets. It returns nil as
// soon as ctx ends: a test that was cut off says nothing about the gateway.
func (t *Tester) Test(ctx context.Context) *PingStats {
	t.mu.RLock()
	gateway := t.gateway
	source := t.source
	count := t.pingCount
	iface := t.iface
	routing := t.routing
	t.mu.RUnlock()

	stats := &PingStats{
		Gateway:     gateway,
		Source:      source,
		Sent:        0,
		Received:    0,
		Lost:        0,
		LastUpdated: time.Now(),
	}

	if gateway == "" {
		// Try to detect gateway
		detected, detectedSource, err := routing.gatewayForInterface(iface)
		if err == nil {
			t.setGateway(detected, detectedSource)
			gateway = detected
			stats.Gateway = gateway
			stats.Source = detectedSource
		} else {
			stats.Status = StatusError
			stats.Reachable = false
			t.mu.Lock()
			t.stats = stats
			t.mu.Unlock()
			return stats
		}
	}

	var totalTime float64
	var minTime, maxTime float64 = -1, 0

	results, whole := t.pingTimes(ctx, count)
	if !whole {
		return nil
	}
	stats.Results = results
	for _, result := range results {
		stats.Sent++
		if !result.Success {
			stats.Lost++
			continue
		}
		stats.Received++
		totalTime += result.TimeMs
		if minTime < 0 || result.TimeMs < minTime {
			minTime = result.TimeMs
		}
		maxTime = max(maxTime, result.TimeMs)
		stats.LastTime = result.TimeMs
	}

	// Calculate statistics
	if stats.Received > 0 {
		stats.AvgTime = totalTime / float64(stats.Received)
		stats.MinTime = minTime
		stats.MaxTime = maxTime
		stats.Reachable = true
	}

	if stats.Sent > 0 {
		stats.LossPercent = float64(stats.Lost) / float64(stats.Sent) * percentMultiplier
	}

	// Determine status
	stats.Status = t.determineStatus(stats)

	// Store stats
	t.mu.Lock()
	t.stats = stats
	t.mu.Unlock()

	return stats
}

// pingTimes pings the gateway count times, with a pause between two pings, and
// reports whether ctx let it finish.
func (t *Tester) pingTimes(ctx context.Context, count int) ([]PingResult, bool) {
	results := make([]PingResult, 0, count)
	for i := range count {
		if i > 0 {
			select {
			case <-ctx.Done():
			case <-time.After(pingIntervalDelay):
			}
		}
		result := t.Ping(ctx)
		if ctx.Err() != nil {
			return nil, false
		}
		result.Sequence = i + 1
		results = append(results, *result)
	}
	return results, true
}

// determineStatus calculates the overall status based on thresholds.
func (t *Tester) determineStatus(stats *PingStats) Status {
	if !stats.Reachable || stats.Received == 0 {
		return StatusError
	}

	// Check packet loss first
	if stats.LossPercent >= t.thresholds.LossCrit {
		return StatusError
	}
	if stats.LossPercent >= t.thresholds.LossWarn {
		return StatusWarning
	}

	// Check latency
	avgDuration := time.Duration(stats.AvgTime * float64(time.Millisecond))
	if avgDuration >= t.thresholds.Critical {
		return StatusError
	}
	if avgDuration >= t.thresholds.Warning {
		return StatusWarning
	}

	return StatusSuccess
}

// StartContinuous starts continuous ping testing in the background.
func (t *Tester) StartContinuous(interval time.Duration, callback func(*PingStats)) {
	t.mu.Lock()
	if t.running {
		t.mu.Unlock()
		return
	}
	t.running = true
	ctx, stop := context.WithCancel(context.Background())
	t.stop = stop
	t.wg.Add(1)
	t.mu.Unlock()

	go func() {
		defer t.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		for {
			stats := t.Test(ctx)
			if stats != nil && callback != nil {
				callback(stats)
			}
			select {
			case <-ticker.C:
			case <-ctx.Done():
				return
			}
		}
	}()
}

// StopContinuous stops continuous ping testing and blocks until the
// background goroutine has fully returned, so any state its callback wrote is
// safely visible to the caller once StopContinuous returns.
func (t *Tester) StopContinuous() {
	t.mu.Lock()
	if !t.running {
		t.mu.Unlock()
		return
	}
	t.stop()
	t.running = false
	t.mu.Unlock()

	// Wait outside the lock: the goroutine's own Test() calls may need t.mu,
	// so holding it here while waiting would deadlock.
	t.wg.Wait()
}

// Close closes the tester and releases resources.
func (t *Tester) Close() {
	t.StopContinuous()
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, pinger := range []**enumerate.ICMPPinger{&t.pinger, &t.pinger6} {
		if *pinger != nil {
			_ = (*pinger).Close()
			*pinger = nil
		}
	}
}

// IsRunning returns whether continuous testing is active.
func (t *Tester) IsRunning() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.running
}
