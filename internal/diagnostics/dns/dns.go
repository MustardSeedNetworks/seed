package dns

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/stopwatch"

	"github.com/MustardSeedNetworks/seed/internal/netif/egress"
)

// Status represents the status of a DNS operation.
type Status string

// DNS operation status constants.
const (
	StatusSuccess Status = "success"
	StatusWarning Status = "warning"
	StatusError   Status = "error"
)

// DNS timeout bounds for validation.
const (
	MinDNSTimeout = 100 * time.Millisecond
	MaxDNSTimeout = 30 * time.Second
)

// Default threshold values for DNS response times.
const (
	DefaultWarningThresholdMs  = 100 // milliseconds - response times above this trigger warning
	DefaultCriticalThresholdMs = 500 // milliseconds - response times above this trigger critical
)

// DefaultDialerTimeout is the default timeout for DNS dialer connections.
const DefaultDialerTimeout = 5 * time.Second

// ValidateDNSTimeout validates that a DNS timeout is within acceptable bounds.
func ValidateDNSTimeout(timeout time.Duration) error {
	if timeout < MinDNSTimeout || timeout > MaxDNSTimeout {
		return &TimeoutError{timeout, MinDNSTimeout, MaxDNSTimeout}
	}
	return nil
}

// TimeoutError represents an invalid timeout configuration.
type TimeoutError struct {
	Value time.Duration
	Min   time.Duration
	Max   time.Duration
}

func (e *TimeoutError) Error() string {
	return "DNS timeout " + e.Value.String() + " must be between " + e.Min.String() + " and " + e.Max.String()
}

// Outcome is what a lookup came back with. It is a code, not prose: the UI
// words it in the reader's language (#2844).
type Outcome string

// Lookup outcomes.
const (
	OutcomeResolved Outcome = "resolved"
	OutcomeNoRecord Outcome = "noRecord"
	OutcomeFailed   Outcome = "failed"
)

// LookupResult contains the result of a DNS lookup with timing.
type LookupResult struct {
	Outcome  Outcome       `json:"outcome"`
	Time     time.Duration `json:"time"`
	TimeMs   float64       `json:"timeMs"`
	Status   Status        `json:"status"`
	Error    string        `json:"error,omitempty"`
	Err      error         `json:"-"` // what Error says
	Resolved []string      `json:"resolved,omitempty"`
}

// ServerTestResult contains test results for a specific DNS server.
type ServerTestResult struct {
	Server      string        `json:"server"`
	Forward     *LookupResult `json:"forward"`     // IPv4 forward lookup (A record)
	ForwardIPv6 *LookupResult `json:"forwardIpv6"` // IPv6 forward lookup (AAAA record)
	Status      Status        `json:"status"`      // Overall status for this server
	AvgTimeMs   float64       `json:"avgTimeMs"`   // Average response time
}

// TestResult contains the complete DNS test results.
type TestResult struct {
	Server           string              `json:"server"`      // Empty: the system resolver answered
	Servers          []string            `json:"servers"`     // All configured DNS servers
	ServerScope      Scope               `json:"serverScope"` // Whose resolvers Servers describes
	TestHostname     string              `json:"testHostname"`
	Forward          *LookupResult       `json:"forward"`          // IPv4 forward lookup (A record)
	ForwardIPv6      *LookupResult       `json:"forwardIpv6"`      // IPv6 forward lookup (AAAA record)
	Reverse          *LookupResult       `json:"reverse"`          // Reverse lookup (PTR record)
	ReverseIPv6      *LookupResult       `json:"reverseIpv6"`      // IPv6 reverse lookup
	PerServerResults []*ServerTestResult `json:"perServerResults"` // Results for each DNS server
}

// Thresholds defines timing thresholds for DNS lookups.
type Thresholds struct {
	Warning  time.Duration
	Critical time.Duration
}

// DefaultThresholds returns reasonable default thresholds for DNS.
func DefaultThresholds() Thresholds {
	return Thresholds{
		Warning:  DefaultWarningThresholdMs * time.Millisecond,
		Critical: DefaultCriticalThresholdMs * time.Millisecond,
	}
}

// ConfiguredServer represents a user-configured DNS server.
type ConfiguredServer struct {
	Address string
	Enabled bool
}

