package api

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	securitysettings "github.com/MustardSeedNetworks/seed/internal/security/settings"
)

// ============================================================================
// Request/Response Types and Handlers (fixes #544 - split from handlers.go)
// ============================================================================

// RogueDHCPResponse represents rogue DHCP detection status.
type RogueDHCPResponse struct {
	Enabled bool `json:"enabled"`
	Running bool `json:"running"`
	// Error is why the detector is turned on but does not run, and Hint what
	// to do about it.
	Error   string `json:"error,omitempty"`
	Hint    string `json:"hint,omitempty"`
	Message string `json:"message,omitempty"`
}

// RogueServersResponse contains the list of detected DHCP servers.
type RogueServersResponse struct {
	Servers         []RogueServer `json:"servers"`
	RogueCount      int           `json:"rogueCount"`
	AuthorizedCount int           `json:"authorizedCount"`
}

// RogueServer is the flat transport view of a detected DHCP server, mirroring
// dhcp.RogueServer's wire shape so the published schema does not depend on the
// dhcp domain package.
type RogueServer struct {
	IP           string    `json:"ip"`
	MAC          string    `json:"mac"`
	FirstSeen    time.Time `json:"firstSeen"`
	LastSeen     time.Time `json:"lastSeen"`
	OfferCount   int       `json:"offerCount"`
	IsAuthorized bool      `json:"isAuthorized"`
	// IsShared is true if other devices offer as this known server too, and the
	// list names no hardware address that tells which of them is the real one.
	IsShared bool `json:"isShared"`
}

// KnownDHCPServer is a DHCP server the operator vouches for. With no hardware
// address, only the address is compared.
type KnownDHCPServer struct {
	Address string `json:"address"`
	// HardwareAddresses are the devices that may offer as the server: the one
	// that sent the frame, which behind a relay is the router.
	HardwareAddresses []string `json:"hardwareAddresses"`
}

// toRogueServers maps detected DHCP servers onto their flat transport view.
func toRogueServers(servers []*dhcp.RogueServer) []RogueServer {
	out := make([]RogueServer, 0, len(servers))
	for _, srv := range servers {
		if srv == nil {
			continue
		}
		out = append(out, RogueServer{
			IP:           srv.IP,
			MAC:          srv.MAC,
			FirstSeen:    srv.FirstSeen,
			LastSeen:     srv.LastSeen,
			OfferCount:   srv.OfferCount,
			IsAuthorized: srv.IsAuthorized,
			IsShared:     srv.Shared,
		})
	}
	return out
}

// RogueDHCPConfigResponse contains the rogue DHCP detector configuration.
type RogueDHCPConfigResponse struct {
	Enabled          bool              `json:"enabled"`
	KnownServers     []KnownDHCPServer `json:"knownServers"`
	AlertOnDetection bool              `json:"alertOnDetection"`
	Interface        string            `json:"interface"`
}

// handleRogueDHCP starts/stops rogue DHCP detection (POST) or gets status (GET).
func (s *Server) handleRogueDHCP(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	switch r.Method {
	case http.MethodGet:
		resp := RogueDHCPResponse{
			Enabled: s.securitySettings.RogueEnabled(),
			Running: s.rogueDetector().IsRunning(),
		}
		if resp.Enabled && !resp.Running {
			problem := s.rogueProblem(r)
			resp.Error, resp.Hint = problem.Message, problem.Hint
		}
		apierr.WriteJSON(w, r, logger, http.StatusOK, resp)

	case http.MethodPost:
		s.handleRogueDHCPAction(w, r, logger, localizer)

	default:
		writeMethodNotAllowed(w, r)
	}
}

// rogueProblem says why the detector does not run although it is turned on.
func (s *Server) rogueProblem(r *http.Request) *apierr.Error {
	loc := i18n.FromRequest(r)
	refusal := s.interfaceRefusal(loc, s.rogueDetector().GetConfig().Interface, actionRogueDHCP)
	if refusal != nil {
		return refusal
	}
	if problem := classify.Cause(s.rogueDetector().Failure()); problem != nil {
		return problem
	}
	return localErr(r, apierr.Unavailable, "errors.rogueDhcp.notRunning", "errors.rogueDhcp.notRunningHint")
}

