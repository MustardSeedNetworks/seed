// Package iperf provides network throughput testing using the iperf3 tool.
//
// This package wraps the iperf3 command-line tool to provide TCP and UDP bandwidth
// testing between two endpoints. It supports both client and server modes, allowing
// The Seed to act as either end of an iperf3 test.
//
// iperf3 modes:
//   - Client mode: Connects to a remote iperf3 server and performs throughput tests
//   - Server mode: Runs an iperf3 server that listens for incoming client connections
//
// Test types:
//   - TCP: Measures maximum achievable TCP throughput with congestion control
//   - UDP: Sends datagrams at a specified rate to measure packet loss and jitter
//   - Bidirectional: Tests both upload and download simultaneously (with --bidir flag)
//
// Features:
//   - Real-time progress updates via JSON output parsing
//   - Server lifecycle management (start, stop, health checks)
//   - Version detection and compatibility checking
//   - Port availability validation before server start
//   - Command injection protection via input validation
//   - Automatic cleanup of zombie processes
//   - Reverse mode support (server sends, client receives)
//
// Requirements:
//   - iperf3 binary must be installed and in PATH or at ./bin/iperf3
//   - Minimum version: 3.17 (for reliable JSON output)
//   - Server mode requires firewall rules allowing inbound connections on test port
//   - Client mode requires network connectivity to target server
//
// Security considerations:
//   - Input validation prevents command injection attacks
//   - Server mode binds to 0.0.0.0 by default (accepts connections from any IP)
//   - No authentication - servers accept connections from any client
//   - Recommended: Use firewall rules to restrict server access to trusted networks
//   - Server processes are tracked and automatically cleaned up on exit
//
// Performance:
//   - TCP tests typically run for 10 seconds by default
//   - UDP tests use 1 Mbps default target rate (configurable)
//   - Results include throughput, retransmits (TCP), packet loss and jitter (UDP)
//   - JSON output parsed in real-time for progress updates
//
// Platform support:
//   - Linux: Full support with optimal performance
//   - macOS: Full support
//   - Windows: Requires iperf3.exe in PATH or ./bin/
//
// Typical usage:
//
//	// Start server mode
//	mgr := iperf.NewManager()
//	if err := mgr.StartServer(5201); err != nil {
//	    log.Fatal(err)
//	}
//	defer mgr.StopServer()
//
//	// Run client test
//	result, err := mgr.RunClient(ctx, "192.168.1.100", 5201, 10)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Throughput: %.2f Mbps\n", result.Throughput)
package iperf

import (
	"context"
	"errors"
	"net"
	"os/exec"
	"regexp"
	"sync"
	"time"
)

const (
	// versionCheckTimeout bounds the one iperf3 --version probe a process runs.
	// The answer is instant for a healthy binary; the slack is for a loaded host.
	versionCheckTimeout = 5 * time.Second

	// serverListenTimeout is how long a started iperf3 server gets to print
	// that it is listening. Binding succeeds or fails at once; the slack is
	// for a loaded host.
	serverListenTimeout = 2 * time.Second

	// minSupportedVersion is the minimum iperf3 version required for reliable operation.
	// Version 3.17+ provides stable JSON output format for programmatic parsing.
	// Earlier versions have JSON parsing issues and missing fields.
	minSupportedVersion = "3.17"

	// maxHostnameLength is the maximum allowed length for a hostname per RFC 1035.
	maxHostnameLength = 253

	// minVersionParts is the minimum number of parts expected when parsing version output.
	// iperf3 outputs "iperf X.XX", so we expect at least 2 parts (command name and version).
	minVersionParts = 2

	// progressWarningThreshold is the progress percentage used when entering the "testing" phase.
	progressWarningThreshold = 30

	// progressCriticalThreshold is the progress percentage used when entering the "parsing" phase.
	progressCriticalThreshold = 80

	// progressMaxPercent is the maximum progress percentage (100%).
	progressMaxPercent = 100

	// wholePercent turns a share into a percentage.
	wholePercent = 100

	// bytesToMegabits is the conversion factor from bytes per second to megabits per second.
	// 1 megabit = 1,000,000 bits, and 8 bits = 1 byte.
	// So bytes/sec * 8 / 1,000,000 = Mbps, which simplifies to bytes/sec / 1,000,000 for bits/sec.
	bytesToMegabits = 1_000_000

	// searchPathsPrealloc is the preallocation size for the slice storing searched binary paths.
	// This covers typical search locations: embedded, system PATH, and legacy paths.
	searchPathsPrealloc = 8

	// progressConnectingPercent is the progress percentage when client enters "connecting" phase.
	progressConnectingPercent = 10

	// Direction constants for iPerf tests.
	directionDownload      = "download"
	directionUpload        = "upload"
	directionBidirectional = "bidirectional"
)