// enabledServers returns the addresses of the enabled configured servers, in
// order, up to the limit limit returns; 0 or a nil limit is no limit.
func enabledServers(servers []ConfiguredServer, limit func() int) []string {
	n := 0
	if limit != nil {
		n = limit()
	}
	var out []string
	for _, cs := range servers {
		if n > 0 && len(out) == n {
			break
		}
		if cs.Enabled && cs.Address != "" {
			out = append(out, cs.Address)
		}
	}
	return out
}

// Tester performs DNS tests with timing.
type Tester struct {
	server            string
	testHostname      string
	thresholds        Thresholds
	resolver          *net.Resolver
	configuredServers []ConfiguredServer
	// configuredLimit is how many enabled configured servers Test offers; it
	// returns 0 for no limit. Nil is no limit.
	configuredLimit func() int
	// iface is the interface the operator selected. The resolvers shown and
	// tested are scoped to it (#2690); empty means no selection, and the
	// answer stays system-wide.
	iface     string
	resolvers resolverSource
	mu        sync.RWMutex
}

// NewTester creates a new DNS tester.
func NewTester(server, testHostname string, thresholds Thresholds) *Tester {
	t := &Tester{
		server:       server,
		testHostname: testHostname,
		thresholds:   thresholds,
		resolvers:    systemResolvers(),
		resolver:     resolverForServer(server, ""),
	}

	return t
}

// NewTesterForInterface creates a tester whose resolvers are scoped to iface,
// the way the gateway tester takes the active interface at construction. An
// empty name keeps the system-wide answer, which is right when nothing has
// been selected yet.
func NewTesterForInterface(server, testHostname string, thresholds Thresholds, iface string) *Tester {
	t := NewTester(server, testHostname, thresholds)
	t.SetInterface(iface)
	return t
}

// resolverForServer returns a resolver that dials server, or the system
// resolver when no server is named. A non-empty iface pins the queries to that
// interface, so they cannot leave through another link's route.
func resolverForServer(server, iface string) *net.Resolver {
	if server == "" {
		return net.DefaultResolver
	}
	// Capture the address in the closure so a later SetServer cannot race it.
	serverAddr := net.JoinHostPort(server, "53")
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			d := net.Dialer{Timeout: DefaultDialerTimeout, Control: egress.Control(iface)}
			return d.DialContext(ctx, "udp", serverAddr)
		},
	}
}

// SetInterface scopes the resolvers to the interface the operator selected.
func (t *Tester) SetInterface(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.iface = name
}

// GetInterface returns the interface the resolvers are scoped to.
func (t *Tester) GetInterface() string {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.iface
}

// SetTestHostname updates the hostname used for testing.
func (t *Tester) SetTestHostname(hostname string) {
	t.mu.Lock()
	t.testHostname = hostname
	t.mu.Unlock()
}

// SetServer updates the DNS server to use.
// Fixes #859: Lock held throughout entire resolver update via defer.
func (t *Tester) SetServer(server string) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.server = server
	t.resolver = resolverForServer(server, "")
}

// SetConfiguredServers updates the list of user-configured DNS servers.
func (t *Tester) SetConfiguredServers(servers []ConfiguredServer) {
	t.mu.Lock()
	t.configuredServers = servers
	t.mu.Unlock()
}

// SetConfiguredServerLimit caps how many enabled configured servers Test
// offers, read at each run so a limit that changes takes effect without a new
// server list. limit returns 0 for no limit.
func (t *Tester) SetConfiguredServerLimit(limit func() int) {
	t.mu.Lock()
	t.configuredLimit = limit
	t.mu.Unlock()
}

// getStatus determines status based on timing and thresholds.
func (t *Tester) getStatus(duration time.Duration, hasError bool) Status {
	t.mu.RLock()
	th := t.thresholds
	t.mu.RUnlock()
	return t.getStatusWith(th, duration, hasError)
}

// ForwardLookup performs a forward DNS lookup (hostname to IP) with timing.
func (t *Tester) ForwardLookup(ctx context.Context, hostname string) *LookupResult {
	t.mu.RLock()
	if hostname == "" {
		hostname = t.testHostname
	}
	resolver := t.resolver
	thresholds := t.thresholds
	t.mu.RUnlock()

	if hostname == "" {
		hostname = t.testHostname
	}

	start := stopwatch.Start()
	addrs, err := resolver.LookupHost(ctx, hostname)
	elapsed := start.Elapsed()

	result := &LookupResult{
		Time:   elapsed,
		TimeMs: milliseconds(elapsed),
	}

	if err != nil {
		result.Error, result.Err = err.Error(), err
		result.Outcome = OutcomeFailed
		result.Status = StatusError
		return result
	}

	if len(addrs) > 0 {
		result.Outcome = OutcomeResolved
		result.Resolved = addrs
	} else {
		result.Outcome = OutcomeNoRecord
	}
	result.Status = t.getStatusWith(thresholds, elapsed, false)

	return result
}

