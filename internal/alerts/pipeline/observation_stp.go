package pipeline

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// stpBridgeID mirrors the stp collector's BridgeID.
type stpBridgeID struct {
	Priority uint16 `json:"Priority"`
	Address  string `json:"Address"`
}

func (b stpBridgeID) String() string { return fmt.Sprintf("%d/%s", b.Priority, b.Address) }

// stpObsPayload mirrors the subset of the stp Observation the rule reads.
type stpObsPayload struct {
	Root     stpBridgeID `json:"Root"`
	RootPort int         `json:"RootPort"`
}

// stpSnapshot is one target's previous spanning-tree view.
type stpSnapshot struct {
	root stpBridgeID
}

// decodeSTP reads an stp observation. It reports false when the payload is
// unreadable or the device runs no spanning tree, which has no root.
func decodeSTP(obs *observation.SNMPObservation) (stpObsPayload, stpSnapshot, bool) {
	var pay stpObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil || pay.Root.Address == "" {
		return pay, stpSnapshot{}, false
	}
	return pay, stpSnapshot{root: pay.Root}, true
}

func (p *ObservationPipeline) lookupSTP(key string) (stpSnapshot, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	snap, ok := p.stpState[key]
	return snap, ok
}

func (p *ObservationPipeline) recordSTP(key string, snap stpSnapshot) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stpState[key] = snap
}

func (p *ObservationPipeline) primeSTP(obs *observation.SNMPObservation) {
	if _, snap, ok := decodeSTP(obs); ok {
		p.recordSTP("stp/"+obs.TargetID, snap)
	}
}

// evaluateSTP compares a switch's spanning-tree root with its previous poll
// and raises RuleSTPRootChange when it moved. Any other topology change is
// the SNMP anomaly snmp-stp-topology-change, which raises its own alert
// through the anomaly bridge and resolves on its own.
func (p *ObservationPipeline) evaluateSTP(
	ctx context.Context, obs *observation.SNMPObservation,
) int {
	pay, cur, ok := decodeSTP(obs)
	if !ok {
		return 0
	}
	key := "stp/" + obs.TargetID
	prev, seen := p.lookupSTP(key)
	p.recordSTP(key, cur)
	if !seen {
		return 0
	}

	if cur.root == prev.root {
		return 0
	}
	alert := &alerts.Alert{
		Type:     alerts.TypeConnectivity,
		Severity: alerts.SeverityError,
		Title:    fmt.Sprintf("Spanning-tree root bridge changed on %s", obs.TargetID),
		Message:  fmt.Sprintf("Root bridge moved from %s to %s (root port %d)", prev.root, cur.root, pay.RootPort),
		Source:   obs.TargetID,
		Metadata: evidenceJSON(alerts.STPRootChangeEvidence{
			PreviousRoot: prev.root.String(), Root: cur.root.String(), RootPort: pay.RootPort,
		}),
	}
	if p.fire(ctx, alerts.RuleSTPRootChange, key, alert) {
		return 1
	}
	return 0
}
