package dhcp_test

import (
	"errors"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/capture/nullcapture"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
)

func TestPhaseConstants(t *testing.T) {
	if dhcp.PhaseDiscover != "discover" {
		t.Errorf("expected PhaseDiscover = 'discover', got %q", dhcp.PhaseDiscover)
	}
	if dhcp.PhaseOffer != "offer" {
		t.Errorf("expected PhaseOffer = 'offer', got %q", dhcp.PhaseOffer)
	}
	if dhcp.PhaseRequest != "request" {
		t.Errorf("expected PhaseRequest = 'request', got %q", dhcp.PhaseRequest)
	}
	if dhcp.PhaseAck != "ack" {
		t.Errorf("expected PhaseAck = 'ack', got %q", dhcp.PhaseAck)
	}
}

func TestNewMonitor(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")
	if monitor == nil {
		t.Fatal("expected non-nil monitor")
	}

	if monitor.MonitorInterfaceName() != "eth0" {
		t.Errorf("expected interfaceName 'eth0', got %q", monitor.MonitorInterfaceName())
	}
	if monitor.MonitorRunning() {
		t.Error("expected running to be false initially")
	}
	if monitor.MonitorTransactions() == nil {
		t.Error("expected non-nil transactions map")
	}
}

func TestMonitorStartStop(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() != 0 {
		t.Skip("packet capture needs root")
	}
	loopback := "lo0"
	if runtime.GOOS == "linux" {
		loopback = "lo"
	}
	monitor := dhcp.NewMonitor(loopback)

	err := monitor.Start()
	if errors.Is(err, nullcapture.ErrUnavailable) {
		t.Skip("this build cannot capture packets")
	}
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if !monitor.IsRunning() {
		t.Error("expected IsRunning() to be true after Start()")
	}

	// Start again should be no-op
	if err = monitor.Start(); err != nil {
		t.Errorf("unexpected error on second Start(): %v", err)
	}

	// Stop monitoring
	monitor.Stop()
	if monitor.IsRunning() {
		t.Error("expected IsRunning() to be false after Stop()")
	}
}

func TestMonitorSetInterface(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	err := monitor.SetInterface("en0")
	if err != nil {
		t.Errorf("unexpected error setting interface: %v", err)
	}
	if monitor.MonitorInterfaceName() != "en0" {
		t.Errorf("expected interfaceName 'en0', got %q", monitor.MonitorInterfaceName())
	}
}

func TestMonitorGetLastTiming(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	// Initially nil
	timing := monitor.GetLastTiming()
	if timing != nil {
		t.Error("expected nil timing initially")
	}
}

func TestMonitorRecordPhase(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	now := time.Now()
	xid := uint32(12345)

	// Record all phases
	monitor.RecordPhase(xid, dhcp.PhaseDiscover, now)
	monitor.RecordPhase(xid, dhcp.PhaseOffer, now.Add(50*time.Millisecond))
	monitor.RecordPhase(xid, dhcp.PhaseRequest, now.Add(60*time.Millisecond))
	monitor.RecordPhase(xid, dhcp.PhaseAck, now.Add(105*time.Millisecond))

	// Should have timing now
	timing := monitor.GetLastTiming()
	if timing == nil {
		t.Fatal("expected non-nil timing after complete transaction")
	}
	if !timing.Complete {
		t.Error("expected Complete to be true")
	}
	if timing.Total != 105*time.Millisecond {
		t.Errorf("expected Total 105ms, got %v", timing.Total)
	}
}

func TestTimingToMs(t *testing.T) {
	timing := &dhcp.Timing{
		Discover: 50 * time.Millisecond,
		Offer:    10 * time.Millisecond,
		Request:  45 * time.Millisecond,
		Total:    105 * time.Millisecond,
		Complete: true,
	}

	ms := timing.ToMs()
	if ms.Discover != 50 {
		t.Errorf("expected Discover 50, got %v", ms.Discover)
	}
	if ms.Offer != 10 {
		t.Errorf("expected Offer 10, got %v", ms.Offer)
	}
	if ms.Request != 45 {
		t.Errorf("expected Request 45, got %v", ms.Request)
	}
	if ms.Total != 105 {
		t.Errorf("expected Total 105, got %v", ms.Total)
	}
}

func TestTimingMsFields(t *testing.T) {
	ms := dhcp.TimingMs{
		Discover: 50,
		Offer:    20,
		Request:  15,
		Total:    90,
	}

	if ms.Discover != 50 {
		t.Errorf("expected Discover 50, got %v", ms.Discover)
	}
	if ms.Offer != 20 {
		t.Errorf("expected Offer 20, got %v", ms.Offer)
	}
	if ms.Request != 15 {
		t.Errorf("expected Request 15, got %v", ms.Request)
	}
	if ms.Total != 90 {
		t.Errorf("expected Total 90, got %v", ms.Total)
	}
}