// milliseconds keeps the fraction: a resolver on the same network often answers in
// less than one millisecond.
func milliseconds(d time.Duration) float64 {
	return float64(d.Microseconds()) / float64(time.Millisecond/time.Microsecond)
}

func (t *Tester) getStatusWith(th Thresholds, duration time.Duration, hasError bool) Status {
	if hasError {
		return StatusError
	}
	if duration >= th.Critical {
		return StatusError
	}
	if duration >= th.Warning {
		return StatusWarning
	}
	return StatusSuccess
}

// forwardLookupIP performs a forward DNS lookup for the specified network type.
// network should be "ip4" for A records or "ip6" for AAAA records.
func (t *Tester) forwardLookupIP(
	ctx context.Context,
	hostname, network string,
) *LookupResult {
	t.mu.RLock()
	if hostname == "" {
		hostname = t.testHostname
	}
	resolver := t.resolver
	thresholds := t.thresholds
	t.mu.RUnlock()

	start := stopwatch.Start()
	addrs, err := resolver.LookupIP(ctx, network, hostname)
	elapsed := start.Elapsed()

	result := &LookupResult{
		Time:   elapsed,
		TimeMs: milliseconds(elapsed),
	}

	if err != nil {
		result.Error, result.Err = err.Error(), err
		result.Outcome = OutcomeNoRecord
		result.Status = StatusWarning
		return result
	}

	resolved := make([]string, 0, len(addrs))
	for _, addr := range addrs {
		resolved = append(resolved, addr.String())
	}

	if len(resolved) > 0 {
		result.Outcome = OutcomeResolved
		result.Resolved = resolved
	} else {
		result.Outcome = OutcomeNoRecord
		result.Status = StatusWarning
		return result
	}
	result.Status = t.getStatusWith(thresholds, elapsed, false)

	return result
}

// ForwardLookupIPv4 performs an IPv4-only forward DNS lookup (A record).
func (t *Tester) ForwardLookupIPv4(ctx context.Context, hostname string) *LookupResult {
	return t.forwardLookupIP(ctx, hostname, "ip4")
}

// ForwardLookupIPv6 performs an IPv6-only forward DNS lookup (AAAA record).
func (t *Tester) ForwardLookupIPv6(ctx context.Context, hostname string) *LookupResult {
	return t.forwardLookupIP(ctx, hostname, "ip6")
}

// ReverseLookup performs a reverse DNS lookup (IP to hostname) with timing.
func (t *Tester) ReverseLookup(ctx context.Context, ip string) *LookupResult {
	t.mu.RLock()
	resolver := t.resolver
	thresholds := t.thresholds
	t.mu.RUnlock()

	start := stopwatch.Start()
	names, err := resolver.LookupAddr(ctx, ip)
	elapsed := start.Elapsed()

	result := &LookupResult{
		Time:   elapsed,
		TimeMs: milliseconds(elapsed),
	}

	if err != nil {
		result.Error, result.Err = err.Error(), err
		result.Outcome = OutcomeFailed
		result.Status = StatusError
		return result
	}

	if len(names) > 0 {
		result.Outcome = OutcomeResolved
		result.Resolved = names
	} else {
		result.Outcome = OutcomeNoRecord
		result.Status = StatusWarning
		return result
	}
	result.Status = t.getStatusWith(thresholds, elapsed, false)

	return result
}

