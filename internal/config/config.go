// Package config loads, validates, and persists seed's on-disk configuration.
// It applies defaults, rejects settings that would start an insecure listener
// (default credentials, disabled TLS), and guards concurrent access to the
// in-memory Config via Lock/RLock so API handlers never race on updates.
package config

// config.go holds the top-level Config struct, its mutex helpers, and the
// Clone / CopyFieldsFrom routines that callers use to safely snapshot or
// update config under lock. The constants, types, defaults, load/save,
// validation, profile import/export, and active-interface helpers all live
// in sibling config_*.go files.

import (
	"errors"
	"reflect"
	"strings"
	"sync"
)

// ErrInsecureCredentials is returned when default credentials are detected.
var ErrInsecureCredentials = errors.New("insecure default credentials detected")

// Config represents the application configuration.
// All API handlers must use Lock/Unlock for writes or RLock/RUnlock for reads
// to prevent concurrent config update race conditions.
type Config struct {
	mu               sync.RWMutex           `json:"-"`       // Protects access
	saving           sync.Mutex             `json:"-"`       // Held while the settings file is replaced
	Version          int                    `json:"version"` // Schema version
	Server           ServerConfig           `json:"server"`
	Interface        InterfaceConfig        `json:"interface"`
	VLAN             VLANConfig             `json:"vlan"`
	Discovery        DiscoveryConfig        `json:"discovery"`
	NetworkDiscovery NetworkDiscoveryConfig `json:"networkDiscovery"`
	DNS              DNSConfig              `json:"dns"`
	HealthChecks     HealthChecksConfig     `json:"healthChecks"`
	Speedtest        SpeedtestConfig        `json:"speedtest"`
	Iperf            IperfConfig            `json:"iperf"`
	Thresholds       ThresholdsConfig       `json:"thresholds"`
	Auth             AuthConfig             `json:"auth"`
	Security         SecurityConfig         `json:"security"`
	DHCP             DHCPConfig             `json:"dhcp"`
	SNMP             SNMPConfig             `json:"snmp"`
	Alerts           AlertsConfig           `json:"alerts"`
	FABOptions       FABOptionsConfig       `json:"fabOptions"`
	DisplayOptions   DisplayOptionsConfig   `json:"displayOptions"`
	Identity         IdentityConfig         `json:"identity"`
	Logging          LoggingConfig          `json:"logging"`
	Database         DatabaseConfig         `json:"database"`
	// Profile-specific settings (not in YAML config, only stored per-profile)
	CableTest CableTestConfig `json:"cableTest,omitzero"`
	// Lifecycle is absent until the operator answers the EoX feed question.
	Lifecycle LifecycleConfig `json:"lifecycle,omitzero"`
	// Integrations is absent until the operator answers a vendor API question.
	Integrations IntegrationsConfig `json:"integrations,omitzero"`

	// credentialKeyring holds the DEK used for SNMP-credential encryption
	// (ADR-0015). It is never serialised; it is
	// initialised via InitCredentialKeyring and shared across Clone.
	credentialKeyring *Keyring `json:"-"`
	// environment is nil unless environment variables set part of Server.
	environment *environment
}

// Lock acquires a write lock on the config.
// Must be called before modifying config and followed by Unlock.
func (c *Config) Lock() {
	c.mu.Lock()
}

// Unlock releases the write lock on the config.
func (c *Config) Unlock() {
	c.mu.Unlock()
}

// RLock acquires a read lock on the config.
// Must be called before reading config and followed by RUnlock.
func (c *Config) RLock() {
	c.mu.RLock()
}

// RUnlock releases the read lock on the config.
func (c *Config) RUnlock() {
	c.mu.RUnlock()
}

// Clone creates a deep copy of the config.
// This is used to safely copy config values when holding a lock,
// preventing race conditions where new fields might be added but not copied.
// The mutex is NOT copied - the clone gets a fresh mutex.
func (c *Config) Clone() *Config {
	return c.cloneFields()
}

