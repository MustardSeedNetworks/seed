package api

// handlers_iperf.go holds iperf3's install info, the local listener and the
// server suggestions. A client test runs as the "iperf" job kind (ADR-0005).

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/stopwatch"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/iperf"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// iPerf timing constants.
const (

	// iperfSuggestionDialTimeoutMs is the timeout in milliseconds for probing iPerf servers.
	iperfSuggestionDialTimeoutMs = 400

	// iperfMillisecondsPerSecond is the conversion factor from seconds to milliseconds.
	iperfMillisecondsPerSecond = 1000

	// iperfMaxSuggestions is the maximum number of iperf server suggestions to return.
	iperfMaxSuggestions = 10
)

// ============================================================================
// iPerf Types
// ============================================================================

// iperfDeps is the server's iperf3 tooling. version is iperf.GetVersion, which
// execs iperf3 on first use; the test server swaps it so a route test never
// forks (#2530).
type iperfDeps struct {
	mgr     *iperf.Manager
	version func() (string, error)
}

// IperfInfoResponse contains iperf3 installation info.
type IperfInfoResponse struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

// IperfClientRequest is the request body for running an iperf3 client test.
type IperfClientRequest struct {
	Server    string `json:"server"`
	Port      int    `json:"port"`
	Protocol  string `json:"protocol"`  // "tcp" or "udp"
	Reverse   bool   `json:"reverse"`   // true = download, false = upload (legacy)
	Direction string `json:"direction"` // "upload", "download", "bidirectional"
	Duration  int    `json:"duration"`  // seconds
	Parallel  int    `json:"parallel"`  // number of streams
}

// IperfResultResponse is the response for an iperf3 test result.
type IperfResultResponse struct {
	Bandwidth         float64 `json:"bandwidth"`   // Mbps
	Transfer          float64 `json:"transfer"`    // MB
	Retransmits       int     `json:"retransmits"` // TCP only
	Jitter            float64 `json:"jitter"`      // UDP only, ms
	LostPackets       int     `json:"lostPackets"` // UDP only
	LostPercent       float64 `json:"lostPercent"` // UDP only
	Protocol          string  `json:"protocol"`
	Direction         string  `json:"direction"`
	Duration          float64 `json:"duration"`
	Server            string  `json:"server"`
	Port              int     `json:"port"`
	Timestamp         string  `json:"timestamp"`
	DownloadBandwidth float64 `json:"downloadBandwidth,omitempty"`
	UploadBandwidth   float64 `json:"uploadBandwidth,omitempty"`
	DownloadTransfer  float64 `json:"downloadTransfer,omitempty"`
	UploadTransfer    float64 `json:"uploadTransfer,omitempty"`
}

// IperfServerRequest is the request body for starting/stopping the iperf3 server.
type IperfServerRequest struct {
	Action string `json:"action" jsonschema:"enum=start,enum=stop"`
	Port   int    `json:"port"` // 0 means 5201 on start; ignored on stop
}

// IperfSuggestion represents a discovered host that responds on the iperf port.
type IperfSuggestion struct {
	Host      string  `json:"host"`
	Hostname  string  `json:"hostname,omitempty"`
	Source    string  `json:"source,omitempty"`
	LatencyMs float64 `json:"latencyMs,omitempty"`
}

// ============================================================================
// iPerf Validation
// ============================================================================

// validateIperfClientRequest validates and normalizes an iperf client request.
func validateIperfClientRequest(req *IperfClientRequest) error {
	if req.Server == "" {
		return errors.New("server address required")
	}

	req.Protocol = strings.ToLower(req.Protocol)
	if req.Protocol == "" {
		req.Protocol = protoTCP
	}
	if req.Protocol != protoTCP && req.Protocol != protoUDP {
		return errors.New("protocol must be tcp or udp")
	}

	req.Direction = strings.ToLower(req.Direction)
	if req.Direction == "" {
		if req.Reverse {
			req.Direction = "download"
		} else {
			req.Direction = "upload"
		}
	}
	if req.Direction != "upload" && req.Direction != "download" &&
		req.Direction != "bidirectional" {
		return errors.New("direction must be upload, download, or bidirectional")
	}

	// Validate numeric parameters
	if req.Port != 0 {
		if err := validation.ValidatePort(req.Port); err != nil {
			return fmt.Errorf("invalid port: %w", err)
		}
	}
	if err := validation.ValidatePositiveInt(req.Duration, "duration"); err != nil {
		return err
	}
	return validation.ValidatePositiveInt(req.Parallel, "parallel streams")
}

// ============================================================================
// iPerf Handlers
// ============================================================================

