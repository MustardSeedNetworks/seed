package api

// handlers_network_ip.go carries interface addressing: the reported IPv4/IPv6
// configuration, DHCP lease and timing, and the static/DHCP settings handlers.

import (
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/network/ipconfig"
)

// IP configuration mode constants.
const (
	ipModeDHCP   = "dhcp"
	ipModeStatic = "static"
)

// Parsing and validation constants.
const (
	// decimalBase is the base for decimal number parsing (0-9 digits).
	decimalBase = 10

	// minUniqueLocalAddrLen is the minimum length for IPv6 unique local address prefix check.
	minUniqueLocalAddrLen = 2
)

// addressChangeWindow is how long an address change may take to answer: it can
// wait for another one before its own begins, longer than the server's limit.
const addressChangeWindow = 2*ifaddress.AnswerTimeout + time.Minute

func waitForAddressChange(w http.ResponseWriter, r *http.Request) {
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(addressChangeWindow)); err != nil {
		logging.FromContext(r.Context()).WarnContext(r.Context(),
			"address change keeps the server's write timeout", "error", err)
	}
}

// ============================================================================
// Request/Response Types
// ============================================================================

// IPv4Info represents IPv4 address configuration.
type IPv4Info struct {
	Address    string `json:"address"`
	Subnet     string `json:"subnet"`
	Gateway    string `json:"gateway,omitempty"`
	DHCPServer string `json:"dhcpServer,omitempty"`
	LeaseTime  int    `json:"leaseTime,omitempty"`
}

// IPv6Info represents an IPv6 address configuration.
type IPv6Info struct {
	Address string `json:"address"`
	Prefix  int    `json:"prefix"`
	Scope   string `json:"scope"`  // global, link-local, unique-local
	Source  string `json:"source"` // slaac, dhcpv6, static, temporary
}

// DHCPTimingInfo represents DHCP transaction timing.
//
// Three intervals, not four: DORA's four packets yield Discover->Offer,
// Offer->Request and Request->Ack. There was an Ack field here that nothing
// could populate — applyDHCPTiming never set it — so it went out as 0 on every
// response, describing a phase that does not exist.
type DHCPTimingInfo struct {
	Discover float64 `json:"discover"` // ms, Discover -> Offer
	Offer    float64 `json:"offer"`    // Offer -> Request
	Request  float64 `json:"request"`  // Request -> Ack
	Total    float64 `json:"total"`
}

// IPConfigResponse represents the full IP configuration.
type IPConfigResponse struct {
	Interface string          `json:"interface"`
	MAC       string          `json:"mac"`
	Vendor    string          `json:"vendor,omitempty"` // OUI manufacturer; absent when unregistered
	Mode      string          `json:"mode"`             // dhcp, static, auto
	IPv4      *IPv4Info       `json:"ipv4,omitempty"`
	IPv6      []IPv6Info      `json:"ipv6"`
	DNS       []string        `json:"dns"`
	Timing    *DHCPTimingInfo `json:"timing,omitempty"`
}

// ipAddrInfo holds parsed IP address information.
type ipAddrInfo struct {
	isIPv4  bool
	address string
	subnet  string
	prefix  int
	scope   string
	source  string
}

// IPSettingsRequest represents a request to change IP configuration.
type IPSettingsRequest struct {
	Interface string   `json:"interface"` // the interface to change
	Mode      string   `json:"mode"`      // "dhcp" or "static"
	Address   string   `json:"address"`   // IP address (static mode)
	Netmask   string   `json:"netmask"`   // Subnet mask (static mode)
	Gateway   string   `json:"gateway"`   // Gateway (static mode, optional)
	DNS       []string `json:"dns"`       // DNS servers (static mode, optional)
}