// validHostnameRegex matches valid hostnames (letters, numbers, dots, hyphens).
var validHostnameRegex = regexp.MustCompile(
	`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`,
)

// validateServer validates the server address to prevent command injection.
func validateServer(server string) error {
	if server == "" {
		return errors.New("server address is required")
	}

	// Check if it's a valid IP address
	if ip := net.ParseIP(server); ip != nil {
		return nil
	}

	// Check if it's a valid hostname
	if len(server) > maxHostnameLength {
		return errors.New("server hostname too long")
	}

	if !validHostnameRegex.MatchString(server) {
		return errors.New("invalid server address: must be a valid IP or hostname")
	}

	return nil
}

// iperfBinary is the resolved iperf3 binary and the version it reported when
// it was probed. The two are cached together so the version is read once per
// process: every exec from the daemon can wedge its child on macOS (#2530).
type iperfBinary struct {
	path    string
	version string
}

// getIperfBinary returns the cached binary; a zero path means none is cached.
// setIperfBinary replaces it.
//
//nolint:gochecknoglobals // Intentional thread-safe singleton using closure pattern
var (
	getIperfBinary, setIperfBinary = func() (
		func() iperfBinary,
		func(iperfBinary),
	) {
		var (
			mu     sync.RWMutex
			cached iperfBinary
		)

		return func() iperfBinary {
				mu.RLock()
				defer mu.RUnlock()
				return cached
			}, func(b iperfBinary) {
				mu.Lock()
				defer mu.Unlock()
				cached = b
			}
	}()
)

// ClientConfig holds iperf3 client test configuration.
type ClientConfig struct {
	Server    string `json:"server"`
	Port      int    `json:"port"`
	Protocol  string `json:"protocol"`            // "tcp" or "udp"
	Reverse   bool   `json:"reverse"`             // true = download (server sends), false = upload (client sends)
	Direction string `json:"direction,omitempty"` // upload, download, bidirectional
	Duration  int    `json:"duration"`            // seconds
	Parallel  int    `json:"parallel"`            // number of streams
}

// Result contains the iperf3 test results. Every rate and amount is what arrived
// at the receiving end. A test in both directions has its download in the plain
// fields, and its retransmits and losses cover both directions.
type Result struct {
	BitsPerSecond         float64   `json:"bitsPerSecond"`
	Bandwidth             float64   `json:"bandwidth"`   // Mbps
	Transfer              float64   `json:"transfer"`    // MB
	Retransmits           int       `json:"retransmits"` // TCP only
	Jitter                float64   `json:"jitter"`      // UDP only, ms
	LostPackets           int       `json:"lostPackets"` // UDP only
	LostPercent           float64   `json:"lostPercent"` // UDP only
	Protocol              string    `json:"protocol"`
	Direction             string    `json:"direction"` // "upload", "download" or "bidirectional"
	Duration              float64   `json:"duration"`  // seconds
	Server                string    `json:"server"`
	Port                  int       `json:"port"`
	Timestamp             time.Time `json:"timestamp"`
	UploadBitsPerSecond   float64   `json:"uploadBitsPerSecond,omitempty"`
	DownloadBitsPerSecond float64   `json:"downloadBitsPerSecond,omitempty"`
	UploadBandwidth       float64   `json:"uploadBandwidth,omitempty"`   // Mbps
	DownloadBandwidth     float64   `json:"downloadBandwidth,omitempty"` // Mbps
	UploadTransfer        float64   `json:"uploadTransfer,omitempty"`    // MB
	DownloadTransfer      float64   `json:"downloadTransfer,omitempty"`  // MB
}

