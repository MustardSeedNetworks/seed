package api

// handlers_wifi.go contains WiFi management and scanning handlers.
// Split from handlers_network.go for code organization (Plan F).

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"

	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/validation"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
	"github.com/MustardSeedNetworks/seed/internal/wifi/troubleshooting"
)

// ============================================================================
// WiFi Types
// ============================================================================

// WiFiResponse represents the Wi-Fi information for the API.
type WiFiResponse struct {
	Interface string      `json:"interface"`
	Wireless  bool        `json:"wireless"`
	Status    wifi.Status `json:"status"              jsonschema:"enum=associated,enum=detailsWithheld,enum=notAssociated,enum=unknown"`
	Connected *bool       `json:"connected,omitempty"`
	SSID      string      `json:"ssid,omitempty"`
	BSSID     string      `json:"bssid,omitempty"`
	Signal    *int        `json:"signal,omitempty"` // dBm; absent where the platform does not report it
	Channel   int         `json:"channel,omitempty"`
	Frequency int         `json:"frequency,omitempty"` // MHz
	Security  string      `json:"security,omitempty"`
	// Link-quality readings; each is absent where the platform does not
	// report it.
	Band            string   `json:"band,omitempty"            jsonschema:"enum=2.4GHz,enum=5GHz,enum=6GHz"`
	NoiseDBm        *int     `json:"noiseDbm,omitempty"`
	SNRDB           *int     `json:"snrDb,omitempty"`
	ChannelWidthMHz *int     `json:"channelWidthMhz,omitempty"`
	TxRateMbps      *float64 `json:"txRateMbps,omitempty"`
	RxRateMbps      *float64 `json:"rxRateMbps,omitempty"`
	Reason          string   `json:"reason,omitempty"`
	Remediation     string   `json:"remediation,omitempty"`
	// WithheldBy is the operating system behind detailsWithheld, whose settings
	// the page then names.
	WithheldBy string `json:"withheldBy,omitempty" jsonschema:"enum=macos,enum=windows"`
	// Cause is why the status is unknown.
	Cause wifi.Cause `json:"cause,omitempty" jsonschema:"enum=serviceOff,enum=noAdapter,enum=failed"`
}

// A withheld or failed observation cannot establish whether the interface is connected.
func wiFiStateResponse(iface string, observed wifi.Observation) WiFiResponse {
	response := WiFiResponse{
		Interface: iface, Wireless: true, Status: observed.Status,
		Reason: observed.Reason, Remediation: observed.Remediation, Cause: observed.Cause,
	}
	if observed.Status == wifi.StatusDetailsWithheld {
		response.WithheldBy = "macos"
		if runtime.GOOS == "windows" {
			response.WithheldBy = "windows"
		}
		return response
	}
	if observed.Status == wifi.StatusUnknown {
		return response
	}
	connected := observed.Status == wifi.StatusAssociated
	response.Connected = &connected
	if info := observed.Info; info != nil {
		response.SSID = info.SSID
		response.BSSID = info.BSSID
		response.Signal = info.SignalDBm
		response.Channel = info.Channel
		response.Frequency = info.Frequency
		response.Security = info.Security
		response.Band = info.Band()
		response.NoiseDBm = info.NoiseDBm
		if snr, ok := info.SNR(); ok {
			response.SNRDB = &snr
		}
		response.ChannelWidthMHz = info.ChannelWidthMHz
		response.TxRateMbps = info.TxRateMbps
		response.RxRateMbps = info.RxRateMbps
	}
	return response
}

// WiFiSettingsResponse represents the WiFi configuration settings.
type WiFiSettingsResponse struct {
	Interface     string   `json:"interface"`
	AvailableWiFi []string `json:"availableWifi"`
	IsWireless    bool     `json:"isWireless"`
}

// WiFiSettingsRequest selects the Wi-Fi interface. An empty interface clears
// the selection, falling back to the current interface.
type WiFiSettingsRequest struct {
	Interface string `json:"interface"`
}

// WiFiScanResponse is a neighbor-AP scan. Error carries the reason the scan
// could not run or complete; Remediation is set only when an operator can act
// on it.
type WiFiScanResponse struct {
	Interface   string                 `json:"interface"`
	Available   bool                   `json:"available"`
	Networks    []*wifi.ScannedNetwork `json:"networks"`
	Remediation string                 `json:"remediation,omitempty"`
	Error       string                 `json:"error,omitempty"`
	// Old means that no new scan could be made: Networks are what the operating
	// system still has from earlier ones, each with the time it was heard.
	Old bool `json:"old,omitempty"`
}