// IPSettingsResponse is what the interface is set to, whoever set it. Mode is
// empty when it is neither DHCP nor a fixed address, or the system does not tell.
type IPSettingsResponse struct {
	Interface string   `json:"interface"` // the interface they belong to
	Mode      string   `json:"mode"`
	Address   string   `json:"address,omitempty"`
	Netmask   string   `json:"netmask,omitempty"`
	Gateway   string   `json:"gateway,omitempty"`
	DNS       []string `json:"dns,omitempty"`

	// Seeds is what Seed itself has set on Linux, where a change is on trial until
	// someone keeps it.
	Seeds *IPSettingsSeeds `json:"seeds,omitempty"`

	// NoDHCP and NoStatic say why the interface cannot be set so.
	NoDHCP   *IPSettingsRefusal `json:"noDhcp,omitempty"`
	NoStatic *IPSettingsRefusal `json:"noStatic,omitempty"`
}

// IPSettingsSeeds is a change that Seed made: on trial, kept, or gone because the
// system's own configuration changed.
type IPSettingsSeeds struct {
	OnTrial     bool   `json:"onTrial"`
	Kept        bool   `json:"kept"`
	Address     string `json:"address,omitempty"` // with its prefix, none for DHCP
	SecondsLeft int    `json:"secondsLeft"`       // of the trial; 0 on the way back
	CanKeep     bool   `json:"canKeep"`
	Removed     bool   `json:"removed"`
}

func seedsOf(st *ifaddress.State) *IPSettingsSeeds {
	if st == nil {
		return nil
	}
	seeds := &IPSettingsSeeds{
		OnTrial: st.OnTrial, Kept: st.Kept, SecondsLeft: st.SecondsLeft, CanKeep: st.CanKeep, Removed: st.Removed,
	}
	if st.Address.IsValid() {
		seeds.Address = st.Address.String()
	}
	return seeds
}

// IPKeepRequest makes a change on trial permanent. Address is the one on trial,
// empty for DHCP, so that nobody keeps another than the one they saw.
type IPKeepRequest struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
}

// IPResetRequest names the interface whose trial ends, or that goes back to the
// system's own settings.
type IPResetRequest struct {
	Interface string `json:"interface"`
}

// audited are the settings as the audit log keeps them, without the refusals.
func (r IPSettingsResponse) audited() IPSettingsRequest {
	return IPSettingsRequest{
		Interface: r.Interface, Mode: r.Mode, Address: r.Address, Netmask: r.Netmask, Gateway: r.Gateway, DNS: r.DNS,
	}
}

// IPSettingsRefusal is a change that is not possible, and what to do instead.
type IPSettingsRefusal struct {
	Message string `json:"message"`
	Hint    string `json:"hint,omitempty"`
}

// handleIPConfig returns IP configuration for the specified or current interface.
// Accepts optional query parameter: ?interface=eth0.
func (s *Server) handleIPConfig(w http.ResponseWriter, r *http.Request) {
	localizer := i18n.FromRequest(r)

	if s.netManager() == nil {
		writeErr(w, r, apierr.New(apierr.Unavailable, localizer.TWithData(
			"errors.service.notAvailable",
			map[string]any{"service": "Network manager"},
		), localizer.T("errors.service.notAvailableHint")))
		return
	}

	if err := s.netManager().RefreshInterfaces(); err != nil {
		writeErr(w, r, osErr(r, err, "errors.network.refreshFailed"))
		return
	}

	// Get interface from query param or fallback to current.
	currentIface := s.getInterfaceFromRequest(r)

	ifaceInfo, err := s.netManager().GetInterface(currentIface)
	if err != nil {
		writeErr(w, r, localErr(r, apierr.InterfaceNotFound, "errors.network.interfaceNotFound",
			"errors.network.interfaceNotFoundHint").WithField("interface").WithCause(err))
		return
	}

	resp := IPConfigResponse{
		Interface: currentIface,
		MAC:       ifaceInfo.HardwareAddr,
		Mode:      "auto", // We'll detect this properly later
		IPv6:      []IPv6Info{},
		DNS:       []string{},
	}
	if s.deviceDisc != nil {
		resp.Vendor = s.deviceDisc.GetOUIDatabase().Lookup(ifaceInfo.HardwareAddr)
	}

	// Parse addresses into IPv4 and IPv6
	for _, addr := range ifaceInfo.Addresses {
		ipInfo := parseIPAddress(addr)
		if ipInfo.isIPv4 {
			resp.IPv4 = &IPv4Info{
				Address: ipInfo.address,
				Subnet:  ipInfo.subnet,
			}
		} else {
			resp.IPv6 = append(resp.IPv6, IPv6Info{
				Address: ipInfo.address,
				Prefix:  ipInfo.prefix,
				Scope:   ipInfo.scope,
				Source:  ipInfo.source,
			})
		}
	}

	// Get DHCP lease info and DNS
	applyDHCPLeaseInfo(&resp, currentIface)

	// Add DHCP timing if available
	s.applyDHCPTiming(&resp)

	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, resp)
}

