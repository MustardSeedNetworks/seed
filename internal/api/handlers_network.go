package api

// handlers_network.go carries the interface handlers: enumerating interfaces,
// selecting the current one, and MTU. Link/PHY state is in
// handlers_network_link.go and addressing in handlers_network_ip.go.

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

// SetInterfaceRequest represents a request to change the current interface.
type SetInterfaceRequest struct {
	Interface string `json:"interface"`
}

// InterfaceSelectionResponse is the GET /api/v1/interface body: the selected
// interface and whether a scan can run on it. Type, Up and FriendlyName are
// empty when the selected interface no longer exists. When it is not
// available, Warning names it and says why, WarningHint says what to do, and
// ActiveInterfaces lists the interfaces a scan would run on now.
type InterfaceSelectionResponse struct {
	Interface        string   `json:"interface"`
	IsWireless       bool     `json:"isWireless"`
	Available        bool     `json:"available"`
	Type             string   `json:"type,omitempty"`
	Up               bool     `json:"up"`
	FriendlyName     string   `json:"friendlyName,omitempty"`
	Warning          string   `json:"warning,omitempty"`
	WarningHint      string   `json:"warningHint,omitempty"`
	ActiveInterfaces []string `json:"activeInterfaces,omitempty"`
}

// SetInterfaceResponse is the PUT /api/v1/interface body. Warning is set when
// the newly selected interface is down.
type SetInterfaceResponse struct {
	Status     string `json:"status"     jsonschema:"enum=ok"`
	Interface  string `json:"interface"`
	IsWireless bool   `json:"isWireless"`
	Type       string `json:"type"`
	// Warning says what will not work on the selected interface, and
	// WarningHint what to do about it; the switch itself succeeded.
	Warning     string `json:"warning,omitempty"`
	WarningHint string `json:"warningHint,omitempty"`
}

// SetMTURequest represents the request to set interface MTU.
//
// MTU range 68..65535: 68 is the IPv4 minimum per RFC 791; 65535 is the
// absolute cap (jumbo frames live below 9216 in practice).
type SetMTURequest struct {
	Interface string `json:"interface,omitempty"` // empty means the current interface
	MTU       int    `json:"mtu"                 validate:"required,gte=68,lte=65535"`
}

// SetMTUResponse is the answer to a successful MTU change; Interface names
// the interface that was changed, resolved when the request left it empty.
type SetMTUResponse struct {
	Status    string `json:"status"    jsonschema:"enum=success"`
	Message   string `json:"message"`
	Interface string `json:"interface"`
	MTU       int    `json:"mtu"`
}

// ============================================================================
// Handler Functions
// ============================================================================

// CategorizedInterfacesResponse groups interfaces by type for UI display.
// #756: Interfaces are categorized so WiFi only shows under WiFi, Ethernet under Ethernet.
type CategorizedInterfacesResponse struct {
	Ethernet            []InterfaceInfo `json:"ethernet"`
	WiFi                []InterfaceInfo `json:"wifi"`
	RecommendedEthernet string          `json:"recommendedEthernet,omitempty"`
	RecommendedWiFi     string          `json:"recommendedWifi,omitempty"`
	CurrentInterface    string          `json:"currentInterface"`
	CurrentType         string          `json:"currentType"`
}

