package wifi

import (
	"strings"
	"sync"
)

// Info contains wireless network information.
type Info struct {
	SSID      string `json:"ssid"`
	BSSID     string `json:"bssid"`
	Signal    int    `json:"signal"` // dBm
	Channel   int    `json:"channel"`
	Frequency int    `json:"frequency"` // MHz
	Security  string `json:"security"`

	// Readings of the associated link. Each is nil where the platform does
	// not report it, which a grader must not read as a zero reading.
	NoiseDBm        *int     `json:"noiseDbm,omitempty"`
	ChannelWidthMHz *int     `json:"channelWidthMhz,omitempty"`
	TxRateMbps      *float64 `json:"txRateMbps,omitempty"`
	RxRateMbps      *float64 `json:"rxRateMbps,omitempty"`

	// Transmit counters since association, from Linux only. They are
	// cumulative, so a retry share needs two reads: see [TxRetryShare].
	TxPackets *uint64 `json:"txPackets,omitempty"`
	TxRetries *uint64 `json:"txRetries,omitempty"`
	TxFailed  *uint64 `json:"txFailed,omitempty"`
}

// SNR returns the link's signal-to-noise ratio in dB, and false when the
// platform reported no noise floor.
func (i *Info) SNR() (int, bool) {
	if i.NoiseDBm == nil {
		return 0, false
	}
	return i.Signal - *i.NoiseDBm, true
}

// Band names the link's band (Band24GHz, Band5GHz or Band6GHz), or returns
// the empty string when the frequency is unknown.
func (i *Info) Band() string {
	return getBand(i.Frequency)
}

// TxRetryShare is the fraction of transmit attempts between two reads of
// the same association that were retries. It returns false when either read
// lacks the counters, when the reads name different BSSIDs, when nothing was
// sent, or when a counter went backwards, which means the driver reset it.
func TxRetryShare(before, after *Info) (float64, bool) {
	if before == nil || after == nil || before.BSSID != after.BSSID ||
		before.TxPackets == nil || after.TxPackets == nil ||
		before.TxRetries == nil || after.TxRetries == nil {
		return 0, false
	}
	if *after.TxPackets <= *before.TxPackets || *after.TxRetries < *before.TxRetries {
		return 0, false
	}
	sent := *after.TxPackets - *before.TxPackets
	retried := *after.TxRetries - *before.TxRetries
	return float64(retried) / float64(sent+retried), true
}

// Manager handles wireless network information retrieval.
type Manager struct {
	interfaceName string
	mu            sync.RWMutex
	helper        Helper // nil except on macOS
}

// NewManager creates a new Wi-Fi manager.
func NewManager(interfaceName string) *Manager {
	return &Manager{
		interfaceName: interfaceName,
	}
}

// SetInterface updates the interface to monitor.
func (m *Manager) SetInterface(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.interfaceName = name
}

// IsWireless checks if the current interface is wireless.
func (m *Manager) IsWireless() bool {
	m.mu.RLock()
	iface := m.interfaceName
	m.mu.RUnlock()

	return IsWirelessInterface(iface)
}

// IsWirelessInterface asks the platform whether name is a Wi-Fi radio. Unlike
// the interface listing's name-prefix guess, it is right for macOS's en0.
func IsWirelessInterface(name string) bool {
	return isWirelessPlatform(name)
}

// GetInfo returns current wireless network information.
func (m *Manager) GetInfo() *Info {
	m.mu.RLock()
	iface := m.interfaceName
	m.mu.RUnlock()

	return getInfoPlatform(iface, m.currentHelper())
}

// mapSecurityType maps security protocol to display string.
func mapSecurityType(secType string) string {
	secType = strings.ToUpper(secType)
	switch {
	case strings.Contains(secType, "SAE"):
		return "WPA3"
	case strings.Contains(secType, "WPA3"):
		return "WPA3"
	case strings.Contains(secType, "WPA2"):
		return "WPA2"
	case strings.Contains(secType, "WPA"):
		return "WPA"
	case strings.Contains(secType, "WEP"):
		return "WEP"
	case strings.Contains(secType, "OPEN"):
		return "Open"
	case strings.Contains(secType, "NONE"):
		return "Open"
	default:
		return secType
	}
}

// ConnectionResult represents the result of a WiFi connection attempt.
type ConnectionResult struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	SSID    string `json:"ssid,omitempty"`
}

// SavedNetwork represents a saved/known WiFi network.
type SavedNetwork struct {
	SSID     string `json:"ssid"`
	UUID     string `json:"uuid,omitempty"`
	Type     string `json:"type,omitempty"`     // e.g., "wifi"
	Device   string `json:"device,omitempty"`   // e.g., "wls34u2"
	Security string `json:"security,omitempty"` // e.g., "WPA2"
}

// Connect attempts to connect to a WiFi network.
// If password is empty, it tries to use a saved connection.
func (m *Manager) Connect(ssid, password string) (*ConnectionResult, error) {
	m.mu.RLock()
	iface := m.interfaceName
	m.mu.RUnlock()

	return connectPlatform(iface, ssid, password)
}

// Disconnect disconnects from the current WiFi network.
func (m *Manager) Disconnect() (*ConnectionResult, error) {
	m.mu.RLock()
	iface := m.interfaceName
	m.mu.RUnlock()

	return disconnectPlatform(iface)
}

// GetSavedNetworks returns a list of saved/known WiFi networks.
func (m *Manager) GetSavedNetworks() ([]SavedNetwork, error) {
	return getSavedNetworksPlatform(m.currentHelper())
}

// ForgetNetwork removes a saved WiFi network.
func (m *Manager) ForgetNetwork(ssid string) error {
	return forgetNetworkPlatform(ssid)
}
