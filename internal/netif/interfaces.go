// Package netif handles network interface management, monitoring, and configuration.
// Provides cross-platform interface enumeration, property detection (type, speed, duplex),
// and platform-specific implementations for Linux and macOS interface introspection.
package netif

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif/carrier"
	"github.com/MustardSeedNetworks/seed/internal/netif/detection"
)

// InterfaceType represents the type of network interface.
type InterfaceType string

// Network interface type constants.
const (
	InterfaceTypeEthernet InterfaceType = "ethernet"
	InterfaceTypeWiFi     InterfaceType = "wifi"
	InterfaceTypeLoopback InterfaceType = "loopback"
	InterfaceTypeVirtual  InterfaceType = "virtual"
	InterfaceTypeOther    InterfaceType = "other"
)

// ipv4BitLength is the number of bits in an IPv4 address (32 bits).
// Used for CIDR mask calculations and netmask validation.
const ipv4BitLength = 32

// InterfaceInfo contains information about a network interface.
type InterfaceInfo struct {
	Name          string        `json:"name"`
	FriendlyName  string        `json:"friendlyName,omitempty"` // Human-readable name (e.g., "Intel I225-V")
	Description   string        `json:"description,omitempty"`  // Brief description (e.g., "2.5 Gbps Ethernet")
	Type          InterfaceType `json:"type"`
	Up            bool          `json:"up"`
	Running       bool          `json:"running"`
	HardwareAddr  string        `json:"hardwareAddr"`
	MTU           int           `json:"mtu"`
	Addresses     []string      `json:"addresses"`
	Speed         int64         `json:"speed,omitempty"`         // Speed in bits per second
	SpeedDisplay  string        `json:"speedDisplay,omitempty"`  // Human-readable speed (e.g., "2.5 Gbps")
	ChipsetVendor string        `json:"chipsetVendor,omitempty"` // NIC vendor (e.g., "Intel")
	ChipsetModel  string        `json:"chipsetModel,omitempty"`  // NIC model (e.g., "I225-V")
	HasTDR        bool          `json:"hasTDR,omitempty"`        // Supports cable diagnostics
	HasDOM        bool          `json:"hasDOM,omitempty"`        // Supports fiber optics monitoring
	Score         int           `json:"score,omitempty"`         // Detection score for auto-selection
}

// LinkStatus contains link layer status information.
type LinkStatus struct {
	Speed      string   `json:"speed"`      // e.g., "1000Mb/s"
	Duplex     string   `json:"duplex"`     // "full" or "half"
	LinkUp     bool     `json:"linkUp"`     // Deprecated: use Carrier && HasIP for accurate status
	Carrier    bool     `json:"carrier"`    // Physical link/carrier detected (Layer 2)
	HasIP      bool     `json:"hasIP"`      // Has routable IP address (Layer 3)
	Advertised []string `json:"advertised"` // Advertised link modes
	AutoNeg    bool     `json:"autoNeg"`    // Auto-negotiation enabled
}

// detectionTTL bounds how often RefreshInterfaces re-runs interface detection.
// Detection is the slow per-interface part (speed, chipset, scoring; a helper
// process per interface on Windows). The flag and address pass that keeps
// carrier and IP state live is one cheap kernel read and runs on every call.
const detectionTTL = 10 * time.Second

// interfaceDetector is the detection port RefreshInterfaces runs behind.
type interfaceDetector interface {
	DetectAll() ([]detection.InterfaceScore, error)
}

// Manager handles network interface operations.
type Manager struct {
	mu               sync.RWMutex
	currentInterface string
	interfaces       map[string]*InterfaceInfo
	detector         interfaceDetector
	now              func() time.Time

	// detectMu serialises detection so a burst of polls that all find the
	// cache stale runs it once; the rest wait and read the fresh result.
	detectMu   sync.Mutex
	detectedAt time.Time
	detected   map[string]*detection.InterfaceScore

	// Callback management for interface change notifications
	callbackMu sync.RWMutex
	callbacks  []InterfaceChangeCallback

	// Seams for every configuration write, so a test never reconfigures a
	// live interface. Nil means the real implementations.
	snapshotter configSnapshotter
	applier     configApplier
}

// NewManager creates a new network manager.
func NewManager(defaultInterface string) (*Manager, error) {
	m := &Manager{
		currentInterface: defaultInterface,
		interfaces:       make(map[string]*InterfaceInfo),
		detector:         detection.NewDetector(),
		now:              time.Now,
	}
	if err := m.RefreshInterfaces(); err != nil {
		return nil, fmt.Errorf(
			"failed to refresh interfaces during manager initialization: %w",
			err,
		)
	}
	return m, nil
}