// handleIPSettings handles GET/PUT for IP configuration settings.
func (s *Server) handleIPSettings(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	localizer := i18n.FromRequest(r)

	switch r.Method {
	case http.MethodGet:
		s.handleIPSettingsGet(w, r)
	case http.MethodPut:
		s.handleIPSettingsPut(w, r, logger, localizer)
	default:
		writeMethodNotAllowed(w, r) // fixes #694
	}
}

// handleIPSettingsGet returns the current IP configuration settings.
func (s *Server) handleIPSettingsGet(w http.ResponseWriter, r *http.Request) {
	settings, err := s.ipSettings(r, s.netManager().GetCurrentInterface())
	if err != nil {
		s.writeIPApplyError(w, r, i18n.FromRequest(r), &ipconfig.UnreadableError{Cause: err})
		return
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, settings)
}

func (s *Server) ipSettings(r *http.Request, iface string) (IPSettingsResponse, error) {
	if iface == "" {
		return IPSettingsResponse{}, nil
	}
	st, err := s.networkIP.Settings(iface)
	if err != nil {
		return IPSettingsResponse{Interface: iface}, err
	}
	return IPSettingsResponse{
		Interface: iface,
		Mode:      st.Mode,
		Address:   st.Address,
		Netmask:   st.Netmask,
		Gateway:   st.Gateway,
		DNS:       st.DNS,

		Seeds: seedsOf(st.Seeds),

		NoDHCP:   refusalOf(r, st.NoDHCP),
		NoStatic: refusalOf(r, st.NoStatic),
	}, nil
}

func refusalOf(r *http.Request, err error) *IPSettingsRefusal {
	refused := ipRefusal(r, err)
	if refused == nil {
		return nil
	}
	return &IPSettingsRefusal{Message: refused.Message, Hint: refused.Hint}
}

// handleIPSettingsPut updates the IP configuration settings.
func (s *Server) handleIPSettingsPut(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) {
	var req IPSettingsRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}

	if !s.requireChangeTarget(w, r, req.Interface, s.netManager().GetCurrentInterface(), actionSettings) {
		return
	}
	waitForAddressChange(w, r)
	// Seed refuses a change of settings that cannot be read, and says why.
	before, _ := s.ipSettings(r, req.Interface)
	err := s.networkIP.Apply(req.Interface, req.Mode, ipconfig.StaticIP{
		Address: req.Address, Netmask: req.Netmask, Gateway: req.Gateway, DNS: req.DNS,
	})
	if err != nil {
		s.writeIPApplyError(w, r, localizer, err)
		return
	}
	after := req
	if now, readErr := s.ipSettings(r, req.Interface); readErr == nil {
		after = now.audited()
	}
	recordSettingsAudit(s, r, auditIPUpdated, "ip", before.audited(), after)

	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
		Status:  statusSuccess,
		Message: "IP configuration updated",
	})
}

