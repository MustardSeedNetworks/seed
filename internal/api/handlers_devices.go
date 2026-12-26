package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	discoverysettings "github.com/MustardSeedNetworks/seed/internal/discovery/settings"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/pipeline/publicip"
)

// Device discovery timing constants.
const (
	// vulnScanTimeoutMin is the timeout in minutes for vulnerability scanning operations.
	vulnScanTimeoutMin = 5
)

// ============================================================================
// Device Discovery Handlers (fixes #544 - split from handlers_discovery.go)
// ============================================================================

// DevicesResponse is GET /security/devices: every device in the registry
// and the registry's status.
type DevicesResponse struct {
	Devices []*discovery.DiscoveredDevice `json:"devices"`
	Status  DeviceDiscoveryStatusResponse `json:"status"`
}

// handleDevices returns discovered devices and status (fixes #702 - uses r.Context()).
func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, r) // fixes #694, #699
		return
	}

	if s.deviceDiscovery() == nil {
		writeErr(w, r, errDeviceDiscoveryNotRunning())
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, DevicesResponse{
		Devices: s.deviceDiscovery().GetDevices(),
		Status:  s.deviceScanStatus(),
	})
}

// DeviceScanResponse is POST /security/devices/scan: the scan runs in the
// background, so the answer only says whether this call started it.
type DeviceScanResponse struct {
	Message  string `json:"message"`
	Scanning bool   `json:"scanning"`
}

// handleDevicesScan triggers a network device scan (fixes #702 - uses r.Context()).
func (s *Server) handleDevicesScan(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.deviceDiscovery() == nil {
		writeErr(w, r, errDeviceDiscoveryNotRunning())
		return
	}

	if !s.requireScannableInterface(w, r, s.deviceDiscovery().GetInterfaceName(), actionDiscovery) {
		return
	}

	// Check if scan is already in progress
	if s.deviceDiscovery().IsScanning() {
		apierr.WriteJSON(
			w, r,
			logger,
			http.StatusOK,
			DeviceScanResponse{Message: "Scan already in progress", Scanning: true},
		)
		return
	}

	// Start scan in background (fixes #698 - timeout protection).
	// WithoutCancel inherits logging values from the request context but
	// detaches lifecycle so the scan outlives the HTTP request — users
	// shouldn't be able to kill an in-flight scan by closing their tab.
	s.lastDeviceScanFailure.Store(nil)
	go func(reqCtx context.Context) {
		bgLogger := logging.FromContext(reqCtx)
		ctx := context.WithoutCancel(reqCtx)

		bgLogger.InfoContext(reqCtx, "Starting background device scan")
		start := time.Now()
		defer func() {
			bgLogger.InfoContext(reqCtx,
				"Background device scan finished",
				"duration_ms",
				time.Since(start).Milliseconds(),
			)
		}()

		if err := s.deviceDiscovery().Scan(ctx); err != nil {
			failure := deviceScanFailure(err)
			s.lastDeviceScanFailure.Store(failure)
			bgLogger.ErrorContext(reqCtx, "Device scan failed",
				"event", "devices.scan.failed", "code", string(failure.Code), "error", err)
		} else {
			s.lastDeviceScanFailure.Store(nil)
		}

		// Auto-scan for vulnerabilities if enabled
		s.postScanVulnerabilityCheck(bgLogger)

		s.afterSweep(ctx, s.discoveryService().Enrich(s.deviceDiscovery().GetDevices()))

		// Notify SSE clients when scan completes
		s.sseHub().Broadcast(Message{
			Type: "deviceScanComplete",
			Payload: map[string]any{
				"deviceCount": s.deviceDiscovery().Count(),
				"timestamp":   time.Now().Format(time.RFC3339),
			},
		})
	}(r.Context())

	apierr.WriteJSON(w, r, logger, http.StatusOK, DeviceScanResponse{Message: "Scan started", Scanning: true})
}