// WiFiChannelGraphResponse is the last neighbor scan grouped by band for the
// channel overlap graph. Data is absent when the scan could not run or failed,
// and Error then says why.
type WiFiChannelGraphResponse struct {
	Interface   string                 `json:"interface"`
	Available   bool                   `json:"available"`
	Error       string                 `json:"error,omitempty"`
	Remediation string                 `json:"remediation,omitempty"`
	Data        *wifi.ChannelGraphData `json:"data,omitempty"`
	// Old as in [WiFiScanResponse].
	Old bool `json:"old,omitempty"`
}

// WiFiSavedNetworksResponse lists the networks the host has credentials for.
// Error is set when the platform could not list them.
type WiFiSavedNetworksResponse struct {
	Networks []wifi.SavedNetwork `json:"networks"`
	Error    string              `json:"error,omitempty"`
}

// WiFiStatusResponse is the wireless adapter state, read without a scan.
type WiFiStatusResponse struct {
	Status            string   `json:"status"`
	Message           string   `json:"message"`
	CurrentInterface  string   `json:"currentInterface"`
	IsWireless        bool     `json:"isWireless"`
	AvailableAdapters []string `json:"availableAdapters"`
	CanScan           bool     `json:"canScan"`
}

// ============================================================================
// WiFi Settings Handlers
// ============================================================================

// handleWiFiSettings handles GET/PUT for WiFi settings.
func (s *Server) handleWiFiSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	switch r.Method {
	case http.MethodGet:
		s.getWiFiSettings(w, r)
	case http.MethodPut:
		s.updateWiFiSettings(w, r, logger, localizer)
	default:
		writeMethodNotAllowed(w, r)
	}
}

func (s *Server) getWiFiSettings(w http.ResponseWriter, r *http.Request) {
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, s.wifiSettingsResponse())
}

func (s *Server) wifiSettingsResponse() WiFiSettingsResponse {
	res := s.wifiManagement.Settings()
	return WiFiSettingsResponse{
		Interface:     res.Interface,
		AvailableWiFi: res.AvailableWiFi,
		IsWireless:    res.IsWireless,
	}
}

func (s *Server) updateWiFiSettings(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) {
	var req WiFiSettingsRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	if req.Interface != "" && !validation.IsValidInterface(req.Interface) {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.network.invalidInterface",
			"errors.network.invalidInterfaceHint").WithField("interface"))
		return
	}

	before := s.wifiSettingsResponse()
	if err := s.wifiManagement.UpdateInterface(req.Interface); err != nil {
		writeErr(w, r, osErr(r, err, "errors.settings.saveFailed"))
		return
	}
	recordSettingsAudit(s, r, auditWiFiUpdated, "wifi", before, s.wifiSettingsResponse())

	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
		Status:  statusSuccess,
		Message: "WiFi settings updated",
	})
}

// ============================================================================
// WiFi Info Handlers
// ============================================================================

// handleWiFi returns Wi-Fi information for the current interface.
func (s *Server) handleWiFi(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, r)
		return
	}

	if s.wifiManager() == nil {
		writeErr(w, r, errWiFiRadioUnavailable())
		return
	}

	// The radio chosen here stays chosen, so a wrong name must not choose another.
	if _, ok := s.wifiScanInterface(w, r); !ok {
		return
	}
	wlanIface := s.resolveWiFiInterface(r)

	// Update WiFi manager to use the requested interface
	s.wifiManager().SetInterface(wlanIface)

	if !s.wifiManager().IsWireless() {
		resp := wiFiStateResponse(wlanIface, wifi.Observation{Status: wifi.StatusNotAssociated})
		resp.Wireless = false
		apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
		return
	}

	apierr.WriteJSON(
		w,
		r,
		logging.FromContext(r.Context()),
		http.StatusOK,
		wiFiStateResponse(wlanIface, s.wifiManager().Observe()),
	)
}

// ============================================================================
// WiFi Scan Handlers
// ============================================================================