// cloneFields creates a Config with all fields copied from the receiver (fixes #691).
// The mutex is NOT copied - returns a new Config with a fresh mutex. A struct
// literal does not make the compiler reject an omitted field, so
// TestCopyCarriesEveryField reflects over Config and fails on one (#2928).
// Fixes #958: Deep copy slices to prevent shared references.
func (c *Config) cloneFields() *Config {
	clone := &Config{
		Version:          c.Version,
		Server:           c.Server,
		Interface:        c.Interface,
		VLAN:             c.VLAN,
		Discovery:        c.Discovery,
		NetworkDiscovery: c.NetworkDiscovery,
		DNS:              c.DNS,
		HealthChecks:     c.HealthChecks,
		Speedtest:        c.Speedtest,
		Iperf:            c.Iperf,
		Thresholds:       c.Thresholds,
		Auth:             c.Auth,
		Security:         c.Security,
		DHCP:             c.DHCP,
		SNMP:             c.SNMP,
		Alerts:           c.Alerts,
		FABOptions:       c.FABOptions,
		DisplayOptions:   c.DisplayOptions,
		Identity:         c.Identity,
		Logging:          c.Logging,
		Database:         c.Database,
		CableTest:        c.CableTest,
		Lifecycle:        c.Lifecycle,
		Integrations:     c.Integrations,
		// The keyring is immutable after init and safe to share across clones.
		credentialKeyring: c.credentialKeyring,
		environment:       c.environment,
	}

	// Deep copy slices to prevent shared references (fixes #958)
	if len(c.Security.AllowedOrigins) > 0 {
		clone.Security.AllowedOrigins = make([]string, len(c.Security.AllowedOrigins))
		copy(clone.Security.AllowedOrigins, c.Security.AllowedOrigins)
	}

	return clone
}

// ChangedSections names the top-level sections, by their JSON name, whose
// values differ between c and other. The caller holds both locks or owns both.
func (c *Config) ChangedSections(other *Config) []string {
	a, b := reflect.ValueOf(c).Elem(), reflect.ValueOf(other).Elem()
	var changed []string
	for i := range a.NumField() {
		field := a.Type().Field(i)
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if !field.IsExported() || name == "-" {
			continue
		}
		if !reflect.DeepEqual(a.Field(i).Interface(), b.Field(i).Interface()) {
			changed = append(changed, name)
		}
	}
	return changed
}

// CopyFieldsFrom copies all fields from src to the receiver (fixes #691), through
// cloneFields so slices are not shared. TestCopyCarriesEveryField guards against
// an omitted field (#2928). The mutex is NOT copied, nor is the credential
// keyring: it belongs to the running install, and a config just read from disk
// has none (#4384). The receiver must be locked before calling this method.
func (c *Config) CopyFieldsFrom(src *Config) {
	temp := src.cloneFields()
	// Copy each field individually to avoid copying the mutex
	c.Version = temp.Version
	c.Server, c.environment = temp.Server, temp.environment
	c.Interface = temp.Interface
	c.VLAN = temp.VLAN
	c.Discovery = temp.Discovery
	c.NetworkDiscovery = temp.NetworkDiscovery
	c.DNS = temp.DNS
	c.HealthChecks = temp.HealthChecks
	c.Speedtest = temp.Speedtest
	c.Iperf = temp.Iperf
	c.Thresholds = temp.Thresholds
	c.Auth = temp.Auth
	c.Security = temp.Security
	c.DHCP = temp.DHCP
	c.SNMP = temp.SNMP
	c.Alerts = temp.Alerts
	c.FABOptions = temp.FABOptions
	c.DisplayOptions = temp.DisplayOptions
	c.Identity = temp.Identity
	c.Logging = temp.Logging
	c.Database = temp.Database
	c.CableTest = temp.CableTest
	c.Lifecycle = temp.Lifecycle
	c.Integrations = temp.Integrations
}