// postScanVulnerabilityCheck runs vulnerability scans after device discovery if auto-scan is enabled.
// This method extracts business logic from the handler for better separation of concerns.
func (s *Server) postScanVulnerabilityCheck(logger *slog.Logger) {
	vuln := s.securitySettings.Vuln()
	if s.vulnScanner() == nil || !vuln.Enabled || !vuln.AutoScan {
		return
	}

	logger.Info(
		"Auto-scan: triggering vulnerability scan",
		"device_count",
		s.deviceDiscovery().Count(),
	)
	devices := inScanOrder(s.deviceDiscovery().GetDevices())

	vulnCtx, vulnCancel := context.WithTimeout(context.Background(), vulnScanTimeoutMin*time.Minute)
	defer vulnCancel()

	for _, device := range devices {
		if _, err := s.vulnScanner().ScanDevice(vulnCtx, device); err != nil {
			logger.Warn("Auto vulnerability scan failed", "device_ip", device.IP, "error", err)
		}
	}

	// Broadcast vulnerability results
	results := s.vulnScanner().GetAllVulnerabilities()
	s.sseHub().BroadcastCardUpdate("vulnerabilities", map[string]any{
		"results": results,
		"count":   len(results),
	})
	logger.Info("Auto-scan: completed vulnerability scan", "vulnerable_devices", len(results))
}

// DeviceDiscoveryStatusResponse is GET /security/devices/status: the device
// registry's status, plus why the last background scan failed when it did
// (the fleet error shape: what happened, its code, the next step).
type DeviceDiscoveryStatusResponse struct {
	discovery.Status

	LastError     string `json:"lastError,omitempty"`
	LastErrorCode string `json:"lastErrorCode,omitempty"`
	LastErrorHint string `json:"lastErrorHint,omitempty"`
}

// deviceScanStatus is the registry status with the last scan's failure.
func (s *Server) deviceScanStatus() DeviceDiscoveryStatusResponse {
	resp := DeviceDiscoveryStatusResponse{Status: *s.deviceDiscovery().GetStatus()}
	if f := s.lastDeviceScanFailure.Load(); f != nil {
		resp.LastError, resp.LastErrorCode, resp.LastErrorHint = f.Message, string(f.Code), f.Hint
	}
	return resp
}

// deviceScanFailure is what a failed background device scan tells the
// operator: the classified OS condition (no raw-socket privilege for ARP, the
// interface gone) or an internal fault pointing at the log.
func deviceScanFailure(err error) *apierr.Error {
	if e := classify.Cause(err); e != nil {
		return e
	}
	return apierr.Wrap(err, apierr.Internal, "The device scan stopped on an error before it finished.",
		"Start the scan again. If it fails again, the service log has the cause under event=devices.scan.failed.")
}

// errDeviceDiscoveryNotRunning is the degraded state with no device scanner.
func errDeviceDiscoveryNotRunning() *apierr.Error {
	return apierr.New(
		apierr.Unavailable,
		"Device discovery is not running: the device scanner did not start with the service.",
		"The service log from startup names the reason (often no raw-socket privilege); fix it, then restart the service.",
	)
}

// handleDevicesStatus returns the current device discovery status (fixes #702 - uses r.Context()).
func (s *Server) handleDevicesStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.deviceDiscovery() == nil {
		writeErr(w, r, errDeviceDiscoveryNotRunning())
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, s.deviceScanStatus())
}

// NetworkDiscoverySettingsResponse represents network discovery settings.
type NetworkDiscoverySettingsResponse struct {
	Enabled       bool   `json:"enabled"`
	ScanTimeoutMs int64  `json:"scanTimeoutMs"`
	OUIFilePath   string `json:"ouiFilePath"`

	// Direct options configuration (profiles removed in favor of direct settings).
	Options        OptionsResponse        `json:"options"`
	Timing         TimingResponse         `json:"timing"`
	Fingerprinting FingerprintingResponse `json:"fingerprinting"`
	IPv6Enabled    bool                   `json:"ipv6Enabled"`
}

// PassiveProtocolResponse represents granular passive protocol settings.
type PassiveProtocolResponse struct {
	LLDP bool `json:"lldp"`
	CDP  bool `json:"cdp"`
	EDP  bool `json:"edp"`
	NDP  bool `json:"ndp"`
}

