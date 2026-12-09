package pipeline

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/polling/observation"
)

// The pethPsePortDetectionStatus values (RFC 3621) the rule tells apart.
const (
	poeDetectionDisabled        = 1
	poeDetectionSearching       = 2
	poeDetectionDeliveringPower = 3
	poeDetectionFault           = 4
	poeDetectionOtherFault      = 6
)

// poeObsPayload mirrors the subset of the poe Observation the rule reads.
type poeObsPayload struct {
	Ports []struct {
		Group           int  `json:"Group"`
		Port            int  `json:"Port"`
		AdminEnabled    bool `json:"AdminEnabled"`
		DetectionStatus int  `json:"DetectionStatus"`
	} `json:"Ports"`
}

func poePortKey(target string, group, port int) string {
	return fmt.Sprintf("poe/%s/%d/%d", target, group, port)
}

func (p *ObservationPipeline) lookupPoE(key string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.poeState[key]
}

func (p *ObservationPipeline) recordPoE(key string, status int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.poeState[key] = status
}

func (p *ObservationPipeline) primePoE(obs *observation.SNMPObservation) {
	var pay poeObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil {
		return
	}
	for _, port := range pay.Ports {
		p.recordPoE(poePortKey(obs.TargetID, port.Group, port.Port), port.DetectionStatus)
	}
}

// evaluatePoE raises RulePoEPowerLost for each port that was delivering power
// on the previous poll and no longer is. A port an operator turned off
// (pethPsePortAdminEnable false) does not alert, as an admin-down interface
// does not. Only the transition alerts, so a port that stays dark raises one
// alert, and power returning re-arms the rule without raising anything.
func (p *ObservationPipeline) evaluatePoE(ctx context.Context, obs *observation.SNMPObservation) int {
	var pay poeObsPayload
	if err := json.Unmarshal([]byte(obs.PayloadJSON), &pay); err != nil {
		return 0
	}
	count := 0
	for _, port := range pay.Ports {
		key := poePortKey(obs.TargetID, port.Group, port.Port)
		prev := p.lookupPoE(key)
		p.recordPoE(key, port.DetectionStatus)
		if prev != poeDetectionDeliveringPower || port.DetectionStatus == poeDetectionDeliveringPower ||
			!port.AdminEnabled {
			continue
		}
		alert := &alerts.Alert{
			Type:     alerts.TypeConnectivity,
			Severity: alerts.SeverityWarning,
			Title:    fmt.Sprintf("PoE power lost on %s port %d/%d", obs.TargetID, port.Group, port.Port),
			Message:  poeLostMessage(port.DetectionStatus),
			Source:   obs.TargetID,
			Metadata: evidenceJSON(alerts.PoEPowerLostEvidence{
				Group: port.Group, Port: port.Port, DetectionStatus: port.DetectionStatus,
			}),
		}
		if p.fire(ctx, alerts.RulePoEPowerLost, key, alert) {
			count++
		}
	}
	return count
}

// poeLostMessage says why the port stopped delivering power, as far as its
// detection status tells, and what to check for that cause.
func poeLostMessage(status int) string {
	switch status {
	case poeDetectionFault, poeDetectionOtherFault:
		return "The switch reports a power fault on the port, so the device it powered is off. " +
			"Check the cable and the device for a short or an overload."
	case poeDetectionSearching:
		return "The switch no longer detects a powered device on the port. " +
			"Check whether the device was unplugged or has failed, and the cable."
	case poeDetectionDisabled:
		return "The switch stopped powering the port although power is enabled on it. " +
			"Check the switch's PoE budget and the port's power priority."
	default:
		return fmt.Sprintf("The port stopped delivering power (detection status %d). "+
			"Check the device it powered and the switch's PoE budget.", status)
	}
}
