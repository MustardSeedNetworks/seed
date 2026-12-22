package config

// config_profile.go contains the per-profile JSON export/import contract.
// The ProfileExportFields struct is the single source of truth for which
// fields are user-portable between deployments; global settings (Server,
// Auth, Security, Logging, Database) are deliberately excluded.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
)

// ProfileExportFields defines which Config sections are stored per-profile.
// These are the user-configurable settings that vary between deployment profiles.
// Global settings (Server, Auth, Security, Logging, Database) are NOT included.
type ProfileExportFields struct {
	Thresholds       ThresholdsConfig       `json:"thresholds"`
	HealthChecks     HealthChecksConfig     `json:"healthChecks"`
	Speedtest        SpeedtestConfig        `json:"speedtest"`
	Iperf            IperfConfig            `json:"iperf"`
	FABOptions       FABOptionsConfig       `json:"fabOptions"`
	DisplayOptions   DisplayOptionsConfig   `json:"displayOptions"`
	DNS              DNSConfig              `json:"dns"`
	SNMP             SNMPConfig             `json:"snmp"`
	Alerts           AlertsConfig           `json:"alerts"`
	NetworkDiscovery NetworkDiscoveryConfig `json:"networkDiscovery"`
	Link             LinkConfig             `json:"link"`
	CableTest        CableTestConfig        `json:"cableTest"`
}

// profileExportLocked snapshots the per-profile (mutable-settings) subset.
// The caller must already hold at least c.mu.RLock.
func (c *Config) profileExportLocked() ProfileExportFields {
	return ProfileExportFields{
		Thresholds:       c.Thresholds,
		HealthChecks:     c.HealthChecks,
		Speedtest:        c.Speedtest,
		Iperf:            c.Iperf,
		FABOptions:       c.FABOptions,
		DisplayOptions:   c.DisplayOptions,
		DNS:              c.DNS,
		SNMP:             c.SNMP,
		Alerts:           c.Alerts,
		NetworkDiscovery: c.NetworkDiscovery,
		Link:             c.Link,
		CableTest:        c.CableTest,
	}
}

// ToProfileJSON exports profile-specific settings as JSON.
// Only settings that vary per-profile are included.
// Global settings (Server, Auth, Security) are excluded.
func (c *Config) ToProfileJSON() (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	data, err := json.Marshal(c.profileExportLocked())
	if err != nil {
		return "", fmt.Errorf("marshal profile settings: %w", err)
	}
	return string(data), nil
}

// MergeProfileJSON puts the settings ToProfileJSON exported over a stored
// profile config. A profile also holds what the daemon's config does not, such
// as its interfaces and the settings of the web UI, and keeps it.
func MergeProfileJSON(stored, exported string) (string, error) {
	var settings map[string]json.RawMessage
	if err := json.Unmarshal([]byte(exported), &settings); err != nil {
		return "", fmt.Errorf("read exported settings: %w", err)
	}
	merged := map[string]json.RawMessage{}
	var kept map[string]json.RawMessage
	// A stored config that cannot be read has nothing to keep.
	if json.Unmarshal([]byte(stored), &kept) == nil {
		maps.Copy(merged, kept)
	}
	maps.Copy(merged, settings)
	data, err := json.Marshal(merged)
	if err != nil {
		return "", fmt.Errorf("marshal profile config: %w", err)
	}
	return string(data), nil
}

// SettingsETag returns the optimistic-concurrency version token for the
// file-backed settings resource (ADR re-arch Phase 5): a strong ETag whose body
// is the SHA-256 of the mutable-settings subset (the ProfileExportFields
// ToProfileJSON serializes, plus the device Identity, which the settings
// endpoint writes but no profile carries), quoted per RFC 9110. It is a content-hash, not a
// timestamp — so it is exact (no sub-second window) and is unaffected by writes
// to the excluded GLOBAL config (Server/Auth/Security/Logging/Database).
func (c *Config) SettingsETag() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.SettingsETagLocked()
}

// SettingsETagLocked is SettingsETag for callers that already hold the config
// lock (the getSettings RLock path and the updateSettings write-lock
// compare-and-apply). It performs no locking itself.
func (c *Config) SettingsETagLocked() string {
	// ProfileExportFields contains no map fields, so json.Marshal is
	// deterministic and the hash is a stable token. A marshal error cannot
	// arise from these plain structs; fall back to an empty body defensively.
	data, err := json.Marshal(struct {
		ProfileExportFields

		Identity IdentityConfig `json:"identity"`
	}{c.profileExportLocked(), c.Identity})
	if err != nil {
		return `""`
	}
	sum := sha256.Sum256(data)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

// ApplyProfileJSON applies the settings a profile holds to this config. A
// section the profile lacks keeps its running value: a profile made in the web
// UI holds only its notes until settings are saved with it active.
func (c *Config) ApplyProfileJSON(jsonStr string) error {
	if jsonStr == "" {
		return nil
	}

	var imported struct {
		Thresholds       *ThresholdsConfig       `json:"thresholds"`
		HealthChecks     *HealthChecksConfig     `json:"healthChecks"`
		Speedtest        *SpeedtestConfig        `json:"speedtest"`
		Iperf            *IperfConfig            `json:"iperf"`
		FABOptions       *FABOptionsConfig       `json:"fabOptions"`
		DisplayOptions   *DisplayOptionsConfig   `json:"displayOptions"`
		DNS              *DNSConfig              `json:"dns"`
		SNMP             *SNMPConfig             `json:"snmp"`
		Alerts           *AlertsConfig           `json:"alerts"`
		NetworkDiscovery *NetworkDiscoveryConfig `json:"networkDiscovery"`
		Link             *LinkConfig             `json:"link"`
		CableTest        *CableTestConfig        `json:"cableTest"`
	}
	if err := json.Unmarshal([]byte(jsonStr), &imported); err != nil {
		return fmt.Errorf("unmarshal profile settings: %w", err)
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	assignHeld(&c.Thresholds, imported.Thresholds)
	assignHeld(&c.HealthChecks, imported.HealthChecks)
	assignHeld(&c.Speedtest, imported.Speedtest)
	assignHeld(&c.Iperf, imported.Iperf)
	assignHeld(&c.FABOptions, imported.FABOptions)
	assignHeld(&c.DisplayOptions, imported.DisplayOptions)
	assignHeld(&c.DNS, imported.DNS)
	assignHeld(&c.SNMP, imported.SNMP)
	if imported.Alerts != nil {
		// A document that came from outside holds no secrets, so a receiver
		// that stays the same keeps the one in use.
		c.Alerts = imported.Alerts.WithSecretsOf(c.Alerts)
	}
	assignHeld(&c.NetworkDiscovery, imported.NetworkDiscovery)
	assignHeld(&c.Link, imported.Link)
	assignHeld(&c.CableTest, imported.CableTest)

	return nil
}

func assignHeld[T any](dst, held *T) {
	if held != nil {
		*dst = *held
	}
}
