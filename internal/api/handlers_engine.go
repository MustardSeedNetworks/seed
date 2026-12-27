package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/devices"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ============================================================================
// Discovery Engine Handlers (new unified discovery system)
//
// These handlers are pure transport (ADR-0020): they decode/validate the
// request, call one devices use-case method, and encode the response or map a
// use-case sentinel to its HTTP status. The orchestration and the engine-nil
// degraded behavior live in internal/discovery/devices; the engine adapter lives
// in the composition root (internal/app).
// ============================================================================

// EngineDiscoveryResponse contains discovery engine results.
type EngineDiscoveryResponse struct {
	Devices      []*discovery.DiscoveredDevice `json:"devices"`
	Stats        *discovery.EngineStats        `json:"stats"`
	ScanResult   *discovery.ScanResult         `json:"scanResult,omitempty"`
	Capabilities discovery.EngineCapabilities  `json:"capabilities"`
}

// EngineScanRequest contains options for an engine scan.
type EngineScanRequest struct {
	// Scan type: "quick" or "full"
	ScanType string `json:"scanType"`

	// Discovery options
	IncludeWired     bool `json:"includeWired"`
	IncludeWiFi      bool `json:"includeWifi"`
	IncludeBluetooth bool `json:"includeBluetooth"`

	// Enrichment options (full scan)
	IncludeSNMP      bool `json:"includeSnmp"`
	IncludePortScan  bool `json:"includePortScan"`
	IncludeProfiling bool `json:"includeProfiling"`
	IncludeNameRes   bool `json:"includeNameRes"`
	IncludeVulnScan  bool `json:"includeVulnScan"`

	// Fresh scan triggers
	FreshWiredScan     bool `json:"freshWiredScan"`
	FreshWiFiScan      bool `json:"freshWifiScan"`
	FreshBluetoothScan bool `json:"freshBluetoothScan"`

	// Port-scan + timing config, folded from the pipeline orchestrator
	// (ADR-0007, Phase 7 S4). Empty PortScanIntensity = engine default
	// (profiler config left unchanged). Intensity is one of
	// off/quick/standard/comprehensive/custom; TimingProfile is one of
	// polite/normal/aggressive.
	PortScanIntensity   string `json:"portScanIntensity,omitempty"`
	PortScanCustomPorts []int  `json:"portScanCustomPorts,omitempty"`
	TimingProfile       string `json:"timingProfile,omitempty"`

	// AcknowledgeIDsRisk is the job-params equivalent of the
	// X-Acknowledge-Ids-Risk header the pipeline endpoint requires for
	// comprehensive scans (which may trip IDS/IPS). The direct
	// /discovery/engine/scan handler reads the header; the engine-scan job
	// reads this field, since a job carries no request headers to its run.
	AcknowledgeIDsRisk bool `json:"acknowledgeIdsRisk,omitempty"`
}

// engineResponse assembles the wire response from a use-case snapshot.
func engineResponse(snap devices.Snapshot) EngineDiscoveryResponse {
	return EngineDiscoveryResponse{
		Devices:      snap.Devices,
		Stats:        snap.Stats,
		ScanResult:   snap.ScanResult,
		Capabilities: snap.Capabilities,
	}
}

// errEngineUnavailable is the degraded path: the engine was not built at
// startup, so no discovery route can answer until the service restarts.
func errEngineUnavailable() *apierr.Error {
	return apierr.New(apierr.Unavailable,
		"Device discovery is not running: the discovery engine did not start with the service.",
		"The service log from startup names the reason; fix it, then restart the service.")
}

// errScanInProgress is a second scan requested while one runs.
func errScanInProgress() *apierr.Error {
	return apierr.New(apierr.Conflict,
		"A discovery scan is already running.",
		"Wait for it to finish; its devices appear on the Devices page as they are found.")
}

// writeEngineError maps a devices use-case sentinel to its response.
func writeEngineError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, devices.ErrUnavailable):
		writeErr(w, r, errEngineUnavailable().WithCause(err))
	case errors.Is(err, devices.ErrDeviceNotFound):
		writeErr(w, r, apierr.Wrap(err, apierr.NotFound,
			"That device is not in the discovery registry.",
			"It may have aged out; run a scan, then open it from the Devices page."))
	default:
		writeErr(w, r, apierr.Wrap(err, apierr.Internal,
			"The discovery engine could not read its device registry.",
			"Retry once. If it fails again, report it with the request ID shown here."))
	}
}