// InterfaceInfo is the flat transport view of a network interface, mirroring
// netif.InterfaceInfo's wire shape so the published schema does not depend on
// the netif domain package. Type is a plain string (the domain's InterfaceType
// is a string enum).
type InterfaceInfo struct {
	Name          string   `json:"name"`
	FriendlyName  string   `json:"friendlyName,omitempty"`
	Description   string   `json:"description,omitempty"`
	Type          string   `json:"type"`
	Up            bool     `json:"up"`
	Running       bool     `json:"running"`
	HardwareAddr  string   `json:"hardwareAddr"`
	MTU           int      `json:"mtu"`
	Addresses     []string `json:"addresses"`
	Speed         int64    `json:"speed,omitempty"`
	SpeedDisplay  string   `json:"speedDisplay,omitempty"`
	ChipsetVendor string   `json:"chipsetVendor,omitempty"`
	ChipsetModel  string   `json:"chipsetModel,omitempty"`
	HasTDR        bool     `json:"hasTDR,omitempty"`
	HasDOM        bool     `json:"hasDOM,omitempty"`
	Score         int      `json:"score,omitempty"`
	// Approved says an administrator approved Seed to send and capture on
	// this interface (D-SEED-128).
	Approved bool `json:"approved"`
}

// toInterfaceInfos maps physical interfaces onto their flat transport view. It
// always returns a non-nil slice so an empty category serializes as [] not null.
func toInterfaceInfos(ifaces []*netif.InterfaceInfo) []InterfaceInfo {
	out := make([]InterfaceInfo, 0, len(ifaces))
	for _, iface := range ifaces {
		if iface == nil {
			continue
		}
		out = append(out, InterfaceInfo{
			Name:          iface.Name,
			FriendlyName:  iface.FriendlyName,
			Description:   iface.Description,
			Type:          string(iface.Type),
			Up:            iface.Up,
			Running:       iface.Running,
			HardwareAddr:  iface.HardwareAddr,
			MTU:           iface.MTU,
			Addresses:     iface.Addresses,
			Speed:         iface.Speed,
			SpeedDisplay:  iface.SpeedDisplay,
			ChipsetVendor: iface.ChipsetVendor,
			ChipsetModel:  iface.ChipsetModel,
			HasTDR:        iface.HasTDR,
			HasDOM:        iface.HasDOM,
			Score:         iface.Score,
		})
	}
	return out
}

func (s *Server) handleInterfaces(w http.ResponseWriter, r *http.Request) {
	if s.netManager() == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.network.managerUnavailable", "errors.service.notAvailableHint"),
		)
		return
	}

	if err := s.netManager().RefreshInterfaces(); err != nil {
		writeErr(w, r, osErr(r, err, "errors.network.refreshFailed"))
		return
	}

	resp := categorizeInterfaces(
		s.netManager().GetUsableInterfaces(),
		s.netManager().GetCurrentInterface(),
	)
	approvals, err := s.interfaces.Approvals()
	if err != nil {
		writeErr(w, r, s.approvalsUnreadable(i18n.FromRequest(r), err))
		return
	}
	for _, list := range [][]InterfaceInfo{resp.Ethernet, resp.WiFi} {
		for i := range list {
			list[i].Approved = slices.ContainsFunc(approvals, func(a ifapproval.Approval) bool {
				return a.State == ifapproval.Approved && a.Name == list[i].Name
			})
		}
	}

	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
}

// isBetterInterface returns true if candidate is better than current best.
// Prefers: interfaces that are up, then higher score.
func isBetterInterface(candidate, best *netif.InterfaceInfo) bool {
	if best == nil {
		return true
	}
	if candidate.Up && !best.Up {
		return true
	}
	return candidate.Up && best.Up && candidate.Score > best.Score
}

// interfaceKind is the list an interface belongs in. The UI renders exactly
// two, so every interface the listing carries has to reach one of them.
type interfaceKind int

const (
	kindNone interfaceKind = iota
	kindEthernet
	kindWiFi
)

// kindFor decides which of the UI's two lists an interface joins.
//
// A selected interface of any other type joins the ethernet list rather than
// being dropped: the UI has no third list, and ethernet is where netif's own
// selection already counts it (collectCandidates scores an InterfaceTypeOther
// interface with a routable address as an ethernet-class candidate). Leaving
// it out of both is how seed#2692 offered no way to select the interface every
// measurement on the page was taken from.
func kindFor(iface *netif.InterfaceInfo, current string) interfaceKind {
	switch iface.Type {
	case netif.InterfaceTypeEthernet:
		return kindEthernet
	case netif.InterfaceTypeWiFi:
		return kindWiFi
	case netif.InterfaceTypeLoopback, netif.InterfaceTypeVirtual, netif.InterfaceTypeOther:
		if iface.Name == current {
			return kindEthernet
		}
		return kindNone
	}
	return kindNone
}