func TestTransactionFields(t *testing.T) {
	now := time.Now()
	tx := dhcp.Transaction{
		XID:          12345,
		Started:      now,
		DiscoverTime: now,
		OfferTime:    now.Add(50 * time.Millisecond),
		RequestTime:  now.Add(60 * time.Millisecond),
		AckTime:      now.Add(105 * time.Millisecond),
		Complete:     true,
	}

	if tx.XID != 12345 {
		t.Errorf("expected XID 12345, got %d", tx.XID)
	}
	if !tx.Started.Equal(now) {
		t.Errorf("expected Started %v, got %v", now, tx.Started)
	}
	if !tx.DiscoverTime.Equal(now) {
		t.Errorf("expected DiscoverTime %v, got %v", now, tx.DiscoverTime)
	}
	if !tx.OfferTime.Equal(now.Add(50 * time.Millisecond)) {
		t.Errorf("expected OfferTime %v, got %v", now.Add(50*time.Millisecond), tx.OfferTime)
	}
	if !tx.RequestTime.Equal(now.Add(60 * time.Millisecond)) {
		t.Errorf("expected RequestTime %v, got %v", now.Add(60*time.Millisecond), tx.RequestTime)
	}
	if !tx.AckTime.Equal(now.Add(105 * time.Millisecond)) {
		t.Errorf("expected AckTime %v, got %v", now.Add(105*time.Millisecond), tx.AckTime)
	}
	if !tx.Complete {
		t.Error("expected Complete to be true")
	}
}

func TestLeaseInfoFields(t *testing.T) {
	info := dhcp.LeaseInfo{
		DHCPServer: "192.168.1.1",
		Gateway:    "192.168.1.1",
		LeaseTime:  86400,
		DNS:        []string{"8.8.8.8", "8.8.4.4"},
	}

	if info.DHCPServer != "192.168.1.1" {
		t.Errorf("expected DHCPServer '192.168.1.1', got %q", info.DHCPServer)
	}
	if info.Gateway != "192.168.1.1" {
		t.Errorf("expected Gateway '192.168.1.1', got %q", info.Gateway)
	}
	if info.LeaseTime != 86400 {
		t.Errorf("expected LeaseTime 86400, got %d", info.LeaseTime)
	}
	if len(info.DNS) != 2 {
		t.Errorf("expected 2 DNS servers, got %d", len(info.DNS))
	}
}