// writeEngineScanError maps a scan error to its response: the availability and
// in-progress sentinels keep their own code, an operating-system condition
// (no raw-socket privilege, interface gone, no route) says which and what to
// run, and anything else is an internal fault naming the scan.
func writeEngineScanError(w http.ResponseWriter, r *http.Request, scanName string, err error) {
	switch {
	case errors.Is(err, devices.ErrUnavailable):
		writeErr(w, r, errEngineUnavailable().WithCause(err))
	case errors.Is(err, devices.ErrScanInProgress):
		writeErr(w, r, errScanInProgress().WithCause(err))
	default:
		if e := classify.Cause(err); e != nil {
			writeErr(w, r, e)
			return
		}
		writeErr(w, r, apierr.Wrap(
			err,
			apierr.Internal,
			fmt.Sprintf("The %s stopped on an internal error before it finished.", scanName),
			"Retry the scan. If it fails again, report it with the request ID shown here; the service log has the cause.",
		))
	}
}

// handleEngineDiscovery returns all devices from the discovery engine registry.
//
// GET /api/v1/discovery/engine returns all discovered devices.
//
// The response includes:
// - All devices from the unified registry
// - Engine statistics
// - Last scan result summary
// - Available capabilities
//
// Authentication: Required
// Rate limiting: None (read-only operation).
func (s *Server) handleEngineDiscovery(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	snap, err := s.discoveryDevices.Snapshot()
	if err != nil {
		writeEngineError(w, r, err)
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, engineResponse(snap))
}

// maxEngineCustomPorts bounds an engine-scan custom port list so a single
// request can't queue an unbounded scan.
const maxEngineCustomPorts = 1024

// errIDsRiskUnacknowledged signals that a comprehensive scan was requested
// without the IDS-risk acknowledgment. Callers map it to 428 (the direct
// endpoint) or surface it as a job error; ordinary validation failures map to
// 400.
var errIDsRiskUnacknowledged = errors.New(
	"comprehensive port scanning may trigger IDS/IPS alerts; acknowledge the risk to proceed",
)

// validateEngineScanConfig enforces, for the engine scan paths, the same guards
// the pipeline applies to risky scan configuration (ADR-0007 fold, S4):
//   - comprehensive intensity requires an explicit IDS-risk acknowledgment
//     (acknowledged = X-Acknowledge-Ids-Risk header on the direct endpoint, or
//     the acknowledgeIdsRisk param on the engine-scan job);
//   - custom ports are only valid with custom intensity, must each be in
//     1..65535, and are bounded in number.
func validateEngineScanConfig(req EngineScanRequest, acknowledged bool) error {
	if req.PortScanIntensity == string(discovery.PortScanComprehensive) && !acknowledged {
		return errIDsRiskUnacknowledged
	}
	if len(req.PortScanCustomPorts) == 0 {
		return nil
	}
	if req.PortScanIntensity != string(discovery.PortScanCustom) {
		return fmt.Errorf("custom ports require portScanIntensity=%q", discovery.PortScanCustom)
	}
	if len(req.PortScanCustomPorts) > maxEngineCustomPorts {
		return fmt.Errorf("too many custom ports: %d (max %d)",
			len(req.PortScanCustomPorts), maxEngineCustomPorts)
	}
	for _, p := range req.PortScanCustomPorts {
		if p < 1 || p > 65535 {
			return fmt.Errorf("custom port out of range: %d (must be 1..65535)", p)
		}
	}
	return nil
}