// TestServer performs a DNS test against a specific server.
func (t *Tester) TestServer(ctx context.Context, server string) *ServerTestResult {
	// Create a temporary tester for this specific server
	t.mu.RLock()
	host := t.testHostname
	th := t.thresholds
	t.mu.RUnlock()

	tempTester := NewTester(server, host, th)

	result := &ServerTestResult{
		Server: server,
	}

	// IPv4 forward lookup (A record)
	result.Forward = tempTester.ForwardLookupIPv4(ctx, host)

	// IPv6 forward lookup (AAAA record)
	result.ForwardIPv6 = tempTester.ForwardLookupIPv6(ctx, host)

	// Calculate overall status and average time
	var totalTime, count float64
	hasError := false
	hasWarning := false

	if result.Forward != nil {
		totalTime += result.Forward.TimeMs
		count++
		switch result.Forward.Status {
		case StatusError:
			hasError = true
		case StatusWarning:
			hasWarning = true
		case StatusSuccess:
			// Success is the default, no action needed
		}
	}
	if result.ForwardIPv6 != nil {
		totalTime += result.ForwardIPv6.TimeMs
		count++
		switch result.ForwardIPv6.Status {
		case StatusError:
			hasError = true
		case StatusWarning:
			hasWarning = true
		case StatusSuccess:
			// Success is the default, no action needed
		}
	}

	if count > 0 {
		result.AvgTimeMs = totalTime / count
	}

	switch {
	case hasError:
		result.Status = StatusError
	case hasWarning:
		result.Status = StatusWarning
	default:
		result.Status = StatusSuccess
	}

	return result
}

// Test performs a complete DNS test (forward and reverse) for both IPv4 and IPv6.
func (t *Tester) Test(ctx context.Context) *TestResult {
	t.mu.RLock()
	cfgServers := append([]ConfiguredServer(nil), t.configuredServers...)
	host := t.testHostname
	selectedServer := t.server
	source := t.resolvers
	iface := t.iface
	thresholds := t.thresholds
	limit := t.configuredLimit
	t.mu.RUnlock()

	servers, scope := source.resolversFor(iface)

	// Add enabled configured servers to the list (avoiding duplicates). They
	// are an explicit operator choice, so they are offered whatever the scope
	// is, and they do not turn an interface-scoped answer into a host-wide one.
	// Past the limit they are not offered at all.
	serverSet := make(map[string]bool)
	for _, s := range servers {
		serverSet[s] = true
	}
	for _, address := range enabledServers(cfgServers, limit) {
		if !serverSet[address] {
			servers = append(servers, address)
			serverSet[address] = true
		}
	}

	result := &TestResult{
		Server:       selectedServer,
		TestHostname: host,
		Servers:      servers,
		ServerScope:  scope,
	}

	// An interface with no resolvers of its own is not measured through
	// another link's. The system resolver would answer — over whichever
	// interface carries the route — and the card would report a success this
	// link did not earn, which is the defect the scoping exists to remove.
	if scope == ScopeInterface && len(servers) == 0 {
		return result
	}

	// Without an explicitly selected server the lookups would go through the
	// system resolver, so a scoped list would be displayed and a host-wide
	// resolver measured. Dial the interface's own first resolver instead, and
	// through the interface itself: its resolver may well answer over another
	// link's route too, which would again credit this link with an answer it
	// did not carry.
	lookups := t
	if selectedServer == "" && scope == ScopeInterface {
		lookups = NewTester(servers[0], host, thresholds)
		lookups.resolver = resolverForServer(servers[0], iface)
		result.Server = servers[0]
	}

	// IPv4 forward lookup (A record)
	result.Forward = lookups.ForwardLookupIPv4(ctx, host)

	// IPv6 forward lookup (AAAA record)
	result.ForwardIPv6 = lookups.ForwardLookupIPv6(ctx, host)

	// Reverse lookup on the first IPv4 result
	if result.Forward.Status != StatusError && len(result.Forward.Resolved) > 0 {
		result.Reverse = lookups.ReverseLookup(ctx, result.Forward.Resolved[0])
	}

	// Reverse lookup on the first IPv6 result
	if result.ForwardIPv6.Status != StatusError && len(result.ForwardIPv6.Resolved) > 0 {
		result.ReverseIPv6 = lookups.ReverseLookup(ctx, result.ForwardIPv6.Resolved[0])
	}

	// At once, so that one server that does not answer delays nobody.
	result.PerServerResults = make([]*ServerTestResult, len(servers))
	var tests sync.WaitGroup
	for i, server := range servers {
		tests.Go(func() { result.PerServerResults[i] = t.TestServer(ctx, server) })
	}
	tests.Wait()

	return result
}

// GetSystemDNS attempts to get the system's configured DNS servers.
// Implementation is platform-specific (dns_linux.go, dns_darwin.go).
func GetSystemDNS() []string {
	return getSystemDNSPlatform()
}
