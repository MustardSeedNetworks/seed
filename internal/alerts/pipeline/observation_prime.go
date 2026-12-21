package pipeline

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// primeFromHistory reads every target's latest observation of each kind
// and walks it through the same payload-decode logic the scan loop uses,
// but stops short of firing alerts. The point is to populate the
// previous-state caches so the first real scan after restart compares
// against real previous values instead of zero. It returns how many
// observations it primed from.
func (p *ObservationPipeline) primeFromHistory(ctx context.Context) (int, error) {
	primed := 0
	for _, kind := range observationKinds() {
		observations, err := p.obs.LatestPerTarget(ctx, kind)
		if err != nil {
			return primed, fmt.Errorf("replay %s: %w", kind, err)
		}
		for _, obs := range observations {
			p.primeOne(kind, obs)
		}
		primed += len(observations)
	}
	return primed, nil
}

// primeOne dispatches to the per-kind primer. Unknown kinds are
// silently skipped — they were filtered out by observationKinds()
// at the caller, but we double-check here for safety.
func (p *ObservationPipeline) primeOne(kind string, obs *observation.SNMPObservation) {
	switch kind {
	case "if_table":
		p.primeIfTable(obs)
	case "bgp4_mib":
		p.primeBGP(obs)
	case "stp":
		p.primeSTP(obs)
	case "routing":
		p.primeRouting(obs)
	case "ip_sla":
		p.primeIPSLA(obs)
	case "poe":
		p.primePoE(obs)
	}
}

func (p *ObservationPipeline) primeIfTable(obs *observation.SNMPObservation) {
	var pay ifTableObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil {
		return
	}
	for _, row := range pay.Rows {
		key := fmt.Sprintf("if/%s/%d", obs.TargetID, row.IfIndex)
		p.recordIface(key, row.IfOper)
	}
}

func (p *ObservationPipeline) primeBGP(obs *observation.SNMPObservation) {
	var pay bgpObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil {
		return
	}
	for _, peer := range pay.Peers {
		key := fmt.Sprintf("bgp/%s/%s", obs.TargetID, peer.RemoteAddr)
		p.recordBGP(key, peer.State)
	}
}
