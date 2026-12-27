// Package polling provides domain types for the SNMP polling subsystem.
// Persistence code lives in internal/database (which depends inward on this
// package); this package imports only the standard library.
package polling

import (
	"errors"
	"time"
)

// ErrTargetNotFound is returned when a polling target lookup misses.
var ErrTargetNotFound = errors.New("polling target not found")

// DefaultCollectorChain is the chain a target gets when it is created without
// one. It matches the polling_targets.collector_chain column default.
func DefaultCollectorChain() []string {
	return []string{"sys_info", "if_table", "lldp", "arp", "fdb"}
}

// Poll outcomes, as polling_targets.last_status records them. A poll is
// partial when some of the target's collectors answered and some failed
// (#4154): the device answered, so it is up and last_success_at advances,
// and last_error names what failed.
const (
	StatusOK      = "ok"
	StatusPartial = "partial"
	StatusError   = "error"
)

// Answered reports whether a poll with this outcome reached the device.
func Answered(status string) bool {
	return status == StatusOK || status == StatusPartial
}

// Target mirrors a polling_targets row. CollectorChain is decoded from
// the JSON column. Last* fields record the most recent poll's outcome
// and feed the operator-facing target status.
type Target struct {
	ID              string   `json:"id"`
	ClientID        string   `json:"clientId"`
	Name            string   `json:"name"`
	IPAddress       string   `json:"ipAddress"`
	SNMPVersion     string   `json:"snmpVersion"`
	CredentialsID   string   `json:"credentialsId,omitempty"`
	PollIntervalSec int      `json:"pollIntervalSeconds"`
	Enabled         bool     `json:"enabled"`
	CollectorChain  []string `json:"collectorChain"`
	Found           bool     `json:"found"`      // a scan added it, so it is polled on Network only
	Network         Network  `json:"network"`    // the zero value until a scan has heard its device
	DeviceMAC       string   `json:"deviceMac"`  // of the device it was found for, "" if not known
	Superseded      bool     `json:"superseded"` // found, but a person added one for the address as well
	// Unmatchable is a found target without a network whose device has no MAC address that
	// Seed knows, so that no scan can tell whether it is the one.
	Unmatchable   bool      `json:"unmatchable"`
	LastPolledAt  time.Time `json:"lastPolledAt,omitzero"`
	LastSuccessAt time.Time `json:"lastSuccessAt,omitzero"`
	LastStatus    string    `json:"lastStatus,omitempty"`
	LastError     string    `json:"lastError,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
}

// Rest is why a target that a scan found is not polled now. It is neither up nor down then.
type Rest string

// The reasons to rest.
const (
	RestNone       Rest = ""
	RestSuperseded Rest = "superseded" // a person added a target for the address
	RestUnheard    Rest = "unheard"    // no scan has heard the device since the update to networks
	RestUnmatched  Rest = "unmatched"  // from before that update, and no scan can tell the device
	RestUndecided  Rest = "undecided"  // it is not known yet which network this is
	RestRouter     Rest = "router"     // the MAC address of the router is not known yet
	RestElsewhere  Rest = "elsewhere"  // it was found on another network
)

// Network is a network as this computer sees it: the range of its interface, and the MAC
// address of the gateway, discovery.NoGateway if there is none.
type Network struct {
	Prefix     string `json:"prefix"`
	GatewayMAC string `json:"gatewayMac"`
}

// ErrCredentialsNotFound is returned when a credentials lookup misses.
var ErrCredentialsNotFound = errors.New("device credentials not found")

// Credentials mirrors a device_credentials row. The secret fields hold
// versioned ciphertext exactly as stored; this package never sees plaintext.
// Decryption happens at poll time in internal/polling/snmp, which owns the
// keyring seam.
// Credential kinds. A credential is exactly one of these; the schema has no
// representation for a row that is both or neither. SSH is the configuration
// backup login (P-D1) and WinRM the Windows inventory login (P-D11): the SNMP
// poller uses neither.
const (
	CredentialKindV2c   = "v2c"
	CredentialKindV3    = "v3"
	CredentialKindSSH   = "ssh"
	CredentialKindWinRM = "winrm"
)

// SNMPv3 security levels, in the spelling RFC 3414 uses. The level and the
// secrets present cannot disagree — the schema rejects the combinations that
// would, which is what makes privacy-without-authentication unrepresentable
// rather than merely discouraged.
const (
	SecurityLevelNoAuthNoPriv = "noAuthNoPriv"
	SecurityLevelAuthNoPriv   = "authNoPriv"
	SecurityLevelAuthPriv     = "authPriv"
)

// Credentials is one credential from the vault. Kind names which of the three
// shapes it is; the fields of the other shapes are empty, and the schema has no
// representation for a row that is more than one or none.
type Credentials struct {
	ID              string `json:"id"`
	ClientID        string `json:"clientId"`
	Name            string `json:"name"`
	Kind            string `json:"kind"`                    // CredentialKind* constants
	SecurityLevel   string `json:"securityLevel,omitempty"` // v3 only; see SecurityLevel* constants
	SNMPCommunityCT string `json:"-"`
	SNMPv3User      string `json:"snmpV3User,omitempty"`
	SNMPv3AuthCT    string `json:"-"`
	SNMPv3PrivCT    string `json:"-"`
	SNMPv3AuthProto string `json:"snmpV3AuthProto,omitempty"`
	SNMPv3PrivProto string `json:"snmpV3PrivProto,omitempty"`
	SSHUser         string `json:"sshUser,omitempty"`
	SSHPasswordCT   string `json:"-"`
	WinRMUser       string `json:"winrmUser,omitempty"`
	WinRMPasswordCT string `json:"-"`
	// NeedsReentry says a stored secret cannot be decrypted. Set on read by the
	// credentials service, never stored.
	NeedsReentry bool      `json:"needsReentry"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}