// RefreshInterfaces updates the list of available interfaces.
// Enriches interface information with detection data including friendly names,
// chipset info, TDR/DOM capabilities, and scoring for auto-selection.
// For mock managers (detector is nil), this is a no-op to preserve pre-defined test data.
func (m *Manager) RefreshInterfaces() error {
	// Skip refresh for mock managers (detector is nil) to preserve pre-defined test data
	if m.detector == nil {
		return nil
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return fmt.Errorf("failed to get interfaces: %w", err)
	}

	scoreMap := m.detectionScores()

	// Build new map first, then swap under lock
	newInterfaces := make(map[string]*InterfaceInfo)

	for _, iface := range ifaces {
		info := &InterfaceInfo{
			Name:         iface.Name,
			Type:         interfaceType(iface, scoreMap[iface.Name]),
			Up:           iface.Flags&net.FlagUp != 0,
			Running:      carrier.Present(iface),
			HardwareAddr: iface.HardwareAddr.String(),
			MTU:          max(iface.MTU, 0), // Windows says -1 for loopback, which has none
			Addresses:    []string{},
		}

		// Get IP addresses
		addrs, addrErr := iface.Addrs()
		if addrErr == nil {
			for _, addr := range addrs {
				info.Addresses = append(info.Addresses, addr.String())
			}
		}

		// Enrich with detection data if available
		if score := scoreMap[iface.Name]; score != nil {
			info.FriendlyName = score.FriendlyName
			info.Description = score.Description
			info.Speed = score.Speed
			info.SpeedDisplay = score.SpeedDisplay
			info.ChipsetVendor = score.ChipsetVendor
			info.ChipsetModel = score.ChipsetModel
			info.HasTDR = score.HasTDR
			info.HasDOM = score.HasDOM
			info.Score = score.Score
		}

		newInterfaces[iface.Name] = info
	}

	// Swap under lock
	m.mu.Lock()
	m.interfaces = newInterfaces
	m.mu.Unlock()

	return nil
}

// detectionScores returns the per-interface detection data, re-running the
// detector only once the last pass is older than detectionTTL. A failed pass
// keeps whatever the previous one found.
func (m *Manager) detectionScores() map[string]*detection.InterfaceScore {
	m.detectMu.Lock()
	defer m.detectMu.Unlock()

	if m.detected != nil && m.now().Sub(m.detectedAt) < detectionTTL {
		return m.detected
	}

	scores, err := m.detector.DetectAll()
	if err != nil {
		logging.GetLogger().Warn("interface detection failed", "error", err)
		return m.detected
	}
	m.detected = make(map[string]*detection.InterfaceScore, len(scores))
	for i := range scores {
		m.detected[scores[i].Name] = &scores[i]
	}
	m.detectedAt = m.now()
	return m.detected
}

// GetInterfaces returns all available interfaces.
func (m *Manager) GetInterfaces() []*InterfaceInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*InterfaceInfo, 0, len(m.interfaces))
	for _, info := range m.interfaces {
		result = append(result, info)
	}
	return result
}

// GetUsableInterfaces returns the interfaces an operator may work with:
// ethernet and wifi, plus whatever interface the daemon is currently bound to,
// whichever type that turned out to be.
//
// The selected interface is included unconditionally because the alternative
// is a listing that contradicts the daemon (seed#2692): interfaceType names
// such an interface InterfaceTypeOther, and [Manager.FindFirstAvailable] will
// happily select an InterfaceTypeOther interface that carries a routable
// address — feth0 on macOS, and equally bond0, ppp0 or usb0 — so filtering the
// listing by type alone dropped the very interface every measurement on the
// page was taken from. An unselected interface of those types is still noise
// and is still excluded, except on Windows: there an operator can only choose what
// the page shows, and the address of a wired network can be on such an adapter
// (a Hyper-V switch), which selection takes last.
func (m *Manager) GetUsableInterfaces() []*InterfaceInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	result := make([]*InterfaceInfo, 0, len(m.interfaces))
	for _, info := range m.interfaces {
		if info.Name == m.currentInterface || offered(info, otherIsSoftware) {
			result = append(result, info)
		}
	}
	return result
}

// offered reports whether an operator can choose the interface. others is whether one
// of no known type counts, once it has an address.
func offered(info *InterfaceInfo, others bool) bool {
	return info.Type == InterfaceTypeEthernet || info.Type == InterfaceTypeWiFi ||
		others && info.Type == InterfaceTypeOther && info.Up && hasRoutableAddress(info.Addresses)
}

// GetInterface returns information about a specific interface.
func (m *Manager) GetInterface(name string) (*InterfaceInfo, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	info, ok := m.interfaces[name]
	if !ok {
		return nil, fmt.Errorf("interface %s not found", name)
	}
	return info, nil
}