// categorizeInterfaces groups the listing into the two kinds the UI renders
// and names the recommended interface in each.
func categorizeInterfaces(
	interfaces []*netif.InterfaceInfo, current string,
) CategorizedInterfacesResponse {
	resp := CategorizedInterfacesResponse{CurrentInterface: current}

	var ethernet, wifi []*netif.InterfaceInfo
	var bestEthernet, bestWiFi *netif.InterfaceInfo

	for _, iface := range interfaces {
		if iface == nil {
			continue
		}
		if iface.Name == current {
			resp.CurrentType = string(iface.Type)
		}
		switch kindFor(iface, current) {
		case kindEthernet:
			ethernet = append(ethernet, iface)
			if isBetterInterface(iface, bestEthernet) {
				bestEthernet = iface
			}
		case kindWiFi:
			wifi = append(wifi, iface)
			if isBetterInterface(iface, bestWiFi) {
				bestWiFi = iface
			}
		case kindNone:
		}
	}

	resp.Ethernet = toInterfaceInfos(ethernet)
	resp.WiFi = toInterfaceInfos(wifi)

	if bestEthernet != nil {
		resp.RecommendedEthernet = bestEthernet.Name
	}
	if bestWiFi != nil {
		resp.RecommendedWiFi = bestWiFi.Name
	}

	return resp
}

// handleInterface handles GET/PUT for current interface.
// #756: Interfaces are auto-detected and categorized; user can select from available options.
func (s *Server) handleInterface(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	if s.netManager() == nil {
		writeErr(
			w,
			r,
			localErr(r, apierr.Unavailable, "errors.network.managerUnavailable", "errors.service.notAvailableHint"),
		)
		return
	}

	switch r.Method {
	case http.MethodGet:
		s.handleGetInterface(w, r)
	case http.MethodPut:
		s.handlePutInterface(w, r, logger, localizer)
	default:
		writeMethodNotAllowed(w, r) // fixes #694
	}
}

// unusableMessage is the message key for each reason an interface cannot scan.
func unusableMessage(reason netif.Unusable) string {
	switch reason {
	case netif.UnusableMissing:
		return "errors.network.interfaceUnusable.missing"
	case netif.UnusableDown:
		return "errors.network.interfaceUnusable.down"
	case netif.UnusableNoLink:
		return "errors.network.interfaceUnusable.no_link"
	case netif.UnusableNoIPv4:
	}
	return "errors.network.interfaceUnusable.no_ipv4"
}

// interfaceUnusable is nil when a scan can run on name now, and otherwise the
// refusal naming it, saying what is wrong with it and listing the interfaces
// that would work. It re-reads the host's interfaces first: the selection is
// remembered across link changes, so cached state is what went stale.
func (s *Server) interfaceUnusable(loc *i18n.Localizer, name string) *apierr.Error {
	mgr := s.netManager()
	if err := mgr.RefreshInterfaces(); err != nil {
		return apierr.New(apierr.Unavailable,
			loc.T("errors.network.refreshFailed"), loc.T("errors.service.notAvailableHint"))
	}
	reason := mgr.Usability(name)
	if reason == "" {
		return nil
	}
	hint := loc.T("errors.network.interfaceUnusableNoneHint")
	if active := mgr.ActiveInterfaces(); len(active) > 0 {
		hint = loc.TWithData("errors.network.interfaceUnusableSwitchHint",
			map[string]any{"active": strings.Join(active, ", ")})
	}
	return apierr.New(apierr.InterfaceDown,
		loc.TWithData(unusableMessage(reason), map[string]any{"interface": name}),
		hint,
	).WithField("interface")
}

