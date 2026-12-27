// Package autotest runs the port checks a technician makes on arrival — link,
// the Wi-Fi link on a wireless interface, cable, DHCP, DNS, gateway, VLAN and
// internet reachability — as one action with one verdict. Every check already
// exists on its own; this package only sequences them and grades the set.
//
// A stage that fails never stops the run. A port with no link fails DHCP,
// DNS, the gateway and the internet too, and the operator is better served by
// seeing each of those answers than by a run that stopped at the first one.
package autotest

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Outcome grades one stage, and the run as a whole.
type Outcome string

// Stage outcomes. Skipped means the stage had nothing to answer here (no TDR
// support, nothing to compare against); it never grades the run. Unknown means
// the check itself errored or ran out of time, so the port was not judged:
// reading that as fail would blame a working port, and as pass would clear a
// broken one.
const (
	OutcomePass    Outcome = "pass"
	OutcomeWarn    Outcome = "warn"
	OutcomeFail    Outcome = "fail"
	OutcomeUnknown Outcome = "unknown"
	OutcomeSkipped Outcome = "skipped"
)

// StageName identifies a stage on the wire.
type StageName string

// The stages, in the order a run performs them.
const (
	StageLink     StageName = "link"
	StageWiFi     StageName = "wifi"
	StageCable    StageName = "cable"
	StageDHCP     StageName = "dhcp"
	StageDNS      StageName = "dns"
	StageGateway  StageName = "gateway"
	StageVLAN     StageName = "vlan"
	StageInternet StageName = "internet"
)

// Reason says why a stage got its outcome. It is a code rather than a
// sentence so the UI can word it in the operator's language.
type Reason string

// Stage reasons.
const (
	ReasonOK              Reason = "ok"
	ReasonNoCarrier       Reason = "noCarrier"
	ReasonHalfDuplex      Reason = "halfDuplex"
	ReasonLinkUp          Reason = "linkUp"
	ReasonUnsupported     Reason = "unsupported"
	ReasonCableFault      Reason = "cableFault"
	ReasonIncompleteLease Reason = "incompleteLease"
	ReasonNoAddress       Reason = "noAddress"
	ReasonLeaseExpired    Reason = "leaseExpired"
	ReasonNoLeaseFound    Reason = "noLeaseFound"
	ReasonSlow            Reason = "slow"
	ReasonNoResolvers     Reason = "noResolvers"
	ReasonNoAnswer        Reason = "noAnswer"
	ReasonLossy           Reason = "lossy"
	ReasonNoGateway       Reason = "noGateway"
	ReasonUnreachable     Reason = "unreachable"
	ReasonNotAdvertised   Reason = "notAdvertised"
	ReasonVLANMismatch    Reason = "vlanMismatch"
	ReasonPartial         Reason = "partial"
	ReasonNoTargets       Reason = "noTargets"
	ReasonCancelled       Reason = "cancelled"
	ReasonTimeout         Reason = "timeout"
	ReasonError           Reason = "error"
	ReasonWired           Reason = "wired"
	ReasonNotAssociated   Reason = "notAssociated"
	ReasonWithheld        Reason = "withheld"
	ReasonSignalUnknown   Reason = "signalUnknown"
	ReasonWeakSignal      Reason = "weakSignal"
	ReasonLowSNR          Reason = "lowSnr"
	ReasonSlowerBand      Reason = "slowerBand"
	ReasonStrongerBSS     Reason = "strongerBss"
)

// stageTimeout bounds one stage, so a check that hangs costs the run that
// stage and not the stages after it.
const stageTimeout = 30 * time.Second

// Spec is what a run is asked to check.
type Spec struct {
	// ExpectedVLAN is the native VLAN the port should be on. Zero means no
	// expectation: the VLAN stage then reports what the switch advertised.
	ExpectedVLAN int `json:"expectedVlan,omitempty" jsonschema:"minimum=0,maximum=4094"`
	// JackLabel and AssetTag tie the run to the physical port it tested: the
	// label on the wall jack and the asset tag of the device or patch panel.
	// Both are optional and are carried into the record and its exports.
	JackLabel string `json:"jackLabel,omitempty" jsonschema:"maxLength=64"`
	AssetTag  string `json:"assetTag,omitempty"  jsonschema:"maxLength=64"`
}

// maxLabelLen bounds a label in characters: enough for a building, floor,
// room and port, short enough to print on one line of the PDF.
const maxLabelLen = 64

// Validate checks the labels; the VLAN range is the job's schema.
func (s Spec) Validate() error {
	return errors.Join(validLabel("jackLabel", s.JackLabel), validLabel("assetTag", s.AssetTag))
}

func validLabel(field, v string) error {
	if !utf8.ValidString(v) || utf8.RuneCountInString(v) > maxLabelLen {
		return fmt.Errorf("%s must be at most %d characters of UTF-8", field, maxLabelLen)
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return fmt.Errorf("%s must not contain control characters", field)
		}
	}
	return nil
}