// ServerStatus represents the iperf3 server status.
type ServerStatus struct {
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	PID     int    `json:"pid"`
	Error   string `json:"error,omitempty"`
}

// ClientStatus represents the client test status.
type ClientStatus struct {
	Running  bool    `json:"running"`
	Phase    string  `json:"phase"` // "idle", "connecting", "testing", "complete"
	Progress float64 `json:"progress"`
}

// iperfSum is one summary of a run in iperf3's output.
type iperfSum struct {
	Seconds       float64 `json:"seconds"`
	Bytes         float64 `json:"bytes"`
	BitsPerSecond float64 `json:"bits_per_second"`
	Retransmits   int     `json:"retransmits"`
	JitterMs      float64 `json:"jitter_ms"`
	LostPackets   int     `json:"lost_packets"`
	Packets       int     `json:"packets"`
}

// iperfJSON is the structure of iperf3 -J output.
type iperfJSON struct {
	Start struct {
		Connected []struct {
			Socket     int    `json:"socket"`
			LocalHost  string `json:"local_host"`
			LocalPort  int    `json:"local_port"`
			RemoteHost string `json:"remote_host"`
			RemotePort int    `json:"remote_port"`
		} `json:"connected"`
		TestStart struct {
			Protocol   string `json:"protocol"`
			NumStreams int    `json:"num_streams"`
			Duration   int    `json:"duration"`
			Reverse    int    `json:"reverse"`
		} `json:"test_start"`
	} `json:"start"`
	// End holds one summary per direction. The plain ones are the run's first
	// direction, whichever way that went; a test in both directions reports the
	// server's sending in the bidir_reverse ones.
	End struct {
		SumSent            iperfSum `json:"sum_sent"`
		SumReceived        iperfSum `json:"sum_received"`
		SumSentReverse     iperfSum `json:"sum_sent_bidir_reverse"`
		SumReceivedReverse iperfSum `json:"sum_received_bidir_reverse"`
		// Sum and SumReverse are UDP's, the only ones with loss and jitter.
		Sum        iperfSum `json:"sum"`
		SumReverse iperfSum `json:"sum_bidir_reverse"`
	} `json:"end"`
	Error string `json:"error"`
}

// Manager handles iperf3 client and server operations.
type Manager struct {
	mu           sync.RWMutex
	serverStatus ServerStatus
	clientStatus ClientStatus
	lastResult   *Result
	serverCmd    *exec.Cmd
	serverCancel context.CancelFunc

	// monitorPhase, when set, is called by the server monitor goroutine with
	// "waited" after cmd.Wait returns and before it takes the lock, and with
	// "done" once it has finished updating the status. nil in production.
	//
	// It exists because the interleaving this guards against -- a stale
	// monitor clearing the status of the server that replaced it -- is a race
	// no test can provoke by timing alone. "waited" lets a test hold the stale
	// monitor while the next server starts; "done" lets it wait for that
	// monitor to finish before asserting, instead of racing it to the check.
	monitorPhase func(phase string)
}

// NewManager creates a new iperf3 manager.
func NewManager() *Manager {
	return &Manager{
		clientStatus: ClientStatus{Phase: "idle"},
	}
}

// GetServerStatus returns the current server status.
func (m *Manager) GetServerStatus() ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.serverStatus
}

// GetClientStatus returns the current client status.
func (m *Manager) GetClientStatus() ClientStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.clientStatus
}

// GetLastResult returns the last test result.
func (m *Manager) GetLastResult() *Result {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.lastResult
}