// handleIPSettingsKeep handles POST /api/v1/telemetry/ipconfig/settings/keep.
func (s *Server) handleIPSettingsKeep(w http.ResponseWriter, r *http.Request) {
	logger, localizer := logging.FromContext(r.Context()), i18n.FromRequest(r)
	var req IPKeepRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) ||
		!s.requireChangeTarget(w, r, req.Interface, s.netManager().GetCurrentInterface(), actionSettings) {
		return
	}
	var address netip.Prefix
	if req.Address != "" {
		var err error
		if address, err = netip.ParsePrefix(req.Address); err != nil {
			writeErr(w, r, localErr(r, apierr.InvalidInput,
				"errors.network.noTrial", "errors.network.noTrialHint").WithField("address").WithCause(err))
			return
		}
	}
	waitForAddressChange(w, r)
	if err := s.networkIP.Keep(req.Interface, address); err != nil {
		if refused := ipRefusal(r, err); refused != nil {
			writeErr(w, r, refused)
			return
		}
		writeErr(w, r, osErr(r, err, "errors.network.keepFailed"))
		return
	}
	recordSettingsAudit(s, r, auditIPKept, "ip", IPKeepRequest{Interface: req.Interface}, req)
	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
		Status: statusSuccess, Message: "IP configuration kept",
	})
}

// handleIPSettingsEndTrial handles POST /api/v1/telemetry/ipconfig/settings/end-trial.
func (s *Server) handleIPSettingsEndTrial(w http.ResponseWriter, r *http.Request) {
	s.ipSettingsBack(w, r, s.networkIP.EndTrial, auditIPTrialEnded)
}

// handleIPSettingsReset handles POST /api/v1/telemetry/ipconfig/settings/reset.
func (s *Server) handleIPSettingsReset(w http.ResponseWriter, r *http.Request) {
	s.ipSettingsBack(w, r, s.networkIP.Reset, auditIPReset)
}

// ipSettingsBack answers both ways back, which differ in what stays.
func (s *Server) ipSettingsBack(
	w http.ResponseWriter, r *http.Request, back func(iface string) error, action settingsAction[IPSettingsRequest],
) {
	logger, localizer := logging.FromContext(r.Context()), i18n.FromRequest(r)
	var req IPResetRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) ||
		!s.requireChangeTarget(w, r, req.Interface, s.netManager().GetCurrentInterface(), actionSettings) {
		return
	}
	waitForAddressChange(w, r)
	before, _ := s.ipSettings(r, req.Interface)
	err := back(req.Interface)
	// Without an address what was to go is gone all the same.
	if err == nil || errors.Is(err, ifaddress.ErrNoAddress) {
		after, _ := s.ipSettings(r, req.Interface)
		recordSettingsAudit(s, r, action, "ip", before.audited(), after.audited())
	}
	if err != nil {
		if refused := ipRefusal(r, err); refused != nil {
			writeErr(w, r, refused)
			return
		}
		writeErr(w, r, ipChangeErr(r, err, "errors.network.resetFailed"))
		return
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, StatusMessageResponse{
		Status: statusSuccess, Message: "IP configuration reset",
	})
}

