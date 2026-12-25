package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/capabilities"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/export"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/system"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

// Log retrieval constants.
const (
	// maxLogLinesLimit is the maximum number of log lines that can be requested.
	maxLogLinesLimit = 1000
)

// StatusResponse represents the system status.
type StatusResponse struct {
	Status     string `json:"status"`
	Version    string `json:"version"`
	Uptime     int64  `json:"uptime"`
	Interface  string `json:"interface"`
	IsWireless bool   `json:"isWireless"`
	// ICMPAvailable is a privilege check, not a platform one: whether this
	// process can open a raw socket. Kept distinct from Capabilities, which
	// answers whether the operating system supports a feature at all.
	ICMPAvailable bool `json:"icmpAvailable"`
	// Capabilities is what this platform can do, from internal/capabilities
	// (#749). The same source renders HARDWARE.md's matrix, so the UI and the
	// document cannot disagree.
	Capabilities []capabilities.Entry `json:"capabilities"`
}

// handleStatus returns the system status (fixes #544 - split from handlers.go).
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	// Check if current interface is wireless
	isWireless := false
	if s.wifiManager() != nil {
		isWireless = s.wifiManager().IsWireless()
	}

	resp := StatusResponse{
		Status:        "ok",
		Version:       version.GetVersion(),
		Interface:     s.currentInterface(),
		IsWireless:    isWireless,
		ICMPAvailable: s.icmpAvailable,
		Capabilities:  capabilities.Report(),
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// ExportResponse is GET /reporting/export: the diagnostic export document,
// served as the export use-case builds it.
type ExportResponse export.Data

// handleExport exports current diagnostic data as JSON (fixes #544 - split from
// handlers.go). Accepts optional query parameter: ?interface=eth0. Thin transport
// (ADR-0020): the export-assembly fan-out lives in the export use-case.
func (s *Server) handleExport(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	data, err := s.exportService.Build(r.Context(), s.getInterfaceFromRequest(r), version.GetVersion())
	if err != nil {
		writeErr(w, r, osErrMsg(r, err, "The network interfaces could not be read to build the export."))
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", "attachment; filename=seed-export.json")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if encErr := encoder.Encode(ExportResponse(data)); encErr != nil {
		logger.ErrorContext(r.Context(), "Error encoding export response", "error", encErr)
	}
}

// LogFileResponse is the answer of GET /api/v1/reporting/logs: the tail of the
// daemon's log file.
type LogFileResponse struct {
	Path  string   `json:"path"`
	Lines []string `json:"lines"`
}

// handleLogs returns the tail of the application log file for troubleshooting (fixes #544 - split from handlers.go).
// The log names accounts, client addresses and hosts, so reading it takes an
// administrator, here and in the other log handlers.
func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	if !s.requireRole(w, r, roles.Admin) {
		return
	}
	logger := logging.FromContext(r.Context())

	if s.logPath == "" {
		writeErr(
			w,
			r,
			apierr.New(
				apierr.Unavailable,
				"The daemon was started without a log file, so there is no log to read.",
				"Restart the service; the startup output names the log file it writes. If this repeats, set `logging.file` in the configuration.",
			),
		)
		return
	}

	linesParam := r.URL.Query().Get("lines")
	maxLines := 200
	if linesParam != "" {
		if n, err := strconv.Atoi(linesParam); err == nil && n > 0 {
			if n > maxLogLinesLimit {
				n = maxLogLinesLimit
			}
			maxLines = n
		}
	}

	const maxBytes int64 = 500 * 1024 // limit read size to 500KB
	lines, err := readLastLines(s.logPath, maxBytes, maxLines)
	if err != nil {
		writeErr(w, r, osErrMsg(r, err, "The log file could not be read."))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, LogFileResponse{Path: s.logPath, Lines: lines})
}

// HealthResponse is the liveness answer of GET /api/v1/health.
type HealthResponse struct {
	Status string  `json:"status"`
	Uptime float64 `json:"uptime"` // seconds since the daemon started
}

// handleHealth handles GET /api/health - simple liveness check for load balancers (fixes #540, #544).
// Returns 200 OK if server is running, minimal response for fast health checks.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	// Simple health check - just return OK
	// For detailed health, use /api/system/health
	apierr.WriteJSON(w, r, logger, http.StatusOK, HealthResponse{
		Status: "ok",
		Uptime: time.Since(s.startTime).Seconds(),
	})
}

// LivenessResponse is GET /health/live: the process is up and serving.
type LivenessResponse struct {
	Status string `json:"status"` // always "ok"
}

// ReadinessCheck is the outcome of one dependency check in ReadinessResponse.
type ReadinessCheck struct {
	Status string `json:"status"` // "ok", "pending", "warning" or "error"
	Error  string `json:"error,omitempty"`
}