// dedupePorts returns the input with duplicates removed, order preserved.
func dedupePorts(ports []int) []int {
	if len(ports) == 0 {
		return ports
	}
	seen := make(map[int]struct{}, len(ports))
	out := make([]int, 0, len(ports))
	for _, p := range ports {
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

// scanOptsFromRequest builds discovery scan options from a request: the
// quick/full default plus the per-feature overrides. Shared by the engine-scan
// handler and the engine-scan job kind so both produce identical options.
func scanOptsFromRequest(req EngineScanRequest) *discovery.ScanOptions {
	var opts *discovery.ScanOptions
	if req.ScanType == "full" {
		opts = discovery.DefaultFullScanOpts()
	} else {
		opts = discovery.DefaultQuickScanOpts()
	}
	opts.IncludeWired = req.IncludeWired
	opts.IncludeWiFi = req.IncludeWiFi
	opts.IncludeBluetooth = req.IncludeBluetooth
	opts.IncludeSNMP = req.IncludeSNMP
	opts.IncludePortScan = req.IncludePortScan
	opts.IncludeProfiling = req.IncludeProfiling
	opts.IncludeNameRes = req.IncludeNameRes
	opts.IncludeVulnScan = req.IncludeVulnScan
	opts.FreshWiredScan = req.FreshWiredScan
	opts.FreshWiFiScan = req.FreshWiFiScan
	opts.FreshBluetoothScan = req.FreshBluetoothScan
	opts.PortScanIntensity = discovery.PortScanIntensity(req.PortScanIntensity)
	opts.PortScanCustomPorts = dedupePorts(req.PortScanCustomPorts)
	opts.TimingProfile = discovery.ScanTimingProfile(req.TimingProfile)
	return opts
}

// parseEngineScanOpts decodes and validates the optional scan body, applying
// the same IDS-risk + custom-port guards as the engine-scan job. On a bad or
// unacknowledged request it writes the error response (a precondition for the
// IDS gate, invalid input otherwise) and returns ok=false. An empty body yields
// a quick scan.
func parseEngineScanOpts(w http.ResponseWriter, r *http.Request) (*discovery.ScanOptions, bool) {
	if r.ContentLength <= 0 {
		return discovery.DefaultQuickScanOpts(), true
	}
	// Note: previously this handler leaked the json parser error into the
	// `details` field; the strict helper drops that (the structured WARN log
	// retains the diagnostic).
	var req EngineScanRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return nil, false
	}
	acknowledged := r.Header.Get("X-Acknowledge-Ids-Risk") == "true"
	if err := validateEngineScanConfig(req, acknowledged); err != nil {
		if errors.Is(err, errIDsRiskUnacknowledged) {
			writeErr(w, r, apierr.Wrap(
				err,
				apierr.Precondition,
				"A comprehensive port scan can trip IDS/IPS alerts, and the risk was not acknowledged.",
				"Acknowledge the IDS/IPS risk in the scan options (the `X-Acknowledge-Ids-Risk: true` header on the API), or choose a lighter intensity.",
			))
			return nil, false
		}
		writeErr(w, r, apierr.Invalid("portScanCustomPorts", err.Error(),
			"Use custom ports only with the custom intensity, at most 1024 of them, each from 1 to 65535."))
		return nil, false
	}
	return scanOptsFromRequest(req), true
}

// handleEngineScan triggers a discovery engine scan.
//
// POST /api/v1/discovery/engine/scan triggers a new scan.
// Without a body, performs a quick scan.
// With a body, can specify scan options.
//
// Quick scan: Correlation of existing data, fast
// Full scan: Fresh discovery + enrichment + assessment
//
// Authentication: Required
// Rate limiting: Yes (scans can be resource intensive).
func (s *Server) handleEngineScan(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	// Probe availability + in-progress before parsing the body so the engine-nil
	// 503 and the in-progress 409 precede any request-validation error (the order
	// the engine handler tests pin).
	if !s.discoveryDevices.Available() {
		writeErr(w, r, errEngineUnavailable())
		return
	}
	if s.discoveryDevices.Scanning() {
		writeErr(w, r, errScanInProgress())
		return
	}

	opts, ok := parseEngineScanOpts(w, r)
	if !ok || !s.requireDiscoveryInterface(w, r, opts) {
		return
	}
	// Anyone signed in may scan the own network as Seed is set up to; other
	// ports, another intensity or another pace take an operator.
	chosen := opts.PortScanIntensity != "" || len(opts.PortScanCustomPorts) > 0 || opts.TimingProfile != ""
	if chosen && !s.requireRole(w, r, roles.Operator) {
		return
	}

	snap, err := s.discoveryDevices.Scan(r.Context(), opts)
	if err != nil {
		writeEngineScanError(w, r, "scan", err)
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, engineResponse(snap))
}

// requireDiscoveryInterface refuses a scan that sweeps the wired network
// afresh when its interface is not approved. A scan that only correlates
// what discovery already holds sends nothing and passes.
func (s *Server) requireDiscoveryInterface(w http.ResponseWriter, r *http.Request, opts *discovery.ScanOptions) bool {
	if !opts.IncludeWired || !opts.FreshWiredScan || s.deviceDiscovery() == nil {
		return true
	}
	return s.requireScannableInterface(w, r, s.deviceDiscovery().GetInterfaceName(), actionDiscovery)
}

// scanType indicates the type of scan to perform.
type scanType int

const (
	scanTypeQuick scanType = iota
	scanTypeFull
)

// executeScan runs a quick or full scan and writes the response. The use-case
// applies the availability + in-progress guards in order, so the handler maps
// the resulting sentinels to status.
func (s *Server) executeScan(w http.ResponseWriter, r *http.Request, st scanType) {
	logger := logging.FromContext(r.Context())

	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, r)
		return
	}

	var snap devices.Snapshot
	var err error
	var scanName string

	switch st {
	case scanTypeQuick:
		scanName = "quick scan"
		snap, err = s.discoveryDevices.QuickScan(r.Context())
	case scanTypeFull:
		if !s.requireDiscoveryInterface(w, r, discovery.DefaultFullScanOpts()) {
			return
		}
		scanName = "full scan"
		snap, err = s.discoveryDevices.FullScan(r.Context())
	}

	if err != nil {
		writeEngineScanError(w, r, scanName, err)
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, engineResponse(snap))
}