// handleGetInterface returns current interface information.
func (s *Server) handleGetInterface(w http.ResponseWriter, r *http.Request) {
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, s.interfaceSelection(r))
}

// interfaceSelection reads the selected interface and whether a scan can run on it.
func (s *Server) interfaceSelection(r *http.Request) InterfaceSelectionResponse {
	currentIface := s.netManager().GetCurrentInterface()
	ifaceInfo, _ := s.netManager().GetInterface(currentIface)

	// Check if current interface is wireless
	isWireless := false
	if s.wifiManager() != nil && currentIface != "" {
		isWireless = s.wifiManager().IsWireless()
	}

	unusable := s.interfaceUnusable(i18n.FromRequest(r), currentIface)
	resp := InterfaceSelectionResponse{
		Interface:  currentIface,
		IsWireless: isWireless,
		Available:  currentIface != "" && unusable == nil,
	}
	if ifaceInfo != nil {
		resp.Type = string(ifaceInfo.Type)
		resp.Up = ifaceInfo.Up
		resp.FriendlyName = ifaceInfo.FriendlyName
	}
	if unusable != nil {
		resp.Warning = unusable.Message
		resp.WarningHint = unusable.Hint
		resp.ActiveInterfaces = s.netManager().ActiveInterfaces()
	}
	return resp
}

// handlePutInterface sets the current interface.
func (s *Server) handlePutInterface(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) {
	var req SetInterfaceRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	before := s.interfaceSelection(r)

	// #756: Validate interface exists and is available
	ifaceInfo, err := s.netManager().GetInterface(req.Interface)
	if err != nil {
		writeErr(w, r, localErr(r, apierr.InterfaceNotFound, "errors.network.interfaceNotFound",
			"errors.network.interfaceNotFoundHint").WithField("interface").WithCause(err))
		return
	}

	// A down interface may still be selected (the operator may be about to
	// plug it in), but the response says what that means.
	var warning, warningHint string
	if !ifaceInfo.Up {
		warning = localizer.TWithData("errors.network.interfaceDown", map[string]any{"interface": req.Interface})
		warningHint = localizer.T("errors.network.interfaceDownHint")
	}

	if setErr := s.netManager().SetCurrentInterface(req.Interface); setErr != nil {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.network.invalidInterface",
			"errors.network.invalidInterfaceHint").WithField("interface").WithCause(setErr))
		return
	}

	if s.discoveryService() != nil {
		if moveWarning, moveHint := s.moveDiscovery(r, logger, localizer, req.Interface); moveWarning != "" {
			warning, warningHint = moveWarning, moveHint
		}
	}

	s.moveRogueDetector(req.Interface)

	// Update WiFi manager interface and check if wireless
	if s.wifiManager() != nil {
		s.wifiManager().SetInterface(req.Interface)
	}

	// Update link monitor interface
	if s.linkMonitor() != nil {
		s.linkMonitor().SetInterface(req.Interface)
	}

	// Re-scope gateway detection. Without this the Network page keeps the
	// gateway of whichever interface carries the default route and pings it
	// while reporting the selected one (#2690).
	if s.gatewayTester() != nil {
		s.gatewayTester().SetInterface(req.Interface)
	}

	// Re-scope the resolvers for the same reason: the DNS card would keep
	// showing, and measuring through, the host-wide resolvers (#2690).
	if s.dnsTester() != nil {
		s.dnsTester().SetInterface(req.Interface)
	}

	// Check if new interface is wireless
	isWireless := false
	if s.wifiManager() != nil {
		isWireless = s.wifiManager().IsWireless()
	}

	recordSettingsAudit(s, r, auditInterfaceUpdated, "interface", before, s.interfaceSelection(r))

	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, SetInterfaceResponse{
		Status:      "ok",
		Interface:   req.Interface,
		IsWireless:  isWireless,
		Type:        string(ifaceInfo.Type),
		Warning:     warning,
		WarningHint: warningHint,
	})
}