// ReadinessResponse is GET /health/ready: whether the daemon can serve
// traffic. Each check names a dependency and carries a fixed reason when it
// fails, never the underlying error.
type ReadinessResponse struct {
	Status string                    `json:"status"` // "ready" or "not_ready"
	Checks map[string]ReadinessCheck `json:"checks"`
}

// handleHealthLive is the unauthenticated liveness probe for load balancers
// and orchestrators.
func (s *Server) handleHealthLive(w http.ResponseWriter, r *http.Request) {
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, LivenessResponse{Status: "ok"})
}

// readinessTimeout bounds the database ping so a wedged store fails the probe
// instead of hanging it.
const readinessTimeout = 2 * time.Second

// handleHealthReady is the unauthenticated readiness probe: 200 when the
// database answers and the alert pipeline has primed its state after
// start-up, 503 otherwise.
func (s *Server) handleHealthReady(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	database := ReadinessCheck{Status: "ok"}
	if err := s.persist.Ping(r.Context(), readinessTimeout); err != nil {
		logger.WarnContext(r.Context(), "readiness: database check failed", "error", err)
		database = ReadinessCheck{Status: "error", Error: "database unavailable"}
	}
	// Until the replay finishes, a device that went down across the restart
	// would not alert (D-SEED-164).
	replay := ReadinessCheck{Status: "ok"}
	if s.alertReplay != nil && s.alertReplay.ReplayPending() {
		replay = ReadinessCheck{Status: "pending", Error: "alert state is still being restored"}
	}

	resp := ReadinessResponse{Status: "ready", Checks: map[string]ReadinessCheck{
		"database":     database,
		"alert_replay": replay,
		"license":      s.licenseReadiness(),
	}}
	code := http.StatusOK
	if database.Status != "ok" || replay.Status != "ok" {
		resp.Status = "not_ready"
		code = http.StatusServiceUnavailable
	}
	apierr.WriteJSON(w, r, logger, code, resp)
}

// licenseReadiness is at most a warning: without a usable license Seed runs as
// Free, so the license never makes it not ready.
func (s *Server) licenseReadiness() ReadinessCheck {
	switch {
	case s.licenseMgr == nil:
		return ReadinessCheck{
			Status: "warning", Error: "licensing cannot start on this computer; `seed license status` says why",
		}
	case !s.licenseMgr.LoadStatus().Usable():
		return ReadinessCheck{
			Status: "warning", Error: "the saved license cannot be used; `seed license status` says why",
		}
	default:
		return ReadinessCheck{Status: "ok"}
	}
}

// SystemHealthResponse is GET /telemetry/system/health: the host's resource
// usage, the daemon's version and uptime, and which background services run.
type SystemHealthResponse struct {
	System      system.Health                   `json:"system"`
	Application SystemHealthApplicationResponse `json:"application"`
	Services    SystemHealthServicesResponse    `json:"services"`
	DataDisk    *app.DataDisk                   `json:"dataDisk,omitempty"` // absent when it cannot be read
}

// SystemHealthApplicationResponse is the daemon half of the health answer.
type SystemHealthApplicationResponse struct {
	Version string  `json:"version"`
	Uptime  float64 `json:"uptime"` // seconds since the daemon started
}

// SystemHealthServicesResponse says which background services are running.
type SystemHealthServicesResponse struct {
	DiscoveryService bool `json:"discoveryService"`
	LinkMonitor      bool `json:"linkMonitor"`
	SSEHub           bool `json:"sseHub"`
}

// handleSystemHealth handles GET /api/v1/telemetry/system/health (#540, #544).
func (s *Server) handleSystemHealth(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	health, err := s.health.Health()
	if err != nil {
		writeErr(w, r, osErrMsg(r, err, "The host's resource usage could not be read."))
		return
	}

	var dataDisk *app.DataDisk
	if s.persistence() != nil {
		if d, diskErr := app.CheckDataDisk(r.Context(), s.persistence()); diskErr != nil {
			logger.DebugContext(r.Context(), "Data disk check failed", "error", diskErr)
		} else {
			dataDisk = &d
		}
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, SystemHealthResponse{
		DataDisk: dataDisk,
		System:   *health,
		Application: SystemHealthApplicationResponse{
			Version: version.GetVersion(),
			Uptime:  time.Since(s.startTime).Seconds(),
		},
		Services: SystemHealthServicesResponse{
			DiscoveryService: s.discoveryService() != nil && s.discoveryService().IsRunning(),
			LinkMonitor:      s.linkMonitor() != nil,
			SSEHub:           s.sseHub() != nil,
		},
	})
}
