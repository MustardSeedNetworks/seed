package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

func (p *ObservationPipeline) scanKind(
	ctx context.Context, kind string, since time.Time,
) (int, time.Time, error) {
	observations, err := p.obs.List(ctx, observation.ListOptions{
		Kind: kind, Since: since, Limit: defaultBatch,
	})
	if err != nil {
		return 0, time.Time{}, err
	}
	var maxAt time.Time
	count := 0
	// List returns newest first; transitions are only meaningful oldest first.
	for _, obs := range slices.Backward(observations) {
		if obs.ObservedAt.After(maxAt) {
			maxAt = obs.ObservedAt
		}
		switch kind {
		case "if_table":
			count += p.evaluateIfTable(ctx, obs)
		case "bgp4_mib":
			count += p.evaluateBGP(ctx, obs)
		case "host_resources":
			count += p.evaluateHostResources(ctx, obs)
		case "stp":
			count += p.evaluateSTP(ctx, obs)
		case "routing":
			count += p.evaluateRouting(ctx, obs)
		case "ip_sla":
			count += p.evaluateIPSLA(ctx, obs)
		case "poe":
			count += p.evaluatePoE(ctx, obs)
		}
	}
	return count, maxAt, nil
}

// ifTableObsPayload mirrors the iftable Observation. Subset of
// fields needed for the delta check.
type ifTableObsPayload struct {
	Rows []struct {
		IfIndex uint32 `json:"IfIndex"`
		IfName  string `json:"IfName"`
		IfAdmin int    `json:"IfAdmin"`
		IfOper  int    `json:"IfOper"`
	} `json:"Rows"`
}

const ifOperUp = 1

// evaluateIfTable detects oper status transitions. Fires "interface
// down" alerts when admin=up AND oper changes from up to anything
// else. Up→up and any change from initial unknown state do NOT fire
// (we need a "previous up" to define a transition).
func (p *ObservationPipeline) evaluateIfTable(
	ctx context.Context, obs *observation.SNMPObservation,
) int {
	var pay ifTableObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil {
		return 0
	}
	count := 0
	for _, row := range pay.Rows {
		key := fmt.Sprintf("if/%s/%d", obs.TargetID, row.IfIndex)
		prev := p.lookupIface(key)
		p.recordIface(key, row.IfOper)

		// Transition: previously up, now not. Admin-down doesn't
		// alert (operator intentionally disabled the port).
		if prev != ifOperUp || row.IfOper == ifOperUp || row.IfAdmin != ifOperUp {
			continue
		}
		alert := &alerts.Alert{
			Type:     alerts.TypeConnectivity,
			Severity: alerts.SeverityWarning,
			Title:    fmt.Sprintf("Interface %s down on %s", row.IfName, obs.TargetID),
			Message: fmt.Sprintf("ifOperStatus transitioned from up to %d (ifIndex=%d, admin=up)",
				row.IfOper, row.IfIndex),
			Source: obs.TargetID,
			Metadata: evidenceJSON(alerts.InterfaceDownEvidence{
				IfIndex: row.IfIndex, IfName: row.IfName, IfOperStatus: row.IfOper,
			}),
		}
		if p.fire(ctx, alerts.RuleInterfaceDown, key, alert) {
			count++
		}
	}
	return count
}

// bgpObsPayload mirrors the bgp4 Observation peers subset.
type bgpObsPayload struct {
	Peers []struct {
		RemoteAddr string `json:"RemoteAddr"`
		State      int    `json:"State"`
		RemoteAS   uint32 `json:"RemoteAS"`
	} `json:"Peers"`
}

const bgpStateEstablished = 6

// evaluateBGP detects peers leaving the Established state.
func (p *ObservationPipeline) evaluateBGP(
	ctx context.Context, obs *observation.SNMPObservation,
) int {
	var pay bgpObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil {
		return 0
	}
	count := 0
	for _, peer := range pay.Peers {
		key := fmt.Sprintf("bgp/%s/%s", obs.TargetID, peer.RemoteAddr)
		prev := p.lookupBGP(key)
		p.recordBGP(key, peer.State)

		// Transition: was Established, now isn't.
		if prev != bgpStateEstablished || peer.State == bgpStateEstablished {
			continue
		}
		alert := &alerts.Alert{
			Type:     alerts.TypeConnectivity,
			Severity: alerts.SeverityError,
			Title:    fmt.Sprintf("BGP peer %s left Established on %s", peer.RemoteAddr, obs.TargetID),
			Message: fmt.Sprintf("Peer state transitioned from 6 (Established) to %d, AS%d",
				peer.State, peer.RemoteAS),
			Source: obs.TargetID,
			Metadata: evidenceJSON(alerts.BGPPeerEvidence{
				RemoteAddr: peer.RemoteAddr, RemoteAS: peer.RemoteAS, State: peer.State,
			}),
		}
		if p.fire(ctx, alerts.RuleBGPFlap, key, alert) {
			count++
		}
	}
	return count
}