// handleRogueDHCPAction handles POST requests to start/stop rogue DHCP detection.
func (s *Server) handleRogueDHCPAction(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) {
	var req struct {
		Action string `json:"action"`
	}
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	resp := RogueDHCPResponse{Enabled: s.securitySettings.RogueEnabled()}

	switch strings.ToLower(req.Action) {
	case "start":
		s.handleRogueDHCPStart(w, r, logger, &resp)
	case "stop":
		s.handleRogueDHCPStop(w, r, logger, &resp)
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
	}
}

// handleRogueDHCPStart starts the rogue DHCP detector.
func (s *Server) handleRogueDHCPStart(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	resp *RogueDHCPResponse,
) {
	if !s.securitySettings.RogueEnabled() {
		writeErr(w, r, apierr.New(apierr.Precondition, "Rogue DHCP detection is turned off, so it cannot be started.",
			"Turn it on under Settings > Network & Discovery, then start it again."))
		return
	}
	if s.rogueDetector().IsRunning() {
		resp.Running = true
		resp.Message = "Rogue DHCP detector already running"
		apierr.WriteJSON(w, r, logger, http.StatusOK, *resp)
		return
	}
	if !s.requireApprovedInterface(w, r, s.rogueDetector().GetConfig().Interface, actionRogueDHCP) {
		return
	}
	if err := s.rogueDetector().Start(); err != nil {
		writeErr(w, r, osErrMsg(r, err, "The rogue DHCP detector could not start"))
		return
	}
	resp.Running = true
	resp.Message = "Rogue DHCP detector started"
	apierr.WriteJSON(w, r, logger, http.StatusOK, *resp)
}

// handleRogueDHCPStop stops the rogue DHCP detector.
func (s *Server) handleRogueDHCPStop(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	resp *RogueDHCPResponse,
) {
	if !s.rogueDetector().IsRunning() {
		resp.Running = false
		resp.Message = "Rogue DHCP detector not running"
		apierr.WriteJSON(w, r, logger, http.StatusOK, *resp)
		return
	}
	if err := s.rogueDetector().Stop(); err != nil {
		writeErr(w, r, internalErrMsg(r, err, "The rogue DHCP detector could not stop"))
		return
	}
	resp.Running = false
	resp.Message = "Rogue DHCP detector stopped"
	apierr.WriteJSON(w, r, logger, http.StatusOK, *resp)
}

// handleRogueDHCPServers returns the detected DHCP servers.
func (s *Server) handleRogueDHCPServers(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, r)
		return
	}

	servers := s.rogueDetector().GetDetectedServers()
	rogues := s.rogueDetector().GetRogueServers()
	apierr.WriteJSON(w, r, logger, http.StatusOK, RogueServersResponse{
		Servers:         toRogueServers(servers),
		RogueCount:      len(rogues),
		AuthorizedCount: len(servers) - len(rogues),
	})
}

// handleRogueDHCPConfig gets (GET) or updates (PUT) the rogue DHCP detector
// configuration. Thin transport (ADR-0020): delegates to the security-settings
// service, which owns the config merge/persist + live-detector sync.
func (s *Server) handleRogueDHCPConfig(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	switch r.Method {
	case http.MethodGet:
		apierr.WriteJSON(w, r, logger, http.StatusOK, rogueViewToResponse(s.securitySettings.RogueDHCP()))

	case http.MethodPut:
		var req struct {
			Enabled          *bool             `json:"enabled,omitempty"`
			KnownServers     []KnownDHCPServer `json:"knownServers,omitempty"`
			AlertOnDetection *bool             `json:"alertOnDetection,omitempty"`
		}
		if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
			return
		}
		before := rogueViewToResponse(s.securitySettings.RogueDHCP())
		err := s.securitySettings.UpdateRogueDHCP(securitysettings.RogueUpdate{
			Enabled:          req.Enabled,
			KnownServers:     storedKnownServers(req.KnownServers),
			AlertOnDetection: req.AlertOnDetection,
		})
		if invalid, ok := errors.AsType[securitysettings.KnownServerError](err); ok {
			writeErr(w, r, apierr.Invalid("knownServers", localizer.T("errors.rogueDhcp.invalidServer"),
				localizer.TWithData(knownServerHints()[invalid.Problem],
					map[string]any{"number": invalid.Number, "max": dhcp.MaxServerDevices}),
			).WithCause(err))
			return
		}
		if err != nil {
			writeErr(w, r, osErr(r, err, "errors.config.failedToSave"))
			return
		}
		s.syncRogueDetector()
		after := rogueViewToResponse(s.securitySettings.RogueDHCP())
		recordSettingsAudit(s, r, auditRogueDHCPUpdated, "rogue-dhcp", before, after)
		apierr.WriteJSON(w, r, logger, http.StatusOK, after)

	default:
		writeMethodNotAllowed(w, r)
	}
}