// writeIPApplyError maps an IPService.Apply sentinel to a localized apierr
// response naming the failed step and its next step.
func (s *Server) writeIPApplyError(
	w http.ResponseWriter,
	r *http.Request,
	localizer *i18n.Localizer,
	err error,
) {
	if unread, ok := errors.AsType[*ipconfig.UnreadableError](err); ok {
		writeErr(w, r, apierr.Wrap(err, apierr.Precondition,
			withReason(localizer, "errors.network.currentUnreadable", unread.Cause.Error()),
			localizer.T("errors.network.currentUnreadableHint")))
		return
	}
	if refused := ipRefusal(r, err); refused != nil {
		writeErr(w, r, refused)
		return
	}
	switch {
	case errors.Is(err, ipconfig.ErrInvalidMode):
		writeErr(
			w,
			r,
			localErr(
				r,
				apierr.InvalidInput,
				"errors.network.invalidMode",
				"errors.network.invalidModeHint",
			).WithField("mode"),
		)
	case errors.Is(err, ipconfig.ErrInvalidConfig):
		// Rejected before anything was applied, so it is the request that is
		// wrong, not the server. The reason names the offending field and is
		// the only way the operator learns which one (#50).
		writeErr(
			w,
			r,
			apierr.New(apierr.InvalidInput, withReason(localizer, "errors.network.invalidConfig", err.Error()),
				localizer.T("errors.api.correctAndResendHint")),
		)
	case errors.Is(err, ipconfig.ErrStaticConfig):
		writeErr(w, r, ipChangeErr(r, err, "errors.network.staticConfigFailed"))
	case errors.Is(err, ipconfig.ErrDHCPConfig):
		writeErr(w, r, ipChangeErr(r, err, "errors.network.dhcpConfigFailed"))
	default: // ErrRefresh
		writeErr(w, r, osErr(r, err, "errors.network.refreshFailed"))
	}
}

// ipRefusal is a change that Seed did not begin because it cannot make it on
// this interface, or an address that is in use, or nil.
func ipRefusal(r *http.Request, err error) *apierr.Error {
	if refused := helperRefusal(r, err); refused != nil {
		return refused
	}
	switch {
	case errors.Is(err, ipconfig.ErrAddressInUse):
		return withOutcome(r, err, localErr(r, apierr.Precondition,
			"errors.network.addressInUse", "errors.network.addressInUseHint").WithCause(err))
	case errors.Is(err, ipconfig.ErrNoLink):
		return localErr(r, apierr.Precondition, "errors.network.noLink", "errors.network.noLinkHint")
	case errors.Is(err, ipconfig.ErrNotPossible):
		return localErr(r, apierr.Precondition,
			"errors.network.notPossible", "errors.network.notPossibleHint").WithCause(err)
	}
	return nil
}

// helperRefusal is why the root helper on Linux did not do it, or nil. A change
// that failed is none, except where the interface has no address after it.
func helperRefusal(r *http.Request, err error) *apierr.Error {
	code, ok := errors.AsType[ifaddress.CodeError](err)
	if !ok {
		return nil
	}
	key := map[ifaddress.CodeError]string{
		ifaddress.ErrRefused:         "noHelper",
		ifaddress.ErrNoHelper:        "noHelper",
		ifaddress.ErrNoManager:       "noManager",
		ifaddress.ErrNoProfile:       "noProfile",
		ifaddress.ErrFixedBySystem:   "fixedBySystem",
		ifaddress.ErrNoDHCP:          "noDhcp",
		ifaddress.ErrUnsupported:     "profileUnsupported",
		ifaddress.ErrOldNetworkd:     "networkdTooOld",
		ifaddress.ErrNotStored:       "profileNotStored",
		ifaddress.ErrSecretElsewhere: "secretElsewhere",
		ifaddress.ErrTrialRunning:    "trialRunning",
		ifaddress.ErrNoTrial:         "noTrial",
		ifaddress.ErrNoHardware:      "noHardware",
		ifaddress.ErrSystemChanged:   "systemChanged",
		ifaddress.ErrNoAddress:       "noAddress",
	}[code]
	if key == "" {
		return nil
	}
	return localErr(r, apierr.Precondition, "errors.network."+key, "errors.network."+key+"Hint").WithCause(err)
}

// ipChangeErr is a change that failed, and what became of the interface.
func ipChangeErr(r *http.Request, err error, messageKey string) *apierr.Error {
	return withOutcome(r, err, osErr(r, err, messageKey))
}

// withOutcome adds to e what err says became of the interface.
func withOutcome(r *http.Request, err error, e *apierr.Error) *apierr.Error {
	localizer := i18n.FromRequest(r)
	switch {
	case errors.Is(err, ipconfig.ErrPutBack):
		e.Message = strings.TrimSuffix(e.Message, ".") + ". " + localizer.T("errors.network.putBack")
	case errors.Is(err, ipconfig.ErrNotPutBack):
		e.Message = strings.TrimSuffix(e.Message, ".") + ". " + localizer.T("errors.network.notPutBack")
	}
	return e
}