// PortScanSettingsResponse represents port scanning settings.
type PortScanSettingsResponse struct {
	Enabled  bool   `json:"enabled"`
	Preset   string `json:"preset"`
	TCPPorts string `json:"tcpPorts"`
}

// OptionsResponse represents discovery options.
type OptionsResponse struct {
	PassiveProtocols PassiveProtocolResponse  `json:"passiveProtocols"`
	ARPScan          bool                     `json:"arpScan"`
	ICMPScan         bool                     `json:"icmpScan"`
	PortScan         PortScanSettingsResponse `json:"portScan"`
	Traceroute       bool                     `json:"traceroute"`
	SNMPQuery        bool                     `json:"snmpQuery"`
}

// TimingResponse represents discovery timing settings.
type TimingResponse struct {
	RescanIntervalMs int64 `json:"rescanIntervalMs"`
}

// FingerprintingResponse represents fingerprinting settings.
type FingerprintingResponse struct {
	Enabled       bool `json:"enabled"`
	OSDetection   bool `json:"osDetection"`
	ServiceProbes bool `json:"serviceProbes"`
}

// handleDevicesSettings handles GET/PUT for network discovery settings (fixes #702 - uses r.Context()).
func (s *Server) handleDevicesSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getDevicesSettings(w, r)
	case http.MethodPut:
		s.updateDevicesSettings(w, r)
	default:
		writeMethodNotAllowed(w, r) // fixes #694, #699
	}
}

// getDevicesSettings serves the current network-discovery settings. Thin
// transport (ADR-0020): read from the discovery-settings service, map the domain
// config to the wire DTO (duration → ms).
func (s *Server) getDevicesSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	apierr.WriteJSON(w, r, logger, http.StatusOK, discoveryConfigToResponse(s.discoverySettings.Settings()))
}

// updateDevicesSettings persists the network-discovery settings. Thin transport:
// decode the wire DTO, map it to the domain update, delegate the merge/persist to
// the service, and map a bad preset to 400 and a store or reload error to 500.
func (s *Server) updateDevicesSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodySizeJSON)

	var req NetworkDiscoverySettingsResponse
	if !decodeJSONStrict(w, r, &req, MaxBodySizeJSON) {
		return
	}

	before := discoveryConfigToResponse(s.discoverySettings.Settings())
	err := s.discoverySettings.Update(requestToDiscoveryUpdate(req))
	if errors.Is(err, discoverysettings.ErrInvalidPortPreset) {
		writeErr(
			w,
			r,
			apierr.Invalid("portScanPreset", "That port-scan preset does not exist.", "Choose common, secure, insecure or custom.").
				WithCause(err),
		)
		return
	}
	if errors.Is(err, discoverysettings.ErrScanTimeoutTooShort) {
		writeErr(w, r, localErr(
			r,
			apierr.InvalidInput,
			"errors.settings.scanTimeoutTooShort",
			"errors.settings.scanTimeoutTooShortHint",
		).WithField("scanTimeoutMs"))
		return
	}
	if err != nil {
		writeErr(w, r, osErr(r, err, "errors.settings.saveFailed"))
		return
	}
	recordSettingsAudit(s, r, auditDevicesUpdated, "devices", before,
		discoveryConfigToResponse(s.discoverySettings.Settings()))

	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
		Status:  statusSuccess,
		Message: "Network discovery settings updated",
	})
}

