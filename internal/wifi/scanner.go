package wifi

import (
	"errors"
	"slices"
	"sort"
	"sync"
	"time"
)

// ScannedNetwork represents a WiFi network discovered during scanning.
type ScannedNetwork struct {
	SSID         string `json:"ssid"`
	BSSID        string `json:"bssid"`
	Signal       int    `json:"signal"` // dBm
	Channel      int    `json:"channel"`
	Frequency    int    `json:"frequency"` // MHz
	Security     string `json:"security"`
	ChannelWidth int    `json:"channelWidth"` // 20, 40, 80, 160, 320 MHz
	NoiseFloor   int    `json:"noiseFloor"`   // dBm (typically -90 to -100); 0 when not measured
	SNR          int    `json:"snr"`          // Signal-to-Noise Ratio (Signal - NoiseFloor)
	HTMode       string `json:"htMode"`       // HT20, HT40, VHT80, HE160, EHT320, etc.
	IsDFS        bool   `json:"isDFS"`        // true if channel is DFS (Dynamic Frequency Selection)
	// LastSeen is zero when the operating system does not say.
	LastSeen time.Time `json:"lastSeen,omitzero"`

	// Decoded from the scan result's information elements. macOS
	// does not hand those out, so there these stay zero.
	Hidden             bool   `json:"hidden"`
	Standard           string `json:"standard,omitempty"`
	CountryCode        string `json:"countryCode,omitempty"`
	PMFRequired        bool   `json:"pmfRequired"`
	WPSEnabled         bool   `json:"wpsEnabled"`
	RRMNeighbor        bool   `json:"rrmNeighbor"`
	BTMSupported       bool   `json:"btmSupported"`
	FTSupported        bool   `json:"ftSupported"`
	HasBSSLoad         bool   `json:"hasBssLoad"`
	ChannelUtil        int    `json:"channelUtil"` // BSS Load figure, 0-255; valid only when HasBSSLoad
	AdvertisedStations int    `json:"advertisedStations"`
}

// Scanner scans for available WiFi networks.
type Scanner struct {
	interfaceName string
	mu            sync.RWMutex
	lastScan      time.Time
	networks      map[string]*ScannedNetwork // key is BSSID
	helper        Helper                     // nil except on macOS
	platform      func(iface string, h Helper) ([]*ScannedNetwork, error)
}

// NewScanner creates a new WiFi scanner.
func NewScanner(interfaceName string) *Scanner {
	return &Scanner{
		interfaceName: interfaceName,
		networks:      make(map[string]*ScannedNetwork),
		platform:      scanPlatform,
	}
}

// SetInterface updates the interface to scan.
func (s *Scanner) SetInterface(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.interfaceName = name
}

// ErrNotScanned comes with the results of earlier scans, by Seed or by others,
// when no new one could be made. Each network's LastSeen says how old it is;
// those last seen longer than maxResultAge ago are left out.
var ErrNotScanned = errors.New("no new Wi-Fi scan could be made")

// maxResultAge is how long a network counts as in range without a new scan.
const maxResultAge = 5 * time.Minute

// Scan performs a WiFi network scan on the scanner's configured interface.
// Returns all networks discovered, sorted by signal strength (strongest first).
func (s *Scanner) Scan() ([]*ScannedNetwork, error) {
	s.mu.Lock()
	iface := s.interfaceName
	s.mu.Unlock()

	return s.ScanInterface(iface)
}

// ScanInterface performs a WiFi network scan on iface, which need not be the
// configured interface, so a caller can scan a second radio. With ErrNotScanned
// it returns networks too.
func (s *Scanner) ScanInterface(iface string) ([]*ScannedNetwork, error) {
	// Perform platform-specific scan
	networks, err := s.platform(iface, s.currentHelper())
	if err != nil && !errors.Is(err, ErrNotScanned) {
		return nil, err
	}

	// Update cached networks
	now := time.Now()
	s.mu.Lock()
	if err == nil {
		s.lastScan = now
	}
	s.networks = make(map[string]*ScannedNetwork)
	networks = slices.DeleteFunc(networks, func(n *ScannedNetwork) bool {
		return err != nil && !n.LastSeen.IsZero() && now.Sub(n.LastSeen) > maxResultAge
	})
	for _, network := range networks {
		s.networks[network.BSSID] = network
	}
	s.mu.Unlock()

	// Sort by signal strength (strongest first)
	sort.Slice(networks, func(i, j int) bool {
		return networks[i].Signal > networks[j].Signal
	})

	return networks, err
}

// GetCachedNetworks returns the networks from the last scan.
func (s *Scanner) GetCachedNetworks() []*ScannedNetwork {
	s.mu.RLock()
	defer s.mu.RUnlock()

	networks := make([]*ScannedNetwork, 0, len(s.networks))
	for _, network := range s.networks {
		networks = append(networks, network)
	}

	// Sort by signal strength
	sort.Slice(networks, func(i, j int) bool {
		return networks[i].Signal > networks[j].Signal
	})

	return networks
}

// GetLastScanTime returns the timestamp of the last scan.
func (s *Scanner) GetLastScanTime() time.Time {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastScan
}