// applyDHCPLeaseInfo populates the response with DHCP lease information.
func applyDHCPLeaseInfo(resp *IPConfigResponse, currentIface string) {
	leaseInfo, err := dhcp.GetLeaseInfo(currentIface)
	if err != nil || leaseInfo == nil {
		// Fallback: Try to get DNS servers from system
		resp.DNS = getSystemDNS()
		return
	}

	if resp.IPv4 != nil {
		if leaseInfo.Gateway != "" {
			resp.IPv4.Gateway = leaseInfo.Gateway
		}
		if leaseInfo.DHCPServer != "" {
			resp.IPv4.DHCPServer = leaseInfo.DHCPServer
			resp.Mode = ipModeDHCP
		}
		if leaseInfo.LeaseTime > 0 {
			resp.IPv4.LeaseTime = leaseInfo.LeaseTime
		}
	}

	// Use DNS from lease if available, otherwise fallback to system
	if len(leaseInfo.DNS) > 0 {
		resp.DNS = leaseInfo.DNS
	} else {
		resp.DNS = getSystemDNS()
	}
}

// applyDHCPTiming adds DHCP timing information to the response.
func (s *Server) applyDHCPTiming(resp *IPConfigResponse) {
	if s.dhcpMonitor() == nil {
		return
	}
	timing := s.dhcpMonitor().GetLastTiming()
	if timing == nil {
		return
	}
	ms := timing.ToMs()
	resp.Timing = &DHCPTimingInfo{
		Discover: ms.Discover,
		Offer:    ms.Offer,
		Request:  ms.Request,
		Total:    ms.Total,
	}
}

// parseIPAddress parses an IP address string (with CIDR) into components.
func parseIPAddress(addr string) ipAddrInfo {
	info := ipAddrInfo{
		scope:  "global",
		source: "static",
	}

	// Split address and prefix
	parts := splitCIDR(addr)
	info.address = parts[0]
	prefixStr := parts[1]

	// Determine if IPv4 or IPv6
	if isIPv4Address(info.address) {
		info.isIPv4 = true
		info.subnet = prefixStr
	} else {
		info.isIPv4 = false
		info.prefix = parsePrefix(prefixStr)

		// Determine IPv6 scope
		switch {
		case isLinkLocal(info.address):
			info.scope = "link-local"
		case isUniqueLocal(info.address):
			info.scope = "unique-local"
		default:
			info.scope = "global"
		}

		// Determine source (simplified - would need more info for accurate detection)
		info.source = "slaac"
	}

	return info
}

func splitCIDR(addr string) [2]string {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == '/' {
			return [2]string{addr[:i], addr[i+1:]}
		}
	}
	return [2]string{addr, ""}
}

func isIPv4Address(addr string) bool {
	for _, c := range addr {
		if c == ':' {
			return false
		}
	}
	return true
}

func parsePrefix(s string) int {
	var result int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			result = result*decimalBase + int(c-'0')
		}
	}
	return result
}

func isLinkLocal(addr string) bool {
	// IPv6 link-local starts with fe80::
	return len(addr) >= 4 && (addr[:4] == "fe80" || addr[:4] == "FE80")
}

func isUniqueLocal(addr string) bool {
	// IPv6 unique local starts with fc or fd
	if len(addr) < minUniqueLocalAddrLen {
		return false
	}
	c := addr[0]
	c2 := addr[1]
	return (c == 'f' || c == 'F') && (c2 == 'c' || c2 == 'C' || c2 == 'd' || c2 == 'D')
}

// getSystemDNS returns the host's configured resolvers, used as the IP config
// fallback when a DHCP lease carries none of its own.
func getSystemDNS() []string {
	return dns.GetSystemDNS()
}
