package config

// config_types_security.go contains the authentication, SSO, CORS / origin,
// DHCP-rogue, vulnerability-scan, and SNMP configuration types.

import "time"

// AuthConfig contains authentication settings.
type AuthConfig struct {
	DefaultUsername     string    `json:"default_username"`
	DefaultPasswordHash string    `json:"default_password_hash"`
	SSO                 SSOConfig `json:"sso,omitzero"`
}

// SSOConfig lists the OpenID Connect identity providers operators can sign
// in through. SSO is a Pro feature (msn-owner-decisions §33).
type SSOConfig struct {
	Providers []SSOProviderConfig `json:"providers"`
}

// SSOProviderConfig is one OpenID Connect identity provider.
//
// Admission is decided by RoleMap: a first sign-in creates an account only
// when one of the user's groups maps to a role, and a sign-in with no match
// is refused. An administrator can instead link an identity to an existing
// local account, which keeps that account's own role.
type SSOProviderConfig struct {
	Enabled bool `json:"enabled"`
	// ID names the provider in the sign-in URL and on the user record:
	// lowercase letters, digits and hyphens.
	ID          string `json:"id"`
	DisplayName string `json:"display_name"`
	// Issuer is the exact https issuer URL; discovery is fetched from it on
	// the first sign-in, never at startup.
	Issuer   string `json:"issuer"`
	ClientID string `json:"client_id"`
	// ClientSecret is keyring ciphertext (ADR-0015, the `enc:` prefix). It is
	// never served back: the settings read model reports only whether one is set.
	ClientSecret string `json:"client_secret"`
	// RedirectURL is this installation's callback, registered with the
	// identity provider: https://<host>/api/v1/sso/callback.
	RedirectURL string   `json:"redirect_url"`
	Scopes      []string `json:"scopes,omitempty"`
	// GroupsClaim is the ID-token claim holding the user's groups; empty
	// means "groups".
	GroupsClaim string           `json:"groups_claim,omitempty"`
	RoleMap     []SSORoleMapping `json:"role_map,omitempty"`
}

// SSORoleMapping grants Role to members of Group. When several groups match,
// the highest role wins.
type SSORoleMapping struct {
	Group string `json:"group"`
	Role  string `json:"role"`
}

// SecurityConfig contains security settings for CORS and WebSocket origins.
type SecurityConfig struct {
	// AllowedOrigins lists the other pages (exactly "scheme://host[:port]",
	// lower case) that may call the API with the operator's credentials. The
	// UI served by the daemon itself is same-origin and needs no entry. Empty
	// admits no other page, private-network and loopback ones included. "*"
	// and "null" are refused.
	// Examples: ["http://localhost:3000", "https://seed.example.com"]
	AllowedOrigins []string `json:"allowed_origins"`

	// VulnerabilityScanning configures CVE vulnerability scanning for discovered devices.
	VulnerabilityScanning VulnerabilityScanConfig `json:"vulnerability_scanning"`

	// GuestNetworkAudit configures the on-demand guest-network isolation test (#397).
	GuestNetworkAudit GuestNetworkAuditConfig `json:"guest_network_audit"`
}

// GuestNetworkAuditConfig stores the list of sensitive internal targets that
// MUST NOT be reachable from a guest network, plus optional audit-run settings.
// The audit is run on demand from the UI: the technician connects the appliance
// to the guest network and triggers the test, which probes the configured
// targets and raises an alert if any are reachable (#397).
type GuestNetworkAuditConfig struct {
	// Enabled gates whether the audit endpoint accepts run requests.
	Enabled bool `json:"enabled"`

	// Targets is the list of sensitive internal hosts (EMR, PACS, etc.).
	Targets []GuestAuditTarget `json:"targets,omitempty"`

	// Ports overrides the default port list probed against each target.
	// Empty means use the package default (HTTP/HTTPS/SSH/RDP/SMB/etc).
	Ports []int `json:"ports,omitempty"`
}

// GuestAuditTarget identifies a single sensitive internal host.
type GuestAuditTarget struct {
	IP    string `json:"ip"`              // IPv4 address; validated server-side
	Label string `json:"label,omitempty"` // Friendly name (e.g. "EMR primary")
}

// DHCPConfig contains DHCP monitoring and security settings.
type DHCPConfig struct {
	// RogueDetection configures rogue DHCP server detection.
	RogueDetection RogueDetectionConfig `json:"rogue_detection"`
}

// RogueDetectionConfig contains settings for rogue DHCP server detection.
type RogueDetectionConfig struct {
	Enabled          bool              `json:"enabled"`
	KnownServers     []KnownDHCPServer `json:"known,omitempty"`
	AlertOnDetection bool              `json:"alert_on_detection"`
}

// KnownDHCPServer is a DHCP server the operator vouches for. With no hardware
// address, only the address is compared.
type KnownDHCPServer struct {
	Address           string   `json:"address"`
	HardwareAddresses []string `json:"hardware_addresses"`
}

// VulnerabilityScanConfig contains settings for CVE vulnerability scanning.
type VulnerabilityScanConfig struct {
	Enabled           bool   `json:"enabled"`
	CVEDatabase       string `json:"cve_database"`       // "nvd" or "local"
	NVDAPIKey         string `json:"nvd_api_key"`        // Optional NVD API key
	UpdateInterval    int    `json:"update_interval"`    // Seconds between updates
	SeverityThreshold string `json:"severity_threshold"` // "low", "medium", "high", "critical"
	MaxConcurrent     int    `json:"max_concurrent"`     // Max concurrent vulnerability checks
	AutoScan          bool   `json:"auto_scan"`          // Auto-scan after device discovery
}

// SNMPConfig contains the SNMP transport settings for device interrogation.
//
// It deliberately carries no credentials. Community strings and v3 passwords
// live in the encrypted device-credential vault and are resolved into an
// snmp.Session at use time (#1799); a credential written here would be
// plaintext at rest and readable through the settings API.
type SNMPConfig struct {
	// Timeout for SNMP queries.
	Timeout time.Duration `json:"timeout"`

	// Retries for failed SNMP queries.
	Retries int `json:"retries"`

	// Port for SNMP queries (default 161).
	Port int `json:"port"`

	// MaxRepetitions controls how many OID values are returned per GetBulk request.
	// Lower values reduce memory usage and network load on slow devices.
	// Default: 10. Range: 1-50.
	MaxRepetitions uint32 `json:"max_repetitions"`
}
