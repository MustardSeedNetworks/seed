// Package alerts holds the alert domain types — the Alert record, the
// alerting Rule, and their query options — shared by the alert pipeline,
// inbox, and rules subpackages. The types live here (not in internal/database)
// so those subpackages stay persistence-free: the alert/rule repositories in
// internal/database import this package and map SQL rows to these types, so the
// dependency points inward (database -> alerts), never the reverse.
package alerts

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"
)

// ErrRuleNotFound is returned when an alert-rule lookup misses.
var ErrRuleNotFound = errors.New("alert rule not found")

// ErrAnomalyAlertOpen is returned when an alert is created for an anomaly
// instance that already has an open alert. One instance raises one alert.
var ErrAnomalyAlertOpen = errors.New("anomaly instance already has an open alert")

// Alert represents a system alert.
type Alert struct {
	ID       int64   `json:"id"`
	Type     string  `json:"type"`     // e.g., "security", "performance", "connectivity"
	Severity string  `json:"severity"` // "info", "warning", "error", "critical"
	Title    string  `json:"title"`
	Message  string  `json:"message"`
	Source   string  `json:"source,omitempty"` // What generated the alert
	DeviceID *string `json:"deviceId,omitempty"`
	// Rule is the pipeline rule that raised this alert ("bgp.flap",
	// "snmp-interface-down", or an operator rule's name). It is the alert's identity
	// for anything reasoning about *why* it fired: the title is prose meant
	// for a human and changes when the copy is improved.
	Rule string `json:"rule,omitempty"`
	// AnomalyID is the anomaly instance (internal/anomaly RecordID) this
	// alert was raised for, empty for an alert raised by a pipeline rule. It
	// is how the alert is resolved when the instance clears. The alert of a
	// failed scheduled report has a key of its own (ReportScheduleAlertKey).
	AnomalyID string `json:"anomalyId,omitempty"`
	// RootCauseID names an earlier alert that probably caused this one — set
	// by internal/alerts/correlation, nil when nothing explains it.
	RootCauseID *int64 `json:"rootCauseId,omitempty"`
	// Deliveries is what happened when Seed tried to send this alert to each
	// configured receiver (#368 webhook, #2997 email, #3037 syslog and trap): one entry per channel
	// that was offered the alert. No entry for a channel means delivery never
	// applied there — no receiver was configured when the alert was raised —
	// and must never be rendered as a failure.
	Deliveries     []Delivery `json:"deliveries,omitempty"`
	Acknowledged   bool       `json:"acknowledged"`
	AcknowledgedBy *string    `json:"acknowledgedBy,omitempty"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
	Resolved       bool       `json:"resolved"`
	ResolvedAt     *time.Time `json:"resolvedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	Metadata       string     `json:"metadata,omitempty"` // JSON string for extra data

	// EscalationStage is the last stage of the rule's escalation ladder this
	// alert was sent at (P-B2), 0 before the first. EscalatedAt is when.
	EscalationStage int        `json:"escalationStage,omitempty"`
	EscalatedAt     *time.Time `json:"escalatedAt,omitempty"`
}

// Type constants for common alert types.
const (
	TypeSecurity     = "security"
	TypePerformance  = "performance"
	TypeConnectivity = "connectivity"
	TypeSystem       = "system"
	TypeDiscovery    = "discovery"
)

// RuleInterfaceDown is the SNMP anomaly an admin-up, operationally down port
// raises through the anomaly bridge: the bridged alert carries its def id
// as its rule. It is spelled here so the correlation and narrative that read
// it need not import the producer that raises it.
const RuleInterfaceDown = "snmp-interface-down"

// The rule ids of the built-in observation pipeline, spelled once for the
// pipeline that raises them and everything that reasons about them.
const (
	RuleBGPFlap = "bgp.flap"
	// RuleSTPRootChange is a switch electing a different spanning-tree root
	// bridge. Every other topology change is the SNMP anomaly
	// snmp-stp-topology-change, raised through the anomaly bridge.
	RuleSTPRootChange = "stp.root_change"
	// RuleRouteWithdrawn is prefixes leaving a router's table between polls;
	// RuleRouteChange is prefixes that stayed but moved to other next hops.
	RuleRouteWithdrawn = "route.withdrawn"
	RuleRouteChange    = "route.change"
	// RuleIPSLAFailed is a Cisco IP-SLA operation's run failing after one that
	// completed; RuleIPSLAOverThreshold is a completed run over the threshold
	// configured on the device after one within it.
	RuleIPSLAFailed        = "ip_sla.failed"
	RuleIPSLAOverThreshold = "ip_sla.over_threshold"
	// RulePoEPowerLost is a switch port that was delivering PoE and no longer
	// is, with power still enabled on it.
	RulePoEPowerLost = "poe.power_lost"
)

// RuleFlowIndicator is the listener pipeline rule that alerts on a flow to
// or from an address on the operator's threat indicator list.
const RuleFlowIndicator = "flow.indicator"

