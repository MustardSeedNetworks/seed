package troubleshooting

import (
	"errors"

	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

// ErrRadioUnavailable is returned by the management use-cases when the Wi-Fi
// manager (radio control surface) is not present. The handler maps it to a
// 503 Service Unavailable, preserving the pre-strangle behavior.
var ErrRadioUnavailable = errors.New("wifi manager not available")

// Hardware is the Wi-Fi radio + scan surface the management use-cases need. It
// is defined here at the consumer (ADR-0016 interface-segregation) and satisfied
// by an adapter over *wifi.Manager + *wifi.Scanner. The Available reporters let
// the use-case mirror the "adapter not present" degraded responses without the
// handler reaching into the service container.
type Hardware interface {
	ManagerAvailable() bool
	ScannerAvailable() bool
	IsWireless() bool
	IsWirelessInterface(name string) bool
	SetInterface(name string)
	Scan(iface string) ([]*wifi.ScannedNetwork, error)
	Connect(iface, ssid, password string) (*wifi.ConnectionResult, error)
	Disconnect(iface string) (*wifi.ConnectionResult, error)
}

// InterfaceLister enumerates the host's wireless interface names. Satisfied by
// an adapter over the network interface manager.
type InterfaceLister interface {
	WirelessInterfaceNames() []string
}

// InterfaceStore reads and persists the configured Wi-Fi interface selection.
// The port speaks only in strings so the use-case stays free of the config
// package; the adapter owns the locking and on-disk save.
type InterfaceStore interface {
	// ResolvedWiFiInterface returns the configured Wi-Fi interface, falling back
	// to the default interface when no dedicated Wi-Fi interface is set.
	ResolvedWiFiInterface() string
	// SaveWiFiInterface persists name as the Wi-Fi interface selection.
	SaveWiFiInterface(name string) error
}

// Management is the Wi-Fi settings/scan/status/connect use-case. Handlers depend
// on it instead of on the service container, the config, or the network manager.
type Management struct {
	hw     Hardware
	lister InterfaceLister
	store  InterfaceStore
}

// NewManagement builds the management use-case over its narrow dependencies.
func NewManagement(hw Hardware, lister InterfaceLister, store InterfaceStore) *Management {
	return &Management{hw: hw, lister: lister, store: store}
}

// SettingsResult is the Wi-Fi settings read model: the active interface, the
// available wireless interfaces, and whether the active one is wireless.
type SettingsResult struct {
	Interface     string
	AvailableWiFi []string
	IsWireless    bool
}

// Settings returns the current Wi-Fi settings.
func (m *Management) Settings() SettingsResult {
	return SettingsResult{
		Interface:     m.store.ResolvedWiFiInterface(),
		AvailableWiFi: m.lister.WirelessInterfaceNames(),
		IsWireless:    m.hw.ManagerAvailable() && m.hw.IsWireless(),
	}
}

// UpdateInterface sets and persists the Wi-Fi interface selection, also pointing
// the radio at the new interface when one is given.
func (m *Management) UpdateInterface(name string) error {
	if name != "" && m.hw.ManagerAvailable() {
		m.hw.SetInterface(name)
	}
	return m.store.SaveWiFiInterface(name)
}

// ScanResult is the neighbor-scan read model. Error is empty on success; when
// set it carries the user-facing reason the scan could not run or complete.
// Networks is always non-nil so it serializes as [] rather than null.
type ScanResult struct {
	Interface string
	Available bool
	Error     string
	// Remediation is set only when the scan failed for a reason an operator can
	// act on; today that is the macOS state where the OS withholds network
	// identifiers from this process (#2670).
	Remediation string
	Networks    []*wifi.ScannedNetwork
	// Old means no new scan could be started, so Networks are earlier results.
	Old bool
}

// Scan performs a neighbor-AP scan on the requested interface, falling back to
// the configured interface when requestedIface is empty. It degrades (never
// errors) to an Available=false / Error-bearing result when the scanner or a
// wireless adapter is absent, and refuses an interface that is not one of the
// host's Wi-Fi adapters rather than scanning a different one.
func (m *Management) Scan(requestedIface string) ScanResult {
	iface := requestedIface
	if iface == "" {
		iface = m.store.ResolvedWiFiInterface()
	}
	empty := []*wifi.ScannedNetwork{}

	switch {
	case !m.hw.ScannerAvailable():
		return ScanResult{
			Interface:   iface,
			Available:   false,
			Error:       "The Wi-Fi scanner did not start with the service.",
			Remediation: "The service log from startup names the reason; fix it, then restart the service.",
			Networks:    empty,
		}
	case requestedIface != "" && !m.hw.IsWirelessInterface(iface):
		return ScanResult{
			Interface:   iface,
			Available:   false,
			Error:       iface + " is not a Wi-Fi adapter.",
			Remediation: "Choose a Wi-Fi adapter to scan.",
			Networks:    empty,
		}
	case !m.hw.IsWirelessInterface(iface):
		return ScanResult{
			Interface:   iface,
			Available:   false,
			Error:       "This host has no Wi-Fi adapter to scan with.",
			Remediation: "Connect a Wi-Fi adapter, then choose it under Settings > Network.",
			Networks:    empty,
		}
	}

	networks, err := m.hw.Scan(iface)
	old := errors.Is(err, wifi.ErrNotScanned)
	if err != nil && !old {
		// Withheld scan results cannot establish that the airspace is empty.
		if errors.Is(err, wifi.ErrDetailsWithheld) {
			reason, remediation := wifi.WithheldExplanation()
			return ScanResult{
				Interface:   iface,
				Available:   true,
				Error:       reason,
				Remediation: remediation,
				Networks:    empty,
			}
		}
		return scanFailure(iface, err)
	}
	return ScanResult{Interface: iface, Available: true, Networks: networks, Old: old}
}

// StatusResult is the adapter-status read model returned by Status.
type StatusResult struct {
	Status            string
	Message           string
	CurrentInterface  string
	IsWireless        bool
	AvailableAdapters []string
	CanScan           bool
}

// Status reports the wireless adapter state without performing a scan, resolving
// the current interface the same way Scan does.
func (m *Management) Status(requestedIface string) StatusResult {
	adapters := m.lister.WirelessInterfaceNames()
	iface := requestedIface
	if iface == "" {
		iface = m.store.ResolvedWiFiInterface()
	}
	isWireless := m.hw.ManagerAvailable() && m.hw.IsWireless()

	var status, message string
	switch {
	case len(adapters) == 0:
		status = "unavailable"
		message = "No wireless adapter detected. Connect a WiFi adapter to scan networks."
	case !isWireless:
		status = "available"
		message = "Wireless adapter available but not selected as current interface."
	default:
		status = "ready"
		message = "Wireless adapter ready for scanning."
	}

	return StatusResult{
		Status:            status,
		Message:           message,
		CurrentInterface:  iface,
		IsWireless:        isWireless,
		AvailableAdapters: adapters,
		CanScan:           isWireless && len(adapters) > 0,
	}
}

// Connect attempts to join an SSID with iface. It returns ErrRadioUnavailable when the
// radio is absent; any other error is the underlying connect failure.
func (m *Management) Connect(iface, ssid, password string) (*wifi.ConnectionResult, error) {
	if !m.hw.ManagerAvailable() {
		return nil, ErrRadioUnavailable
	}
	return m.hw.Connect(iface, ssid, password)
}

// Disconnect drops the current association of iface, returning ErrRadioUnavailable when
// the radio is absent.
func (m *Management) Disconnect(iface string) (*wifi.ConnectionResult, error) {
	if !m.hw.ManagerAvailable() {
		return nil, ErrRadioUnavailable
	}
	return m.hw.Disconnect(iface)
}

// scanFailure reports a scan the radio refused or could not run: what
// happened and the next step, from the classified cause when it is an OS
// condition (no privilege, adapter gone, adapter busy). The cause is logged,
// because the result is a 200 with no request-scoped error writer to log it.
func scanFailure(iface string, err error) ScanResult {
	logging.GetLogger().Warn("Wi-Fi scan failed", "event", "wifi.scan.failed",
		"interface", logsafe.String(iface), "error", logsafe.Err(err))
	res := ScanResult{
		Interface: iface,
		Available: true,
		Error:     "The Wi-Fi scan on " + iface + " failed.",
		Remediation: "Check that " + iface + " is up and not in use by another scanning tool, then retry. " +
			"The service log has the cause under event=wifi.scan.failed.",
		Networks: []*wifi.ScannedNetwork{},
	}
	if e := classify.Cause(err); e != nil {
		res.Error = "The Wi-Fi scan on " + iface + " failed: " + e.Message
		res.Remediation = e.Hint
	}
	return res
}