// handleWiFiScan performs a WiFi network scan and returns discovered networks.
// Thin handler (ADR-0016): it resolves the requested interface from the request
// and delegates to the Wi-Fi management use-case, which owns the degrade logic.
func (s *Server) handleWiFiScan(w http.ResponseWriter, r *http.Request) {
	iface, ok := s.wifiScanInterface(w, r)
	if !ok {
		return
	}
	res := s.wifiManagement.Scan(iface)
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, WiFiScanResponse{
		Interface:   res.Interface,
		Available:   res.Available,
		Networks:    res.Networks,
		Remediation: res.Remediation,
		Error:       res.Error,
		Old:         res.Old,
	})
}

// wifiScanInterface returns the radio a scan request names. Without the
// parameter it is empty, which the use-case resolves to the configured Wi-Fi
// interface; getInterfaceFromRequest would fall back to the wired one and
// report it as the scanned radio (#2881). A malformed name is refused with 400.
func (s *Server) wifiScanInterface(w http.ResponseWriter, r *http.Request) (string, bool) {
	iface := r.URL.Query().Get("interface")
	if iface == "" {
		return "", true
	}
	if err := s.validateInterface(iface); err != nil {
		logger := logging.FromContext(r.Context())
		// Log err, not the name, which arrives straight from the query (CWE-117).
		logger.WarnContext(r.Context(), "Invalid interface", "error", err)
		writeErr(w, r, interfaceNameErr(r, err, "interface"))
		return "", false
	}
	return iface, true
}

// handleWiFiStatus returns the WiFi adapter status without performing a scan.
// Thin handler (ADR-0016) delegating to the Wi-Fi management use-case.
func (s *Server) handleWiFiStatus(w http.ResponseWriter, r *http.Request) {
	res := s.wifiManagement.Status(s.getInterfaceFromRequest(r))

	// A host with no adapter lists none rather than sending null.
	adapters := res.AvailableAdapters
	if adapters == nil {
		adapters = []string{}
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, WiFiStatusResponse{
		Status:            res.Status,
		Message:           res.Message,
		CurrentInterface:  res.CurrentInterface,
		IsWireless:        res.IsWireless,
		AvailableAdapters: adapters,
		CanScan:           res.CanScan,
	})
}

// ============================================================================
// WiFi Channel Graph Handler
// ============================================================================

// ============================================================================
// WiFi Connection Handlers
// ============================================================================

// WiFiConnectRequest represents a request to connect to a WiFi network.
type WiFiConnectRequest struct {
	Interface string `json:"interface"`
	SSID      string `json:"ssid"               validate:"required,min=1,max=32"` // 802.11 SSID max is 32 bytes
	Password  string `json:"password,omitempty" validate:"omitempty,min=8"`       // WPA2 minimum is 8
}

// WiFiDisconnectRequest names the interface to disconnect from its network.
type WiFiDisconnectRequest struct {
	Interface string `json:"interface"`
}

// handleWiFiConnect handles WiFi connection requests. Thin handler (ADR-0016):
// decode the request, delegate to the management use-case, map domain errors to
// status codes.
func (s *Server) handleWiFiConnect(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	var req WiFiConnectRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	if req.SSID == "" {
		writeErr(
			w,
			r,
			apierr.Invalid("ssid", "Choose a Wi-Fi network.", "Pick the network name (SSID) from the scan list."),
		)
		return
	}

	if !s.requireChangeTarget(w, r, req.Interface, s.wifiManagement.Settings().Interface, actionJoinWiFi) {
		return
	}

	result, err := s.wifiManagement.Connect(req.Interface, req.SSID, req.Password)
	switch {
	case errors.Is(err, troubleshooting.ErrRadioUnavailable):
		writeErr(w, r, errWiFiRadioUnavailable())
		return
	case err != nil:
		writeErr(w, r, wifiRadioFailure(err, apierr.Unreachable,
			fmt.Sprintf("Seed could not join %q.", req.SSID),
			"Check the passphrase and that the network is in range of this adapter, then try again."))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, result)
}

// handleWiFiDisconnect handles WiFi disconnection requests. Thin handler
// (ADR-0016) delegating to the management use-case.
func (s *Server) handleWiFiDisconnect(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	var req WiFiDisconnectRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, i18n.FromRequest(r)) {
		return
	}
	if !s.requireChangeTarget(w, r, req.Interface, s.wifiManagement.Settings().Interface, actionJoinWiFi) {
		return
	}

	result, err := s.wifiManagement.Disconnect(req.Interface)
	switch {
	case errors.Is(err, troubleshooting.ErrRadioUnavailable):
		writeErr(w, r, errWiFiRadioUnavailable())
		return
	case err != nil:
		writeErr(w, r, wifiRadioFailure(err, apierr.Internal,
			"The Wi-Fi adapter did not disconnect.",
			"Retry once; if it stays connected, disconnect from the operating system's Wi-Fi menu."))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, result)
}

