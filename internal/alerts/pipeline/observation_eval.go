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
	observations, err := p.obs.List(ctx, observation.Since(kind, since, p.now(), defaultBatch))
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
		case "bgp4_mib":
			count += p.evaluateBGP(ctx, obs)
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