// moveDiscovery points discovery at the selected interface and returns a
// warning and its hint when it cannot follow, or two empty strings. The selection stands either way
// (usually the cause is no raw-socket privilege, or an interface no
// administrator approved), but the operator is told why discovery stayed
// where it was.
func (s *Server) moveDiscovery(
	r *http.Request, logger *slog.Logger, localizer *i18n.Localizer, iface string,
) (string, string) {
	if refusal := s.interfaceRefusal(localizer, iface, actionDiscovery); refusal != nil {
		return refusal.Message, refusal.Hint
	}
	discErr := s.discoveryService().SetInterface(iface)
	if discErr == nil {
		if !s.discoveryService().IsRunning() {
			s.startDiscoveryService()
		}
		return "", ""
	}
	logger.WarnContext(r.Context(), "Discovery could not move to the selected interface",
		"event", "network.interface.discovery_failed",
		"interface", logsafe.String(iface), "error", logsafe.Err(discErr))
	warning := localizer.TWithData("errors.network.discoveryNotMoved", map[string]any{"interface": iface})
	hint := localizer.T("errors.network.discoveryNotMovedHint")
	if e := classify.Cause(discErr); e != nil {
		warning += " " + e.Message
		hint = e.Hint
	}
	return warning, hint
}

// handleSetMTU handles POST requests to set interface MTU.
func (s *Server) handleSetMTU(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req SetMTURequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	// Validate MTU value
	if err := validation.ValidateMTU(req.MTU); err != nil {
		logger.WarnContext(r.Context(), "Invalid MTU value", "error", err, "mtu", req.MTU)
		writeErr(
			w,
			r,
			localErr(r, apierr.InvalidInput, "errors.mtu.invalidRange", "errors.mtu.invalidRangeHint").WithField("mtu"),
		)
		return
	}

	iface := req.Interface
	if iface == "" {
		iface = s.netManager().GetCurrentInterface()
	}
	if err := validation.ValidateInterface(iface); err != nil {
		writeErr(w, r, interfaceNameErr(r, err, "interface"))
		return
	}
	beforeMTU := 0
	if info, infoErr := s.netManager().GetInterface(iface); infoErr == nil {
		beforeMTU = info.MTU
	}

	// Set the MTU (the use-case refreshes best-effort).
	_, err := s.networkIP.SetMTU(iface, req.MTU)
	if err != nil {
		writeErr(w, r, osErr(r, err, "errors.mtu.setFailed"))
		return
	}
	recordSettingsAudit(s, r, auditMTUUpdated, "mtu",
		mtuAudit{Interface: iface, MTU: beforeMTU}, mtuAudit{Interface: iface, MTU: req.MTU})

	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, SetMTUResponse{
		Status:    statusSuccess,
		Message:   "MTU updated",
		Interface: iface,
		MTU:       req.MTU,
	})
}

// ============================================================================
// Helper Functions
// ============================================================================

// getInterfaceFromRequest extracts the interface name from request query params.
// Falls back to the netManager's current interface if not specified.
// A malformed name falls back too, so only reads use it: a change must not reach
// another interface than the one that was asked for.
func (s *Server) getInterfaceFromRequest(r *http.Request) string {
	if iface := r.URL.Query().Get("interface"); iface != "" {
		// Validate interface name to prevent path traversal/injection
		if !validation.IsValidInterface(iface) {
			logging.GetLogger().WarnContext(r.Context(), "Invalid interface name in request")
			// Fall back to current interface instead of returning invalid input
			if s.netManager() != nil {
				return s.netManager().GetCurrentInterface()
			}
			return ""
		}
		return iface
	}
	if s.netManager() != nil {
		return s.netManager().GetCurrentInterface()
	}
	return ""
}