// Reading is one labelled reading behind a stage's outcome, such as the
// negotiated speed or the gateway's address.
type Reading struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// StageReport is one stage's answer.
type StageReport struct {
	Stage   StageName `json:"stage"   jsonschema:"enum=link,enum=wifi,enum=cable,enum=dhcp,enum=dns,enum=gateway,enum=vlan,enum=internet"`
	Outcome Outcome   `json:"outcome" jsonschema:"enum=pass,enum=warn,enum=fail,enum=unknown,enum=skipped"`
	Reason  Reason    `json:"reason"  jsonschema:"enum=ok,enum=noCarrier,enum=halfDuplex,enum=linkUp,enum=unsupported,enum=cableFault,enum=incompleteLease,enum=noAddress,enum=leaseExpired,enum=noLeaseFound,enum=slow,enum=noResolvers,enum=noAnswer,enum=lossy,enum=noGateway,enum=unreachable,enum=notAdvertised,enum=vlanMismatch,enum=partial,enum=noTargets,enum=cancelled,enum=timeout,enum=error,enum=wired,enum=notAssociated,enum=withheld,enum=signalUnknown,enum=weakSignal,enum=lowSnr,enum=slowerBand,enum=strongerBss"`
	// Message is the underlying check's own error text, when it gave one.
	Message string `json:"message,omitempty"`
	// Cause is what the message says, for the errors that have a code.
	Cause      Cause     `json:"cause,omitempty"    jsonschema:"enum=timeout,enum=notPermitted,enum=nameNotFound,enum=noLease,enum=interfaceMissing,enum=addressInvalid,enum=locationServices,enum=windowsLocation,enum=wifiServiceOff,enum=wifiNoAdapter,enum=wifiFailed"`
	Readings   []Reading `json:"readings,omitempty"`
	DurationMs int64     `json:"durationMs"`
}

// Report is a whole run: the verdict and every stage behind it.
type Report struct {
	// ID names the record: it is kept by every export and by a re-import.
	ID        string `json:"id"                  jsonschema:"format=uuid"`
	Interface string `json:"interface"`
	JackLabel string `json:"jackLabel,omitempty"`
	AssetTag  string `json:"assetTag,omitempty"`
	// Verdict is the worst stage outcome, fail > warn > unknown > pass. A run
	// in which no stage answered is unknown.
	Verdict Outcome `json:"verdict" jsonschema:"enum=pass,enum=warn,enum=fail,enum=unknown"`
	// PreviousID names the run this one re-tests: the newest earlier record
	// of the same jack label and asset tag when the run was made. It is set
	// only on a labelled run, and the exports compare each stage with it.
	PreviousID string        `json:"previousId,omitempty" jsonschema:"format=uuid"`
	StartedAt  time.Time     `json:"startedAt"`
	DurationMs int64         `json:"durationMs"`
	Stages     []StageReport `json:"stages"`
}

// Stage is one check. Run returns its outcome; it is given a context bounded
// by stageTimeout.
type Stage struct {
	Name StageName
	Run  func(ctx context.Context, iface string, req Spec) StageReport
}

// Run performs every stage in order on iface and grades the set. Progress is
// reported after each stage. Once ctx is cancelled the remaining stages are
// recorded as skipped rather than run.
func Run(ctx context.Context, iface string, req Spec, stages []Stage, report func(float64)) *Report {
	return run(ctx, iface, req, stages, report, stageTimeout)
}

func run(
	ctx context.Context,
	iface string,
	req Spec,
	stages []Stage,
	report func(float64),
	timeout time.Duration,
) *Report {
	start := time.Now()
	res := &Report{
		ID:        uuid.NewString(),
		Interface: iface,
		JackLabel: req.JackLabel,
		AssetTag:  req.AssetTag,
		StartedAt: start.UTC(),
		Stages:    make([]StageReport, 0, len(stages)),
	}
	for i, st := range stages {
		res.Stages = append(res.Stages, runStage(ctx, iface, req, st, timeout))
		report(float64(i+1) / float64(len(stages)))
	}
	res.DurationMs = time.Since(start).Milliseconds()
	res.Verdict = verdict(res.Stages)
	return res
}

func runStage(ctx context.Context, iface string, req Spec, st Stage, timeout time.Duration) StageReport {
	if ctx.Err() != nil {
		return StageReport{Stage: st.Name, Outcome: OutcomeSkipped, Reason: ReasonCancelled}
	}
	stageCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	start := time.Now()
	r := st.Run(stageCtx, iface, req)
	// A stage that ran out its own time never answered, whatever it made of
	// the error; a cancelled run is the caller's doing, not the stage's.
	if errors.Is(stageCtx.Err(), context.DeadlineExceeded) && ctx.Err() == nil &&
		r.Outcome != OutcomePass && r.Outcome != OutcomeSkipped {
		r.Outcome, r.Reason = OutcomeUnknown, ReasonTimeout
	}
	r.Stage = st.Name
	r.DurationMs = time.Since(start).Milliseconds()
	return r
}

// verdict grades the run by its worst stage, fail > warn > unknown > pass.
// Skipped stages do not grade it; a run in which every stage was skipped
// answered nothing and is unknown.
func verdict(stages []StageReport) Outcome {
	for _, o := range []Outcome{OutcomeFail, OutcomeWarn, OutcomeUnknown, OutcomePass} {
		if slices.ContainsFunc(stages, func(s StageReport) bool { return s.Outcome == o }) {
			return o
		}
	}
	return OutcomeUnknown
}