// GetCurrentInterface returns the currently selected interface.
func (m *Manager) GetCurrentInterface() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.currentInterface
}

// SetCurrentInterface sets the active interface.
func (m *Manager) SetCurrentInterface(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.interfaces[name]; !ok {
		return fmt.Errorf("interface %s not found", name)
	}
	m.currentInterface = name
	return nil
}

// InterfaceChangeCallback is called when the active interface changes.
// #756: Used to notify modules to rebind when auto-detection switches interfaces.
type InterfaceChangeCallback func(oldInterface, newInterface string)

// OnInterfaceChange registers a callback to be notified when the active interface changes.
// #756: Modules use this to rebind when auto-detection switches interfaces.
func (m *Manager) OnInterfaceChange(callback InterfaceChangeCallback) {
	m.callbackMu.Lock()
	defer m.callbackMu.Unlock()
	m.callbacks = append(m.callbacks, callback)
}

// notifyInterfaceChange notifies all registered callbacks of an interface change.
func (m *Manager) notifyInterfaceChange(oldInterface, newInterface string) {
	m.callbackMu.RLock()
	callbacks := make([]InterfaceChangeCallback, len(m.callbacks))
	copy(callbacks, m.callbacks)
	m.callbackMu.RUnlock()

	for _, cb := range callbacks {
		go cb(oldInterface, newInterface)
	}
}

// IsWireless returns true if the interface is a wireless interface.
func (m *Manager) IsWireless(name string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	info, ok := m.interfaces[name]
	if !ok {
		return false
	}
	return info.Type == InterfaceTypeWiFi
}

// StaticIPConfig contains static IP configuration.
type StaticIPConfig struct {
	Address string   `json:"address"`
	Netmask string   `json:"netmask"`
	Gateway string   `json:"gateway"`
	DNS     []string `json:"dns"`
}

// ConfigureStaticIP applies a static IP configuration to an interface.
// Requires root/administrator privileges.
// Implementation is platform-specific (interfaces_linux.go, interfaces_darwin.go).
//
// The previous configuration is captured first and restored if any step of the
// apply fails. Each platform applies address, gateway and DNS in sequence and
// returns on the first error, so without this a failure partway through leaves
// the interface on its new address with its old default route — unreachable,
// and needing physical access to recover (#50).
//
// An interface with no current address has nothing to restore, and the apply
// proceeds without a rollback: configuring an unconfigured interface is the
// ordinary case. Settings that are there and cannot be read refuse the change
// with UnreadableError, and Windows an interface without a link with ErrNoLink,
// before anything is touched.
func (m *Manager) ConfigureStaticIP(iface string, cfg *StaticIPConfig) error {
	// Validate input
	if err := validateIPConfig(cfg); err != nil {
		return err
	}

	return m.changeInterface(iface, func(applier configApplier) error {
		return applier.Apply(iface, cfg)
	})
}

// changeInterface makes a change that is several steps, and puts the previous
// settings back if it fails and undo says that they can be.
func (m *Manager) changeInterface(iface string, change func(configApplier) error) error {
	applier, snapshotter, err := m.accessTo(iface)
	if err != nil {
		return err
	}
	previous, err := snapshotter.Snapshot(iface)
	if errors.Is(err, ErrNoLink) || errors.Is(err, ErrNotPossible) {
		return err
	}
	if err != nil && !errors.Is(err, errNothingToRestore) {
		return &UnreadableError{Cause: err}
	}
	return changeOrPutBack(applier, iface, previous, func() error { return change(applier) })
}

// accessTo returns what writes and reads the settings of iface: the ones the
// manager was given, or those of the platform.
func (m *Manager) accessTo(iface string) (configApplier, configSnapshotter, error) {
	if m.applier != nil && m.snapshotter != nil {
		return m.applier, m.snapshotter, nil
	}
	to, err := resolveTarget(iface)
	if err != nil {
		return nil, nil, err
	}
	platform := platformApplier{to: to, manager: m}
	if m.applier != nil {
		return m.applier, platform, nil
	}
	return platform, platform, nil
}

// ConfigureDHCP switches an interface to DHCP mode.
// Requires root/administrator privileges.
// Implementation is platform-specific (interfaces_linux.go, interfaces_darwin.go).
//
// A failure is undone, as with a static address.
func (m *Manager) ConfigureDHCP(iface string) error {
	return m.changeInterface(iface, func(applier configApplier) error {
		return applier.DHCP(iface)
	})
}