// hostResObsPayload mirrors the host_resources Observation storage
// subset. SizeBytes / UsedBytes come from the collector already
// pre-multiplied by allocation_units.
type hostResObsPayload struct {
	Storage []struct {
		Index       uint32 `json:"Index"`
		TypeOID     string `json:"TypeOID"`
		Description string `json:"Description"`
		SizeBytes   uint64 `json:"SizeBytes"`
		UsedBytes   uint64 `json:"UsedBytes"`
	} `json:"Storage"`
}

// hrStorageRAM is HOST-RESOURCES-MIB hrStorageRam, the type of a row that
// reports memory in use rather than a filesystem.
const hrStorageRAM = "1.3.6.1.2.1.25.2.1.2"

// evaluateHostResources fires when an hrStorage row crosses 85% (warning)
// or 95% (critical). The delta state tracks the last-seen %, so we
// fire only on the upward crossing (not every poll while above the
// threshold).
func (p *ObservationPipeline) evaluateHostResources(
	ctx context.Context, obs *observation.SNMPObservation,
) int {
	var pay hostResObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil {
		return 0
	}
	count := 0
	for _, st := range pay.Storage {
		if st.SizeBytes == 0 {
			continue
		}
		pct := percentMultiplier * float64(st.UsedBytes) / float64(st.SizeBytes)
		key := fmt.Sprintf("storage/%s/%d", obs.TargetID, st.Index)
		prev := p.lookupStorage(key)
		p.recordStorage(key, pct)
		// A RAM row is memory in use, not a filesystem filling (seed#4039).
		memory := st.TypeOID == hrStorageRAM
		noun := "Filesystem"
		if memory {
			noun = "Memory"
		}
		evidence := evidenceJSON(alerts.StorageEvidence{
			Index: st.Index, Description: st.Description, Memory: memory,
			SizeBytes: st.SizeBytes, UsedBytes: st.UsedBytes, UsedPercent: pct,
		})

		// Upward crossings: prev below threshold and now at-or-above.
		// Two thresholds means two possible alerts per observation.
		if prev < storageFullPct && pct >= storageFullPct {
			alert := &alerts.Alert{
				Type:     alerts.TypeSystem,
				Severity: alerts.SeverityCritical,
				Title:    fmt.Sprintf("%s %s critical on %s", noun, st.Description, obs.TargetID),
				Message:  fmt.Sprintf("Usage crossed %.0f%%: %.1f%% of %d bytes", storageFullPct, pct, st.SizeBytes),
				Source:   obs.TargetID,
				Metadata: evidence,
			}
			if p.fire(ctx, alerts.RuleStorageCritical, key, alert) {
				count++
			}
		} else if prev < storageHighPct && pct >= storageHighPct {
			alert := &alerts.Alert{
				Type:     alerts.TypeSystem,
				Severity: alerts.SeverityWarning,
				Title:    fmt.Sprintf("%s %s high on %s", noun, st.Description, obs.TargetID),
				Message:  fmt.Sprintf("Usage crossed %.0f%%: %.1f%% of %d bytes", storageHighPct, pct, st.SizeBytes),
				Source:   obs.TargetID,
				Metadata: evidence,
			}
			if p.fire(ctx, alerts.RuleStorageHigh, key, alert) {
				count++
			}
		}
	}
	return count
}

// evidenceJSON renders an alert's evidence for Metadata. The evidence types
// are plain structs, which [json.Marshal] cannot fail on.
func evidenceJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// fire writes an alert if the (ruleID, entityKey) fingerprint isn't
// suppressed. Returns true when the alert was actually written.
func (p *ObservationPipeline) fire(
	ctx context.Context, ruleID, entityKey string, alert *alerts.Alert,
) bool {
	now := p.now()
	fingerprint := fingerprintFor(ruleID, entityKey, alert.Source)
	suppressed, suppErr := p.suppress.IsSuppressed(ctx, fingerprint, now)
	if suppErr != nil {
		p.logger.WarnContext(ctx, "suppression check failed",
			"rule", ruleID, "key", entityKey, "error", suppErr)
	}
	if suppressed {
		return false
	}
	// The rule is the alert's identity for anything asking why it fired —
	// correlation keys on it. Set here rather than at each call site so a rule
	// added later cannot forget to.
	alert.Rule = ruleID
	if err := p.alerts.Create(ctx, alert); err != nil {
		p.logger.WarnContext(ctx, "alert create failed",
			"rule", ruleID, "key", entityKey, "error", err)
		return false
	}
	if markErr := p.suppress.Mark(ctx, fingerprint, ruleID, entityKey, now.Add(p.suppression)); markErr != nil {
		p.logger.WarnContext(ctx, "suppression mark failed",
			"rule", ruleID, "key", entityKey, "error", markErr)
	}
	return true
}