// handleEngineQuickScan triggers a quick discovery scan.
//
// POST /api/v1/discovery/engine/quick triggers a quick scan.
// Uses cached data and performs correlation only.
//
// Authentication: Required
// Rate limiting: Yes.
func (s *Server) handleEngineQuickScan(w http.ResponseWriter, r *http.Request) {
	s.executeScan(w, r, scanTypeQuick)
}

// handleEngineFullScan triggers a comprehensive full scan.
//
// POST /api/v1/discovery/engine/full triggers a full discovery scan:
// - Fresh wired/WiFi/Bluetooth discovery
// - SNMP data collection
// - Port scanning
// - Vulnerability assessment
// - Device correlation
//
// This can take several minutes depending on network size.
//
// Authentication: Required
// Rate limiting: Yes (resource intensive).
func (s *Server) handleEngineFullScan(w http.ResponseWriter, r *http.Request) {
	s.executeScan(w, r, scanTypeFull)
}

// handleEngineStats returns discovery engine statistics.
//
// GET /api/v1/discovery/engine/stats returns engine metrics.
//
// Authentication: Required
// Rate limiting: None (read-only).
func (s *Server) handleEngineStats(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	stats, err := s.discoveryDevices.Stats()
	if err != nil {
		writeEngineError(w, r, err)
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, stats)
}

// handleEngineCapabilities returns discovery engine capabilities.
//
// GET /api/v1/discovery/engine/capabilities returns what the engine can do.
//
// Authentication: Required
// Rate limiting: None (read-only).
func (s *Server) handleEngineCapabilities(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	caps, err := s.discoveryDevices.Capabilities()
	if err != nil {
		writeEngineError(w, r, err)
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, caps)
}

// handleEngineDevice returns a specific device by MAC address.
//
// GET /api/v1/discovery/engine/device/{mac} returns device details.
//
// Path parameter:
//   - mac: Device MAC address (any format: AA:BB:CC:DD:EE:FF or aa-bb-cc-dd-ee-ff)
//
// Authentication: Required
// Rate limiting: None (read-only).
func (s *Server) handleEngineDevice(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if !s.discoveryDevices.Available() {
		writeErr(w, r, errEngineUnavailable())
		return
	}

	device, err := s.discoveryDevices.Device(r.PathValue("mac"))
	if err != nil {
		writeEngineError(w, r, err)
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, device)
}

// handleEngineEvents streams discovery engine events via SSE.
//
// GET /api/v1/discovery/engine/events sends one frame per event, named by the
// event's type (device.discovered, scan.completed, …) with the discovery.Event
// as its JSON data.
//
// Authentication: Required
// Rate limiting: None (streaming endpoint).
func (s *Server) handleEngineEvents(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	// Availability is checked before any SSE headers are written so the engine-nil
	// case can still return a 503 status.
	if !s.discoveryDevices.Available() {
		writeErr(w, r, errEngineUnavailable())
		return
	}

	// Check if SSE is supported
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(
			w,
			r,
			localErr(r, apierr.Precondition, "errors.sse.streamingUnsupported", "errors.sse.streamingUnsupportedHint"),
		)
		return
	}

	// The subscriber only queues the frame, in the order of the events; pumpSSE
	// is the one writer. A full backlog drops, re-syncable with
	// GET /discovery/engine.
	ch := make(chan []byte, sseFrameBuffer)
	id, err := s.discoveryDevices.Subscribe(func(event *discovery.Event) {
		data, marshalErr := json.Marshal(event)
		if marshalErr != nil {
			return
		}
		select {
		case ch <- sseFrame(string(event.Type), data):
		default:
		}
	})
	if err != nil {
		writeEngineError(w, r, err)
		return
	}
	defer s.discoveryDevices.Unsubscribe(id)

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	if _, err = w.Write([]byte(": ready\n\n")); err != nil {
		return
	}
	flusher.Flush()

	pumpSSE(r.Context(), w, flusher, ch, logger)
}