// knownServerHints is the catalog key that says how to correct each problem.
func knownServerHints() map[securitysettings.KnownServerProblem]string {
	return map[securitysettings.KnownServerProblem]string{
		securitysettings.KnownServerAddress:  "errors.rogueDhcp.invalidServerHint.address",
		securitysettings.KnownServerTwice:    "errors.rogueDhcp.invalidServerHint.twice",
		securitysettings.KnownServerHardware: "errors.rogueDhcp.invalidServerHint.hardware",
		securitysettings.KnownServerTooMany:  "errors.rogueDhcp.invalidServerHint.tooMany",
	}
}

// storedKnownServers maps the known servers of a request; nil leaves the stored ones.
func storedKnownServers(servers []KnownDHCPServer) []config.KnownDHCPServer {
	if servers == nil {
		return nil
	}
	out := make([]config.KnownDHCPServer, 0, len(servers))
	for _, server := range servers {
		out = append(out, config.KnownDHCPServer(server))
	}
	return out
}

// rogueViewToResponse maps the service read model to the wire DTO.
func rogueViewToResponse(v securitysettings.RogueView) RogueDHCPConfigResponse {
	known := make([]KnownDHCPServer, 0, len(v.KnownServers))
	for _, server := range v.KnownServers {
		known = append(known, KnownDHCPServer{
			Address:           server.Address,
			HardwareAddresses: append([]string{}, server.HardwareAddresses...),
		})
	}
	return RogueDHCPConfigResponse{
		Enabled:          v.Enabled,
		KnownServers:     known,
		AlertOnDetection: v.AlertOnDetection,
		Interface:        v.Interface,
	}
}

// GatewayPingResult is the ping outcome for a single gateway. It is the flat,
// self-contained value object shared by the IPv4 and IPv6 sides of a gateway
// test, so the transport contract never has to reference itself.
type GatewayPingResult struct {
	Gateway string `json:"gateway"`
	// GatewaySource is where the gateway address came from: "route" for a
	// default route in the routing table, "lease" for the router option of the
	// interface's DHCP lease when the kernel routes no default over it (#2759).
	GatewaySource gateway.Source `json:"gatewaySource,omitempty" jsonschema:"enum=route,enum=lease"`
	Reachable     bool           `json:"reachable"`
	Sent          int            `json:"sent"`
	Received      int            `json:"received"`
	LossPercent   float64        `json:"lossPercent"`
	MinTime       float64        `json:"minTime"`
	MaxTime       float64        `json:"maxTime"`
	AvgTime       float64        `json:"avgTime"`
	LastTime      float64        `json:"lastTime"`
	Status        string         `json:"status"`
}

// GatewayResponse represents the gateway ping test results for the API: the
// IPv4 gateway result (promoted to the top level) plus the IPv6 gateway result
// when one is detected. It is non-recursive — the IPv6 sibling is a flat
// GatewayPingResult and carries no further nesting — which keeps the published
// schema acyclic.
type GatewayResponse struct {
	GatewayPingResult

	IPv6 *GatewayPingResult `json:"ipv6,omitempty"`
}