// handleWiFiSavedNetworks returns a list of saved WiFi networks.
func (s *Server) handleWiFiSavedNetworks(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if s.wifiManager() == nil {
		apierr.WriteJSON(
			w,
			r,
			logging.FromContext(r.Context()),
			http.StatusOK,
			WiFiSavedNetworksResponse{Networks: []wifi.SavedNetwork{}},
		)
		return
	}

	networks, err := s.wifiManager().GetSavedNetworks()
	if err != nil {
		logger.WarnContext(r.Context(), "Failed to get saved networks", "error", err)
		apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, WiFiSavedNetworksResponse{
			Networks: []wifi.SavedNetwork{},
			Error:    err.Error(),
		})
		return
	}
	// A host with no saved networks lists none rather than sending null.
	if networks == nil {
		networks = []wifi.SavedNetwork{}
	}
	apierr.WriteJSON(
		w,
		r,
		logging.FromContext(r.Context()),
		http.StatusOK,
		WiFiSavedNetworksResponse{Networks: networks},
	)
}

// handleWiFiForgetNetwork handles requests to forget a saved WiFi network.
func (s *Server) handleWiFiForgetNetwork(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())

	if s.wifiManager() == nil {
		writeErr(w, r, errWiFiRadioUnavailable())
		return
	}

	// Get SSID from query parameter
	ssid := r.URL.Query().Get("ssid")
	if ssid == "" {
		writeErr(
			w,
			r,
			apierr.Invalid("ssid", "Choose a Wi-Fi network.", "Pick the network name (SSID) from the scan list."),
		)
		return
	}

	if err := s.wifiManager().ForgetNetwork(ssid); err != nil {
		writeErr(w, r, wifiRadioFailure(err, apierr.Internal,
			fmt.Sprintf("Seed could not forget %q.", ssid),
			"Remove it from the operating system's saved Wi-Fi networks instead."))
		return
	}

	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
		Status:  statusSuccess,
		Message: "Network forgotten",
	})
}

// handleWiFiChannelGraph returns channel overlap graph data for WiFi visualization.
// It scans available networks and organizes them by frequency band with channel overlap information.
func (s *Server) handleWiFiChannelGraph(w http.ResponseWriter, r *http.Request) {
	iface, ok := s.wifiScanInterface(w, r)
	if !ok {
		return
	}
	res := s.wifiManagement.Scan(iface)
	response := WiFiChannelGraphResponse{
		Interface:   res.Interface,
		Available:   res.Available,
		Error:       res.Error,
		Remediation: res.Remediation,
		Old:         res.Old,
	}
	if res.Available && res.Error == "" {
		connectedBSSID := ""
		if info := s.wifiManager().GetInfo(); info != nil {
			connectedBSSID = info.BSSID
		}
		response.Data = wifi.GetChannelGraphData(res.Networks, connectedBSSID)
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, response)
}

// ============================================================================
// Enhanced WiFi Discovery Handlers (using WiFiBridge)
// ============================================================================

// errWiFiRadioUnavailable is the degraded state with no Wi-Fi manager: the
// host has no adapter Seed can drive, or it failed at startup.
func errWiFiRadioUnavailable() *apierr.Error {
	return apierr.New(apierr.Unavailable,
		"Wi-Fi control is not running: Seed found no Wi-Fi adapter it can manage when the service started.",
		"Connect a Wi-Fi adapter (on macOS, install the Seed Wi-Fi helper), then restart the service.")
}

// wifiRadioFailure is a radio operation that failed: an OS condition (no
// privilege, adapter gone) says which and what to run; anything else gets
// code, message and hint, with the cause logged.
func wifiRadioFailure(err error, code apierr.Code, message, hint string) *apierr.Error {
	if errors.Is(err, troubleshooting.ErrRadioUnavailable) {
		return errWiFiRadioUnavailable().WithCause(err)
	}
	if e := classify.Cause(err); e != nil {
		return e
	}
	return apierr.Wrap(err, code, message, hint)
}