// RuleVoIPQuality is the listener pipeline rule that alerts on an RTP
// stream window scored at or below the VoIP analyser's alert MOS.
const RuleVoIPQuality = "voip.quality"

// RuleConfigChange is the alert raised when a device's backed-up configuration
// differs from the one stored before it (P-D2).
const RuleConfigChange = "config.change"

// RuleReportScheduleFailed is the alert raised when a scheduled report fails. A
// schedule has one, which the next good run resolves.
const RuleReportScheduleFailed = "report.schedule_failed"

// ReportScheduleEvidence is the Metadata of a RuleReportScheduleFailed alert.
type ReportScheduleEvidence struct {
	ScheduleID string `json:"scheduleId"`
	Name       string `json:"name"`
}

// ReportScheduleAlertKey is the AnomalyID of a schedule's alert.
func ReportScheduleAlertKey(scheduleID string) string { return "report-schedule:" + scheduleID }

// ConfigChangeEvidence is the Metadata of a RuleConfigChange alert: the two
// backups compared and the size of the change. It never carries configuration
// text, which holds the device's secrets and is read through the API.
type ConfigChangeEvidence struct {
	TargetID         string `json:"targetId"`
	BackupID         string `json:"backupId"`
	PreviousBackupID string `json:"previousBackupId"`
	Added            int    `json:"added"`
	Removed          int    `json:"removed"`
}

// The Metadata of an alert raised for an anomaly instance is one flat JSON
// object of strings: the evidence the source measured, keyed as the source
// keys it, plus the instance's subject under these two keys. Flat, so the
// inbox's payload table shows each value as a row. The alert's Rule is the
// anomaly type (its catalog id).
const (
	AnomalySubjectKind = "subjectKind"
	AnomalySubjectID   = "subjectId"
	// AnomalyPreviousSeverity and AnomalySeverityRaisedAt record the last
	// escalation of an open alert: the severity it had before and when it
	// was raised (RFC 3339).
	AnomalyPreviousSeverity = "previousSeverity"
	AnomalySeverityRaisedAt = "severityRaisedAt"
)

// RuleDHCPScopeExhaustion is the alert raised when a DHCP scope nears
// exhaustion or runs out of addresses (P-D5).
const RuleDHCPScopeExhaustion = "dhcp.scope.exhaustion"

// DHCPScopeEvidence is the Metadata of a RuleDHCPScopeExhaustion alert: the
// scope and how much of it was seen in use.
type DHCPScopeEvidence struct {
	Start       string  `json:"start"`
	End         string  `json:"end"`
	Size        uint64  `json:"size"`
	Used        int     `json:"used"`
	UsedPercent float64 `json:"usedPercent"`
	// Exhaustion is "near" or "full".
	Exhaustion string `json:"exhaustion"`
}

// The evidence keys a RuleInterfaceDown alert's Metadata carries beside the
// anomaly's own: the one ifTable row that went down.
const (
	EvidenceIfIndex      = "ifIndex"
	EvidenceIfName       = "ifName"
	EvidenceIfOperStatus = "ifOperStatus"
)

// InterfaceDownEvidence is the row a RuleInterfaceDown alert names.
type InterfaceDownEvidence struct {
	IfIndex uint32
	IfName  string
	// IfOperStatus is the RFC 2863 value the interface is down at.
	IfOperStatus int
}

// ParseInterfaceDownEvidence reads the row out of a RuleInterfaceDown alert's
// Metadata, which the anomaly bridge writes as a JSON object of strings. It
// reports false for any other rule or for evidence it cannot read.
func ParseInterfaceDownEvidence(a *Alert) (InterfaceDownEvidence, bool) {
	if a.Rule != RuleInterfaceDown {
		return InterfaceDownEvidence{}, false
	}
	var meta map[string]string
	if err := json.Unmarshal([]byte(a.Metadata), &meta); err != nil {
		return InterfaceDownEvidence{}, false
	}
	index, indexErr := strconv.ParseUint(meta[EvidenceIfIndex], 10, 32)
	oper, operErr := strconv.Atoi(meta[EvidenceIfOperStatus])
	if indexErr != nil || operErr != nil {
		return InterfaceDownEvidence{}, false
	}
	return InterfaceDownEvidence{IfIndex: uint32(index), IfName: meta[EvidenceIfName], IfOperStatus: oper}, true
}

// BGPPeerEvidence is the Metadata of a RuleBGPFlap alert: the peer that left
// Established and the RFC 4273 bgpPeerState it was in when polled.
type BGPPeerEvidence struct {
	RemoteAddr string `json:"remoteAddr"`
	RemoteAS   uint32 `json:"remoteAs"`
	State      int    `json:"state"`
}

// RouteWithdrawnEvidence is the Metadata of a RuleRouteWithdrawn alert.
// Withdrawn counts every prefix that left the table; Routes lists at most the
// first 50 of them by prefix.
type RouteWithdrawnEvidence struct {
	Withdrawn int               `json:"withdrawn"`
	Routes    []RouteWithdrawal `json:"routes"`
}

