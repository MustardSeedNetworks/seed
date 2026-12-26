package api

import (
	"net/http"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// ============================================================================
// LLDP/CDP/EDP Discovery Handlers (fixes #544 - handlers split by feature)
// ============================================================================

// DiscoveryResponse contains the status and results of network discovery operations.
type DiscoveryResponse struct {
	Interface string                  `json:"interface"` // Interface used for discovery
	Running   bool                    `json:"running"`   // True if discovery managers are actively capturing
	Neighbors []DiscoveryNeighborInfo `json:"neighbors"` // All discovered neighbors (deduplicated by ChassisID + PortID)
}

// DiscoveryNeighborInfo represents a single discovered neighbor device in the API response.
//
// Information is gathered from link-layer discovery protocol advertisements (LLDP/CDP/EDP).
// Not all fields are present in every protocol - optional fields are omitted when empty.
type DiscoveryNeighborInfo struct {
	Protocol          string   `json:"protocol"`                    // "lldp", "cdp", or "edp" (lowercase; FDP arrives via SNMP, not this endpoint)
	ChassisID         string   `json:"chassisId"`                   // Unique identifier for the neighbor device
	PortID            string   `json:"portId"`                      // Port/interface identifier on the neighbor
	PortDescription   string   `json:"portDescription,omitempty"`   // Human-readable port description
	SystemName        string   `json:"systemName,omitempty"`        // Hostname or system name of the neighbor
	SystemDescription string   `json:"systemDescription,omitempty"` // Device type, model, or software version
	Capabilities      []string `json:"capabilities,omitempty"`      // Device capabilities (bridge, router, etc.)
	ManagementAddress string   `json:"managementAddress,omitempty"` // IP address for device management
	TTL               int      `json:"ttl"`                         // Time-to-live in seconds until entry expires
	LastSeen          string   `json:"lastSeen"`                    // ISO 8601 timestamp of most recent advertisement
	SourceMAC         string   `json:"sourceMAC"`                   // MAC address of the advertising interface
}

// handleDiscovery returns discovery protocol neighbors from LLDP, CDP, and EDP.
//
// GET /api/discovery aggregates neighbors discovered from all active link-layer
// discovery protocols. The endpoint:
//   - Returns currently cached neighbors (no active scanning)
//   - Includes neighbors from LLDP (IEEE standard), CDP (Cisco), and EDP (Extreme)
//   - Deduplicates entries based on ChassisID + PortID combination
//   - Provides protocol-specific information when available
//   - Indicates whether discovery capture is currently running
//
// Neighbor information includes:
//   - Device identification (chassis ID, system name, management IP)
//   - Port information (port ID, description)
//   - Device capabilities (router, bridge, access point, etc.)
//   - Advertisement metadata (protocol, TTL, last seen timestamp)
//
// Use cases:
//   - Network topology mapping
//   - Switch/router neighbor discovery
//   - VLAN and network troubleshooting
//   - Automatic network documentation
//
// Discovery must be started separately via the discovery service.
// This endpoint only returns already-captured information.
//
// Authentication: Required
// Rate limiting: None (read-only operation)
//
// Response: 200 OK with DiscoveryResponse containing neighbors array.
func (s *Server) handleDiscovery(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if s.discoveryService() == nil {
		writeErr(w, r, errEngineUnavailable())
		return
	}

	// Get interface from query param or use current
	currentIface := s.getInterfaceFromRequest(r)

	neighbors := s.discoveryService().GetNeighbors()
	resp := DiscoveryResponse{
		Interface: currentIface,
		Running:   s.discoveryService().IsRunning(),
		Neighbors: make([]DiscoveryNeighborInfo, 0, len(neighbors)),
	}

	for _, n := range neighbors {
		resp.Neighbors = append(resp.Neighbors, DiscoveryNeighborInfo{
			Protocol:          string(n.Protocol),
			ChassisID:         n.ChassisID,
			PortID:            n.PortID,
			PortDescription:   n.PortDescription,
			SystemName:        n.SystemName,
			SystemDescription: n.SystemDescription,
			Capabilities:      n.Capabilities,
			ManagementAddress: n.ManagementAddress,
			TTL:               n.TTL,
			LastSeen:          n.LastSeen.Format("2006-01-02T15:04:05Z07:00"), // Fixes #909
			SourceMAC:         n.SourceMAC,                                    // Fixes #909
		})
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, resp)
}

// DiscoveryOptionsResponse is GET /security/discovery/options.
type DiscoveryOptionsResponse struct {
	Options config.DiscoveryOptions `json:"options"`
}

// handleDiscoveryOptions handles GET/PUT for the discovery options.
func (s *Server) handleDiscoveryOptions(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.getDiscoveryOptions(w, r)
	case http.MethodPut:
		s.setDiscoveryOptions(w, r)
	default:
		writeMethodNotAllowed(w, r) // fixes #694
	}
}