// handleGateway performs gateway ping testing and returns results.
func (s *Server) handleGateway(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if s.gatewayTester() == nil {
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.Unavailable,
				"errors.security.gatewayTesterUnavailable",
				"errors.service.notAvailableHint",
			),
		) // fixes #694
		return
	}

	// Check if requested interface has connectivity via link monitor
	currentIface := s.getInterfaceFromRequest(r)
	if currentIface != "" && s.linkMonitor() != nil {
		// If link is down, return disconnected status
		if !s.linkMonitor().IsUp() {
			resp := GatewayResponse{
				Gateway:   "",
				Reachable: false,
				Status:    "disconnected",
			}
			apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
			return
		}
	}

	// Perform IPv4 gateway ping test
	stats := s.gatewayTester().Test(r.Context())
	if stats == nil {
		return // nobody waits for the answer any more
	}

	resp := GatewayResponse{
		Gateway:       stats.Gateway,
		GatewaySource: stats.Source,
		Reachable:     stats.Reachable,
		Sent:          stats.Sent,
		Received:      stats.Received,
		LossPercent:   stats.LossPercent,
		MinTime:       stats.MinTime,
		MaxTime:       stats.MaxTime,
		AvgTime:       stats.AvgTime,
		LastTime:      stats.LastTime,
		Status:        string(stats.Status),
	}

	// The IPv6 half of the card answers for the same interface as the IPv4
	// half; a system-wide read named another link's router (#2759).
	ipv6Gateway, err := gateway.DetectGatewayIPv6ForInterface(s.gatewayTester().GetInterface())
	if err != nil && !errors.Is(err, gateway.ErrNoGateway) {
		logger.WarnContext(r.Context(), "IPv6 gateway detection failed", "error", err)
	}
	if err == nil {
		// Create a temporary tester for IPv6
		ipv6Tester := gateway.NewTester(gateway.DefaultThresholds())
		defer ipv6Tester.Close()
		ipv6Tester.SetGateway(ipv6Gateway)
		ipv6Stats := ipv6Tester.Test(r.Context())
		if ipv6Stats == nil {
			return
		}

		resp.IPv6 = &GatewayPingResult{
			Gateway:       ipv6Stats.Gateway,
			GatewaySource: gateway.SourceRoute,
			Reachable:     ipv6Stats.Reachable,
			Sent:          ipv6Stats.Sent,
			Received:      ipv6Stats.Received,
			LossPercent:   ipv6Stats.LossPercent,
			MinTime:       ipv6Stats.MinTime,
			MaxTime:       ipv6Stats.MaxTime,
			AvgTime:       ipv6Stats.AvgTime,
			LastTime:      ipv6Stats.LastTime,
			Status:        string(ipv6Stats.Status),
		}
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// VLANResponse represents the VLAN information for the API.

// SNMPSettingsResponse represents the SNMP transport settings. Credentials are
// not part of it: they belong to the device-credential vault and its own
// endpoints, and this response used to hand every reader the community strings
// the daemon put on the wire (#1799).
type SNMPSettingsResponse struct {
	Timeout int `json:"timeout"` // milliseconds
	Retries int `json:"retries"`
	Port    int `json:"port"`
}

// handleSNMPSettings handles GET/PUT for SNMP settings.
func (s *Server) handleSNMPSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getSNMPSettings(w, r)
	case http.MethodPut:
		s.updateSNMPSettings(w, r)
	default:
		writeMethodNotAllowed(w, r) // fixes #694
	}
}

// getSNMPSettings serves the SNMP settings with passwords masked. Thin transport.
func (s *Server) getSNMPSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	apierr.WriteJSON(w, r, logger, http.StatusOK, snmpViewToResponse(s.securitySettings.SNMP()))
}

// updateSNMPSettings persists the SNMP transport settings.
func (s *Server) updateSNMPSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req SNMPSettingsResponse
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	before := snmpViewToResponse(s.securitySettings.SNMP())
	switch err := s.securitySettings.UpdateSNMP(snmpRequestToUpdate(req)); {
	case err != nil:
		writeErr(w, r, osErr(r, err, "errors.config.failedToSave"))
	default:
		recordSettingsAudit(
			s,
			r,
			auditSNMPUpdated,
			"snmp",
			before,
			snmpViewToResponse(s.securitySettings.SNMP()),
		)
		apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
			Status: statusSuccess, Message: "SNMP settings updated",
		})
	}
}

// snmpViewToResponse maps the service read model to the wire DTO.
func snmpViewToResponse(v securitysettings.SNMPView) SNMPSettingsResponse {
	return SNMPSettingsResponse{Timeout: v.TimeoutMs, Retries: v.Retries, Port: v.Port}
}

// snmpRequestToUpdate maps the wire DTO to the domain update model.
func snmpRequestToUpdate(req SNMPSettingsResponse) securitysettings.SNMPUpdate {
	return securitysettings.SNMPUpdate{TimeoutMs: req.Timeout, Retries: req.Retries, Port: req.Port}
}