// RouteWithdrawal is one prefix that left the table, with the next hops and
// the RFC 2096 ipCidrRouteProto it had before it went.
type RouteWithdrawal struct {
	Prefix   string   `json:"prefix"`
	NextHops []string `json:"nextHops"`
	Proto    int      `json:"proto"`
}

// RouteChangeEvidence is the Metadata of a RuleRouteChange alert. Changed
// counts every prefix whose next hops differ; Routes lists at most the first
// 50 of them by prefix.
type RouteChangeEvidence struct {
	Changed int                  `json:"changed"`
	Routes  []RouteNextHopChange `json:"routes"`
}

// RouteNextHopChange is one prefix whose next hops differ between polls.
type RouteNextHopChange struct {
	Prefix string   `json:"prefix"`
	From   []string `json:"from"`
	To     []string `json:"to"`
}

// IPSLAEvidence is the Metadata of a RuleIPSLAFailed or RuleIPSLAOverThreshold
// alert: the operation and the run that raised it. Sense is the
// CISCO-RTTMON-MIB rttMonLatestRttOperSense; RTTMs is meaningful only for a
// completed run, and ThresholdMs is the device's rttMonCtrlAdminThreshold.
type IPSLAEvidence struct {
	Index       int    `json:"index"`
	Tag         string `json:"tag,omitempty"`
	Target      string `json:"target,omitempty"`
	Sense       int    `json:"sense"`
	RTTMs       uint32 `json:"rttMs"`
	ThresholdMs int    `json:"thresholdMs"`
}

// PoEPowerLostEvidence is the Metadata of a RulePoEPowerLost alert: the PSE
// port, numbered as POWER-ETHERNET-MIB numbers it (group and port, which RFC
// 3621 does not tie to an ifIndex), and the pethPsePortDetectionStatus it
// left deliveringPower(3) for.
type PoEPowerLostEvidence struct {
	Group           int `json:"group"`
	Port            int `json:"port"`
	DetectionStatus int `json:"detectionStatus"`
}

// STPRootChangeEvidence is the Metadata of a RuleSTPRootChange alert. Bridges
// are rendered priority/MAC.
type STPRootChangeEvidence struct {
	PreviousRoot string `json:"previousRoot"`
	Root         string `json:"root"`
	// RootPort is the bridge port toward the new root, 0 when this switch
	// became the root.
	RootPort int `json:"rootPort"`
}

// Channel names an outbound transport. Each one records its own outcome on
// the alert, so a working webhook cannot hide a mail relay that refuses every
// message.
type Channel string

// The outbound channels.
const (
	ChannelWebhook Channel = "webhook"
	ChannelEmail   Channel = "email"
	ChannelSyslog  Channel = "syslog"
	ChannelTrap    Channel = "trap"
)

// Delivery is one channel's outcome for one alert.
type Delivery struct {
	Channel Channel `json:"channel"`
	// Status is one of the Delivery* constants.
	Status string `json:"status"`
	// AttemptedAt is when the last attempt finished, nil while the alert is
	// still queued.
	AttemptedAt *time.Time `json:"attemptedAt,omitempty"`
	// Error is the last attempt's error text, so an operator can tell a
	// refused connection from a rejected login without reading the daemon log.
	Error string `json:"error,omitempty"`
}

// Delivery states for Delivery.Status. There is no "not applicable" state:
// an alert nobody tried to send on a channel has no Delivery for it, because
// most installs configure no receiver at all.
const (
	// DeliveryPending means the alert is queued for the receiver and no
	// attempt has finished yet.
	DeliveryPending = "pending"
	// DeliveryDelivered means the receiver accepted it.
	DeliveryDelivered = "delivered"
	// DeliveryFailed means every bounded attempt failed; the alert is in the
	// inbox and the receiver never got it.
	DeliveryFailed = "failed"
	// DeliveryDropped means the delivery queue was full, so the alert was
	// never offered to the receiver. Distinct from failed because the cause
	// is Seed's own backpressure, not the receiver.
	DeliveryDropped = "dropped"
)

// Severity constants.
const (
	SeverityInfo     = "info"
	SeverityWarning  = "warning"
	SeverityError    = "error"
	SeverityCritical = "critical"
)

// Rule is one alerting rule: a match predicate over inbound events plus the
// alert to raise when it fires.
type Rule struct {
	ID                   int64
	Name                 string
	Enabled              bool
	MatchKind            string
	MatchSeverity        string
	MatchPayloadContains string
	AlertType            string
	AlertSeverity        string
	AlertTitle           string
	AlertMessage         string
	WindowSeconds        int
	ThresholdCount       int
	// GroupID names a device group (P-D10); the rule then matches only events
	// from the group's members. Empty matches every source.
	GroupID   string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ListOptions narrows an alert list query — empty values disable that filter.
type ListOptions struct {
	Type               string
	Severity           string
	DeviceID           string
	UnacknowledgedOnly bool
	UnresolvedOnly     bool
	Since              time.Time
	Limit              int
	Offset             int
}
