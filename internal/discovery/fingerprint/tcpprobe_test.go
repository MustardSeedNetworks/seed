package fingerprint_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/discovery/fingerprint"
)

func TestTCPProber_ProbeTCP(t *testing.T) {
	prober, err := fingerprint.NewTCPProber(2 * time.Second)
	if err != nil {
		t.Fatalf("failed to create prober: %v", err)
	}
	defer func() { _ = prober.Close() }()

	// Test probe to a well-known open port (Google DNS)
	ctx := context.Background()
	result := prober.ProbeTCP(ctx, "8.8.8.8", 53)

	// Should get a result (either open or filtered depending on network)
	if result.IP != "8.8.8.8" {
		t.Errorf("expected IP 8.8.8.8, got %s", result.IP)
	}
	if result.Port != 53 {
		t.Errorf("expected port 53, got %d", result.Port)
	}
}

func TestTCPProber_ProbeClosedPort(t *testing.T) {
	prober, err := fingerprint.NewTCPProber(1 * time.Second)
	if err != nil {
		t.Fatalf("failed to create prober: %v", err)
	}
	defer func() { _ = prober.Close() }()

	// Test probe to localhost on unlikely port
	ctx := context.Background()
	result := prober.ProbeTCP(ctx, "127.0.0.1", 59999)

	// Should be closed on localhost
	if result.State != fingerprint.PortClosed {
		t.Logf("expected closed state, got %s (may vary by system config)", result.State)
	}
}

func TestTCPProber_ScanPorts(t *testing.T) {
	prober, err := fingerprint.NewTCPProber(1 * time.Second)
	if err != nil {
		t.Fatalf("failed to create prober: %v", err)
	}
	defer func() { _ = prober.Close() }()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	ports := []int{22, 80, 443}
	results := prober.ScanPorts(ctx, "127.0.0.1", ports, 3)

	if len(results) != len(ports) {
		t.Errorf("expected %d results, got %d", len(ports), len(results))
	}

	// Verify each result has correct port
	for i, result := range results {
		if result.Port != ports[i] {
			t.Errorf("result %d: expected port %d, got %d", i, ports[i], result.Port)
		}
	}
}

func TestPortState_String(t *testing.T) {
	tests := []struct {
		state    fingerprint.PortState
		expected string
	}{
		{fingerprint.PortOpen, "open"},
		{fingerprint.PortClosed, "closed"},
		{fingerprint.PortFiltered, "filtered"},
	}

	for _, tt := range tests {
		if string(tt.state) != tt.expected {
			t.Errorf("expected %s, got %s", tt.expected, tt.state)
		}
	}
}

func TestGetCommonPorts(t *testing.T) {
	// Verify common ports slice is populated
	commonPorts := fingerprint.GetCommonPorts()
	if len(commonPorts) == 0 {
		t.Error("GetCommonPorts() should not return empty slice")
	}

	// Verify it contains expected ports
	expected := map[int]bool{22: true, 80: true, 443: true}
	found := make(map[int]bool)
	for _, port := range commonPorts {
		if expected[port] {
			found[port] = true
		}
	}

	for port := range expected {
		if !found[port] {
			t.Errorf("GetCommonPorts() should contain port %d", port)
		}
	}
}

// This computer answers in less than one millisecond, which is a time and not none.
func TestAShortConnectionHasATime(t *testing.T) {
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listener address = %v", listener.Addr())
	}
	prober, err := fingerprint.NewTCPProber(5 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = prober.Close() }()
	for range 50 {
		got := prober.ProbeTCP(t.Context(), "127.0.0.1", address.Port)
		if got.State != fingerprint.PortOpen || got.RTT <= 0 {
			t.Fatalf("probe = %+v, want an open port and a time", got)
		}
	}
}