func (s *Server) getDiscoveryOptions(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	apierr.WriteJSON(w, r, logger, http.StatusOK, DiscoveryOptionsResponse{Options: s.discoveryService().GetOptions()})
}

func (s *Server) setDiscoveryOptions(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req config.DiscoveryOptions
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	before := DiscoveryOptionsResponse{Options: s.discoveryService().GetOptions()}
	// Persist the new options and apply them to the running scanner via the
	// discovery-settings use-case (fixes #759 race, #783 save deadlock, #735
	// save-error surfacing — all owned by the service now).
	if err := s.discoverySettings.SetOptions(req); err != nil {
		writeErr(w, r, osErr(r, err, "errors.discovery.failedToApplyOptions"))
		return
	}
	recordSettingsAudit(s, r, auditDiscoveryUpdated, "discovery", before,
		DiscoveryOptionsResponse{Options: s.discoveryService().GetOptions()})

	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
		Status:  statusSuccess,
		Message: "Discovery options updated",
	})
}

// DiscoveryServiceStatusResponse is GET /security/discovery/service/status.
// The sweep counters and the last sweep's device lists stay off it: devices
// are listed by /security/devices, and the counters reach the dashboard over
// the discovery broadcast.
type DiscoveryServiceStatusResponse struct {
	Running       bool                      `json:"running"`
	Scanning      bool                      `json:"scanning"`
	DeviceCount   int                       `json:"deviceCount"`
	LastScan      time.Time                 `json:"lastScan"`
	Subnet        string                    `json:"subnet"`
	Subnets       []string                  `json:"subnets"`
	LocalIP       string                    `json:"localIP"`
	Interface     string                    `json:"interface"`
	ActiveMethods []string                  `json:"activeMethods"`
	SNMPProbe     enumerate.SNMPProbeReport `json:"snmpProbe"`
	SweepCoverage []enumerate.SweepCoverage `json:"sweepCoverage"`
	// The last sweep could not use this computer's ARP table.
	NeighbourTableUnreadable bool                         `json:"neighbourTableUnreadable"`
	ScanLimitMs              int64                        `json:"scanLimitMs"`
	RescanIntervalMs         int64                        `json:"rescanIntervalMs"`
	ProfilingStatus          *discovery.ProfilingStatus   `json:"profilingStatus,omitempty"`
	DegradationStatus        *discovery.DegradationStatus `json:"degradationStatus,omitempty"`
}

// handleDiscoveryServiceStatus returns the current status of the discovery service.
func (s *Server) handleDiscoveryServiceStatus(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	status := s.discoveryService().GetStatus()
	apierr.WriteJSON(w, r, logger, http.StatusOK, DiscoveryServiceStatusResponse{
		Running:       status.Running,
		Scanning:      status.Scanning,
		DeviceCount:   status.DeviceCount,
		LastScan:      status.LastScan,
		Subnet:        status.Subnet,
		Subnets:       status.Subnets,
		LocalIP:       status.LocalIP,
		Interface:     status.Interface,
		ActiveMethods: status.ActiveMethods,
		SNMPProbe:     status.SNMPProbe,
		SweepCoverage: status.SweepCoverage,

		NeighbourTableUnreadable: status.NeighbourTableUnreadable,
		ScanLimitMs:              status.ScanLimitMs,

		RescanIntervalMs:  status.RescanInterval.Milliseconds(),
		ProfilingStatus:   status.ProfilingStatus,
		DegradationStatus: status.DegradationStatus,
	})
}

// DeviceRetentionResponse is GET /security/devices/retention: when Seed deletes a device
// that it does not hear, and how many devices it cannot tell that of.
type DeviceRetentionResponse struct {
	// Days on which its network was scanned and the device not heard, 0 for never.
	ScanDays          int `json:"scanDays"`
	NetworkNotKnown   int `json:"networkNotKnown"`
	NetworkNotScanned int `json:"networkNotScanned"`
	LinkLocalNotKnown int `json:"linkLocalNotKnown"`
	NotAsked          int `json:"notAsked"`
}

// handleDeviceRetention reads every stored device, so it is apart from the status that the
// settings page polls.
func (s *Server) handleDeviceRetention(w http.ResponseWriter, r *http.Request) {
	if s.persistence() == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.deviceRetention.readFailed", "errors.service.notAvailableHint"),
		)
		return
	}
	kept, err := app.ReadDeviceRetention(r.Context(), s.persistence(), s.config.Database.RetentionDays, time.Now())
	if err != nil {
		writeErr(w, r, internalErr(r, err, "errors.deviceRetention.readFailed"))
		return
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, DeviceRetentionResponse{
		ScanDays: kept.ScanDays, NetworkNotKnown: kept.NetworkNotKnown,
		NetworkNotScanned: kept.NetworkNotScanned, LinkLocalNotKnown: kept.LinkLocalNotKnown, NotAsked: kept.NotAsked,
	})
}