func TestExtractValue(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"option with semicolon", "option dhcp-server-identifier 192.168.1.1;", "192.168.1.1"},
		{"option without semicolon", "option routers 192.168.1.1", "192.168.1.1"},
		{"empty string", "", ""},
		{"single value", "value", "value"},
		{"multiple values", "option dns 8.8.8.8 8.8.4.4", "8.8.4.4"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := dhcp.ExtractValue(tt.input)
			if result != tt.expected {
				t.Errorf("ExtractValue(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

// noSuchIface cannot be present on a test host, so every lease lookup for it
// must report no lease rather than a lease with no fields set.
const noSuchIface = "seed-test-noiface0"

func TestGetLeaseInfoUnknownInterface(t *testing.T) {
	info, err := dhcp.GetLeaseInfo(noSuchIface)
	if info != nil {
		t.Errorf("GetLeaseInfo(%q) = %+v, want nil", noSuchIface, info)
	}
	if err == nil {
		t.Errorf("GetLeaseInfo(%q) returned no error, want one reporting the absent lease", noSuchIface)
	}

	// Both platform entry points are reachable from any host and must agree
	// that no lease file means no lease.
	darwinInfo, darwinErr := dhcp.GetLeaseInfoDarwin(noSuchIface)
	if darwinInfo != nil || darwinErr == nil {
		t.Errorf("GetLeaseInfoDarwin(%q) = (%+v, %v), want (nil, error)", noSuchIface, darwinInfo, darwinErr)
	}
	linuxInfo, linuxErr := dhcp.GetLeaseInfoLinux(noSuchIface)
	if linuxInfo != nil || !errors.Is(linuxErr, dhcp.ErrNoLease) {
		t.Errorf("GetLeaseInfoLinux(%q) = (%+v, %v), want (nil, ErrNoLease)", noSuchIface, linuxInfo, linuxErr)
	}
}

func TestCalculateTimingIncomplete(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	tx := &dhcp.Transaction{
		XID:      12345,
		Complete: false,
	}

	// Should not set lastTiming for incomplete transaction
	monitor.CalculateTiming(tx)
	if monitor.MonitorLastTiming() != nil {
		t.Error("expected nil lastTiming for incomplete transaction")
	}
}

func TestCalculateTimingComplete(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	now := time.Now()
	tx := &dhcp.Transaction{
		XID:          12345,
		Started:      now,
		DiscoverTime: now,
		OfferTime:    now.Add(50 * time.Millisecond),
		RequestTime:  now.Add(60 * time.Millisecond),
		AckTime:      now.Add(105 * time.Millisecond),
		Complete:     true,
	}

	monitor.AddTransaction(tx)
	monitor.CalculateTiming(tx)

	if monitor.MonitorLastTiming() == nil {
		t.Fatal("expected non-nil lastTiming for complete transaction")
	}
	if !monitor.MonitorLastTiming().Complete {
		t.Error("expected Complete to be true")
	}
	// Transaction should be removed after calculation
	if monitor.TransactionExists(tx.XID) {
		t.Error("expected transaction to be removed after calculation")
	}
}

// TestConcurrentMonitorAccess is a race-detector exerciser: phases are recorded
// while the timing and running state are read.
func TestConcurrentMonitorAccess(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	done := make(chan bool)
	for i := range 10 {
		go func(id int) {
			for j := range 100 {
				_ = monitor.IsRunning()
				_ = monitor.GetLastTiming()
				monitor.RecordPhase(uint32(id*100+j), dhcp.PhaseDiscover, time.Now())
			}
			done <- true
		}(i)
	}

	for range 10 {
		<-done
	}

	if monitor.IsRunning() {
		t.Error("IsRunning() = true, but the monitor was never started")
	}
}

func TestParseDHClientLeaseFile(t *testing.T) {
	// Test with a path that doesn't exist
	result := dhcp.ParseDHClientLeaseFile("/nonexistent/path", "eth0")
	if result != nil {
		t.Error("expected nil for non-existent file")
	}
}

func TestParseNMLeaseFile(t *testing.T) {
	// Test with a path that doesn't exist
	result := dhcp.ParseNMLeaseFile("/nonexistent/path")
	if result != nil {
		t.Error("expected nil for non-existent file")
	}
}

func TestParseNetworkdLeaseFile(t *testing.T) {
	// Test with a path that doesn't exist
	result := dhcp.ParseNetworkdLeaseFile("/nonexistent/path")
	if result != nil {
		t.Error("expected nil for non-existent file")
	}
}

func TestExtractValueMoreCases(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"with spaces", "   option value   ", "value"},
		{"option routers", "option routers 192.168.1.1;", "192.168.1.1"},
		{"option lease-time", "option dhcp-lease-time 86400;", "86400"},
		{"complex line", "option domain-name-servers 8.8.8.8, 8.8.4.4;", "8.8.4.4"},
		{"no spaces", "value", "value"},
		{"multiple spaces", "a   b   c   d", "d"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := dhcp.ExtractValue(tt.input)
			if result != tt.expected {
				t.Errorf("ExtractValue(%q) = %q, want %q", tt.input, result, tt.expected)
			}
		})
	}
}

func TestCalculateTimingWithZeroTimes(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	// Test with some zero times
	tx := &dhcp.Transaction{
		XID:      12345,
		Complete: true,
	}

	monitor.AddTransaction(tx)
	monitor.CalculateTiming(tx)

	timing := monitor.GetLastTiming()
	if timing == nil {
		t.Fatal("expected non-nil timing")
	}
	// With zero times, durations should be 0
	if timing.Total != 0 {
		t.Errorf("expected Total 0 for zero times, got %v", timing.Total)
	}
}

// TestCalculateTimingPartialPhases verifies that the timing calculation correctly handles
// transactions with only partial phase timestamps (specifically, only Discover and Ack times).
// It checks that the total time is computed as the difference between Discover and Ack,
// and that intermediate phase durations (such as Discover) are zero when their corresponding
// timestamps are missing.
func TestCalculateTimingPartialPhases(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	now := time.Now()
	// Only discover and ack, missing offer and request times
	tx := &dhcp.Transaction{
		XID:          12346,
		DiscoverTime: now,
		AckTime:      now.Add(100 * time.Millisecond),
		Complete:     true,
	}

	monitor.AddTransaction(tx)
	monitor.CalculateTiming(tx)

	timing := monitor.GetLastTiming()
	if timing == nil {
		t.Fatal("expected non-nil timing")
	}
	if !timing.Complete {
		t.Error("expected Complete to be true")
	}
	if timing.Total != 100*time.Millisecond {
		t.Errorf("expected Total 100ms, got %v", timing.Total)
	}
	// Discover, Offer, Request should be 0 since intermediate times are zero
	if timing.Discover != 0 {
		t.Errorf("expected Discover 0 (no OfferTime), got %v", timing.Discover)
	}
}