// discoveryConfigToResponse maps the domain discovery config to the wire DTO
// (duration → milliseconds). Pure transport serialization.
func discoveryConfigToResponse(cfg config.NetworkDiscoveryConfig) NetworkDiscoverySettingsResponse {
	return NetworkDiscoverySettingsResponse{
		Enabled:       cfg.Enabled,
		ScanTimeoutMs: cfg.ScanTimeout.Milliseconds(),
		OUIFilePath:   cfg.OUIFilePath,
		IPv6Enabled:   cfg.IPv6Enabled,
		Options: OptionsResponse{
			PassiveProtocols: PassiveProtocolResponse{
				LLDP: cfg.Options.PassiveProtocols.LLDP,
				CDP:  cfg.Options.PassiveProtocols.CDP,
				EDP:  cfg.Options.PassiveProtocols.EDP,
				NDP:  cfg.Options.PassiveProtocols.NDP,
			},
			ARPScan:  cfg.Options.ARPScan,
			ICMPScan: cfg.Options.ICMPScan,
			PortScan: PortScanSettingsResponse{
				Enabled:  cfg.Options.PortScan.Enabled,
				Preset:   string(cfg.Options.PortScan.Preset),
				TCPPorts: cfg.Options.PortScan.TCPPorts,
			},
			Traceroute: cfg.Options.Traceroute,
			SNMPQuery:  cfg.Options.SNMPQuery,
		},
		Timing: TimingResponse{
			RescanIntervalMs: cfg.Timing.RescanInterval.Milliseconds(),
		},
		Fingerprinting: FingerprintingResponse{
			Enabled:       cfg.Fingerprinting.Enabled,
			OSDetection:   cfg.Fingerprinting.OSDetection,
			ServiceProbes: cfg.Fingerprinting.ServiceProbes,
		},
	}
}

// requestToDiscoveryUpdate maps the wire DTO to the domain update model. Pure
// transport mapping; the field-specific merge rules live in the service.
func requestToDiscoveryUpdate(req NetworkDiscoverySettingsResponse) discoverysettings.Update {
	return discoverysettings.Update{
		Enabled:       req.Enabled,
		ScanTimeoutMs: req.ScanTimeoutMs,
		OUIFilePath:   req.OUIFilePath,
		IPv6Enabled:   req.IPv6Enabled,
		Options: discoverysettings.OptionsUpdate{
			PassiveProtocols: discoverysettings.PassiveProtocolsUpdate{
				LLDP: req.Options.PassiveProtocols.LLDP,
				CDP:  req.Options.PassiveProtocols.CDP,
				EDP:  req.Options.PassiveProtocols.EDP,
				NDP:  req.Options.PassiveProtocols.NDP,
			},
			ARPScan:  req.Options.ARPScan,
			ICMPScan: req.Options.ICMPScan,
			PortScan: discoverysettings.PortScanUpdate{
				Enabled:  req.Options.PortScan.Enabled,
				Preset:   req.Options.PortScan.Preset,
				TCPPorts: req.Options.PortScan.TCPPorts,
			},
			Traceroute: req.Options.Traceroute,
			SNMPQuery:  req.Options.SNMPQuery,
		},
		Timing: discoverysettings.TimingUpdate{
			RescanIntervalMs: req.Timing.RescanIntervalMs,
		},
		Fingerprinting: discoverysettings.FingerprintingUpdate{
			Enabled:       req.Fingerprinting.Enabled,
			OSDetection:   req.Fingerprinting.OSDetection,
			ServiceProbes: req.Fingerprinting.ServiceProbes,
		},
	}
}

// PublicIPResponse is GET and POST /telemetry/publicip: the checker's
// result served as it is, named for the API.
type PublicIPResponse publicip.Result

// handlePublicIP returns the public IPv4 and IPv6 addresses (fixes #702 - uses r.Context() for service calls).
func (s *Server) handlePublicIP(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.publicipChecker() == nil {
		writeErr(w, r, apierr.New(apierr.Unavailable,
			"The public IP check is not running: it did not start with the service.",
			"The service log from startup names the reason; fix it, then restart the service."))
		return
	}

	switch r.Method {
	case http.MethodGet:
		// Return cached result or fetch if cache expired (fixes #702 - passes context)
		result := s.publicipChecker().GetPublicIP(r.Context())
		apierr.WriteJSON(w, r, logger, http.StatusOK, (*PublicIPResponse)(result))

	case http.MethodPost:
		// Force refresh (fixes #702 - passes context)
		result := s.publicipChecker().Refresh(r.Context())
		apierr.WriteJSON(w, r, logger, http.StatusOK, (*PublicIPResponse)(result))

	default:
		writeMethodNotAllowed(w, r) // fixes #694, #699
	}
}