// handleIperfInfo returns iperf3 installation status and version.
func (s *Server) handleIperfInfo(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	resp := IperfInfoResponse{}
	iperfVersion, err := s.iperf.version()
	if err != nil {
		logger.WarnContext(r.Context(), "Failed to get iperf version", "error", err)
		resp.Installed = false
		resp.Error = "iperf3 not found or not accessible"
	} else {
		resp.Installed = true
		resp.Version = iperfVersion
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// toIperfResultResponse maps an iperf.Result to the iperf job's result shape.
func toIperfResultResponse(r *iperf.Result) IperfResultResponse {
	return IperfResultResponse{
		Bandwidth:         r.Bandwidth,
		Transfer:          r.Transfer,
		Retransmits:       r.Retransmits,
		Jitter:            r.Jitter,
		LostPackets:       r.LostPackets,
		LostPercent:       r.LostPercent,
		Protocol:          r.Protocol,
		Direction:         r.Direction,
		Duration:          r.Duration,
		Server:            r.Server,
		Port:              r.Port,
		Timestamp:         r.Timestamp.Format(time.RFC3339),
		DownloadBandwidth: r.DownloadBandwidth,
		UploadBandwidth:   r.UploadBandwidth,
		DownloadTransfer:  r.DownloadTransfer,
		UploadTransfer:    r.UploadTransfer,
	}
}

// handleIperfServer starts or stops the iperf3 server and answers its
// resulting state, the same body /iperf/server/status serves.
func (s *Server) handleIperfServer(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, r)
		return
	}

	var req IperfServerRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	switch req.Action {
	case "start":
		port := req.Port
		if port == 0 {
			port = 5201
		}
		if err := s.iperfManager().StartServer(port); err != nil {
			writeErr(w, r, iperfStartErr(r, err))
			return
		}
	case "stop":
		if err := s.iperfManager().StopServer(); err != nil {
			writeErr(w, r, osErr(r, err, "errors.health.iperfServerStopFailed"))
			return
		}
	default:
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.api.invalidAction",
				"errors.api.invalidActionHint",
			).WithField("action"),
		)
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, s.iperfManager().GetServerStatus())
}

// iperfStartErr names the program that holds the server's port, if one does.
func iperfStartErr(r *http.Request, err error) *apierr.Error {
	held, ok := errors.AsType[*iperf.PortHeldError](err)
	if !ok {
		return osErr(r, err, "errors.health.iperfServerStartFailed")
	}
	loc := i18n.FromRequest(r)
	return apierr.Wrap(err, apierr.Conflict,
		loc.TWithData("errors.health.iperfPortHeld",
			map[string]any{"port": held.Port, "program": held.Program, "pid": held.PID}),
		loc.T("errors.health.iperfPortHeldHint"))
}

// handleIperfServerStatus returns the iperf3 server status.
func (s *Server) handleIperfServerStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	status := s.iperfManager().GetServerStatus()
	apierr.WriteJSON(w, r, logger, http.StatusOK, status)
}

// iperfConnectTime is how long a connection to addr takes, in milliseconds.
func iperfConnectTime(ctx context.Context, addr string) (float64, error) {
	start := stopwatch.Start()
	dialer := net.Dialer{Timeout: iperfSuggestionDialTimeoutMs * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return 0, err
	}
	latency := start.Elapsed().Seconds() * iperfMillisecondsPerSecond
	return latency, conn.Close()
}

// handleIperfSuggestions returns discovered devices that respond on the iperf port.
func (s *Server) handleIperfSuggestions(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if s.deviceDiscovery() == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.discovery.managerUnavailable", "errors.service.notAvailableHint"),
		)
		return
	}

	port := 5201
	if p := r.URL.Query().Get("port"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			port = parsed
		}
	}

	devices := s.deviceDiscovery().GetDevices()
	suggestions := make([]IperfSuggestion, 0, len(devices))

	for _, d := range devices {
		if d.IP == "" {
			continue
		}

		var latency float64
		var err error
		asked := s.deviceDiscovery().Ask(r.Context(), d.IP, func(ctx context.Context) {
			latency, err = iperfConnectTime(ctx, net.JoinHostPort(d.IP, strconv.Itoa(port)))
		})
		if !asked || err != nil {
			continue
		}

		var source string
		if len(d.DiscoveryMethod) > 0 {
			methods := make([]string, 0, len(d.DiscoveryMethod))
			for _, m := range d.DiscoveryMethod {
				methods = append(methods, string(m))
			}
			source = strings.Join(methods, ",")
		}

		suggestions = append(suggestions, IperfSuggestion{
			Host:      d.IP,
			Hostname:  d.Hostname,
			Source:    source,
			LatencyMs: latency,
		})

		if len(suggestions) >= iperfMaxSuggestions {
			break
		}
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, suggestions)
}