func TestTimingFields(t *testing.T) {
	timing := dhcp.Timing{
		Discover: 25 * time.Millisecond,
		Offer:    15 * time.Millisecond,
		Request:  30 * time.Millisecond,
		Total:    70 * time.Millisecond,
		Complete: true,
	}

	if timing.Discover != 25*time.Millisecond {
		t.Errorf("expected Discover 25ms, got %v", timing.Discover)
	}
	if timing.Offer != 15*time.Millisecond {
		t.Errorf("expected Offer 15ms, got %v", timing.Offer)
	}
	if timing.Request != 30*time.Millisecond {
		t.Errorf("expected Request 30ms, got %v", timing.Request)
	}
	if timing.Total != 70*time.Millisecond {
		t.Errorf("expected Total 70ms, got %v", timing.Total)
	}
	if !timing.Complete {
		t.Error("expected Complete true")
	}
}

func TestRecordPhaseNewTransaction(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	now := time.Now()
	xid := uint32(99999)

	// Record first phase (Discover) - should create new transaction
	monitor.RecordPhase(xid, dhcp.PhaseDiscover, now)

	// Verify transaction was created
	tx, exists := monitor.GetTransaction(xid)

	if !exists {
		t.Fatal("expected transaction to be created")
	}
	if tx.XID != xid {
		t.Errorf("expected XID %d, got %d", xid, tx.XID)
	}
	if tx.DiscoverTime != now {
		t.Error("expected DiscoverTime to be set")
	}
}

func TestRecordPhaseAllPhases(t *testing.T) {
	monitor := dhcp.NewMonitor("eth0")

	now := time.Now()
	xid := uint32(88888)

	// Record all phases
	monitor.RecordPhase(xid, dhcp.PhaseDiscover, now)
	monitor.RecordPhase(xid, dhcp.PhaseOffer, now.Add(10*time.Millisecond))
	monitor.RecordPhase(xid, dhcp.PhaseRequest, now.Add(20*time.Millisecond))
	monitor.RecordPhase(xid, dhcp.PhaseAck, now.Add(50*time.Millisecond))

	// After Ack, timing should be calculated and transaction removed
	if monitor.TransactionExists(xid) {
		t.Error("expected transaction to be removed after Ack")
	}

	timing := monitor.GetLastTiming()
	if timing == nil {
		t.Fatal("expected non-nil timing")
	}
	if !timing.Complete {
		t.Error("expected Complete true")
	}
}

func TestFindDHCPMessageType(t *testing.T) {
	tests := []struct {
		name     string
		options  []byte
		expected byte
	}{
		{
			name:     "discover message",
			options:  []byte{53, 1, 1, 255}, // Option 53, length 1, value 1 (DISCOVER), end
			expected: 1,
		},
		{
			name:     "offer message",
			options:  []byte{53, 1, 2, 255}, // Option 53, length 1, value 2 (OFFER), end
			expected: 2,
		},
		{
			name:     "request message",
			options:  []byte{53, 1, 3, 255}, // Option 53, length 1, value 3 (REQUEST), end
			expected: 3,
		},
		{
			name:     "ack message",
			options:  []byte{53, 1, 5, 255}, // Option 53, length 1, value 5 (ACK), end
			expected: 5,
		},
		{
			name: "message type after other options",
			options: []byte{
				1, 4, 255, 255, 255, 0, // Subnet mask option
				53, 1, 1, // DHCP message type = DISCOVER
				255, // End
			},
			expected: 1,
		},
		{
			name: "with pad options",
			options: []byte{
				0, 0, 0, // Pad options
				53, 1, 2, // DHCP message type = OFFER
				255, // End
			},
			expected: 2,
		},
		{
			name:     "no message type option",
			options:  []byte{1, 4, 255, 255, 255, 0, 255},
			expected: 0,
		},
		{
			name:     "empty options",
			options:  []byte{},
			expected: 0,
		},
		{
			name:     "truncated option",
			options:  []byte{53}, // Option type but no length
			expected: 0,
		},
		{
			name:     "truncated message type value",
			options:  []byte{53, 1}, // Option 53, length 1, but no value
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := dhcp.FindDHCPMessageType(tt.options)
			if result != tt.expected {
				t.Errorf("FindDHCPMessageType() = %d, want %d", result, tt.expected)
			}
		})
	}
}