// SetMTU sets the MTU (Maximum Transmission Unit) for an interface.
// Valid MTU range is typically 68-9000 (Ethernet jumbo frames).
// Requires root/administrator privileges.
// Implementation is platform-specific (interfaces_linux.go, interfaces_darwin.go).
func (m *Manager) SetMTU(iface string, mtu int) error {
	// Validate MTU range
	if mtu < 68 || mtu > 9000 {
		return fmt.Errorf("invalid MTU %d: must be between 68 and 9000", mtu)
	}

	applier, _, err := m.accessTo(iface)
	if err != nil {
		return err
	}
	return applier.SetMTU(iface, mtu)
}

// validateIPConfig validates the static IP configuration.
func validateIPConfig(cfg *StaticIPConfig) error {
	if cfg.Address == "" {
		return errors.New("IP address is required")
	}
	if cfg.Netmask == "" {
		return errors.New("netmask is required")
	}

	// Validate IP address
	if _, ok := parseIPv4(cfg.Address); !ok {
		return fmt.Errorf("invalid IP address: %s", cfg.Address)
	}

	// Validate netmask (can be CIDR prefix or dotted notation)
	if !isValidNetmask(cfg.Netmask) {
		return fmt.Errorf("invalid netmask: %s", cfg.Netmask)
	}

	// Validate gateway if provided
	if cfg.Gateway != "" {
		if _, ok := parseIPv4(cfg.Gateway); !ok {
			return fmt.Errorf("invalid gateway: %s", cfg.Gateway)
		}
	}

	// Validate DNS servers if provided. A resolver may be anywhere, on-subnet
	// or not, so it gets no reachability check.
	for _, dns := range cfg.DNS {
		if _, ok := parseIPv4(dns); !ok {
			return fmt.Errorf("invalid DNS server: %s", dns)
		}
	}

	// Everything above confirms the fields parse. This confirms the
	// configuration can work at all (#50).
	return preflightStaticIP(cfg)
}

// isValidNetmask checks if the netmask is valid (CIDR or dotted notation).
func isValidNetmask(netmask string) bool {
	_, ok := parseNetmask(netmask)
	return ok
}

// parseNetmask converts any of the three forms an operator may reasonably type
// into a prefix length. All three are accepted everywhere:
//
//	"24"              a bare prefix
//	"/24"             a prefix with the separator, as it appears in CIDR
//	"255.255.255.0"   dotted decimal
//
// One parser, used by validation and by every platform's apply path, because
// the two disagreeing is how a netmask passes validation and then fails to
// apply. Both halves previously used [fmt.Sscanf] with "%d", which succeeds on
// "255.255.255.0" by reading 255 and stopping at the dot — so dotted masks were
// rejected as "invalid CIDR prefix: 255" despite being the documented form.
func parseNetmask(netmask string) (int, bool) {
	netmask = strings.TrimSpace(netmask)
	if netmask == "" {
		return 0, false
	}

	// strconv.Atoi, not fmt.Sscanf: Atoi requires the whole string to be the
	// number, which is what keeps a dotted mask out of this branch.
	if prefix, err := strconv.Atoi(strings.TrimPrefix(netmask, "/")); err == nil {
		if prefix < 0 || prefix > ipv4BitLength {
			return 0, false
		}
		return prefix, true
	}

	ip := net.ParseIP(netmask)
	if ip == nil {
		return 0, false
	}
	v4 := ip.To4()
	if v4 == nil {
		return 0, false
	}

	// A netmask is a contiguous run of ones. Size reports (0, 0) for a
	// non-contiguous mask such as 255.0.255.0, which is what rejects it.
	ones, bits := net.IPMask(v4).Size()
	if bits != ipv4BitLength {
		return 0, false
	}
	return ones, true
}

// cidrToNetmask converts a CIDR prefix to dotted decimal netmask.
func cidrToNetmask(prefix int) string {
	mask := net.CIDRMask(prefix, ipv4BitLength)
	return fmt.Sprintf("%d.%d.%d.%d", mask[0], mask[1], mask[2], mask[3])
}

// interfaceType names an interface's type. The detection pass decides for any
// interface it scored, because it asks the platform which interfaces are Wi-Fi:
// on macOS the Wi-Fi adapter is en0, which every name pattern reads as Ethernet
// (#3466). Loopbacks, which the pass skips, are typed by flag, and anything
// else it did not score (after a failed pass) by name.
func interfaceType(iface net.Interface, score *detection.InterfaceScore) InterfaceType {
	if iface.Flags&net.FlagLoopback != 0 {
		return InterfaceTypeLoopback
	}
	detected := detection.TypeByName(iface.Name)
	if score != nil {
		detected = score.Type
	}
	switch detected {
	case detection.TypeWifi:
		return InterfaceTypeWiFi
	case detection.TypeEthernet, detection.TypeFiber:
		return InterfaceTypeEthernet
	case detection.TypeVirtual:
		return InterfaceTypeVirtual
	default:
		return InterfaceTypeOther
	}
}
