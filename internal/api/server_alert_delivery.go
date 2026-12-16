package api

// Outbound alert delivery (#368) — the one transport Seed has for sending an
// alert somewhere else. It is opt-in: an operator names a receiver in Settings
// and Seed signs every alert it POSTs there.
//
// No receiver configured means silent. No worker runs and no request is made,
// so an air-gapped deployment loses a feature rather than function.
//
// The signing material is never stored in plaintext. It reaches config.json
// only as keyring ciphertext (ADR-0015, the `enc:` prefix), which answers the
// objection the environment-variable version of this file recorded — that a
// key round-tripping through config.json would be readable wherever that file
// is backed up. It is decrypted once, in the composition root, on its way to
// the notifier (#2605).

import (
	alertdelivery "github.com/MustardSeedNetworks/seed/internal/alerts/delivery"
	"github.com/MustardSeedNetworks/seed/internal/alerts/escalation"
	"github.com/MustardSeedNetworks/seed/internal/anomaly/alertbridge"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// useAlertDelivery keeps the delivery Manager app.NewAlertDelivery built, for
// settings writes to re-point, and the writer the alert pipelines and the
// configuration backup use-case emit through, which it returns.
func (s *Server) useAlertDelivery(manager *alertdelivery.Manager, writer alertdelivery.Writer) alertdelivery.Writer {
	s.alertDelivery, s.alertWriter = manager, writer
	return writer
}

// registerAlertEscalator registers the escalator that re-sends an alert nobody
// acknowledged (P-B2). It is built after useAlertDelivery, whose Manager it
// sends through and reads the operator's ladders from.
func (s *Server) registerAlertEscalator(e *escalation.Escalator, err error) {
	if err != nil {
		logging.GetLogger().Warn("alert escalation init failed", "error", err)
		return
	}
	if regErr := s.registerEngineIfLicensed(e); regErr != nil {
		logging.GetLogger().Warn("alert escalation registry registration failed", "error", regErr)
	}
}

// registerAnomalyAlerts connects the anomaly-to-alert bridge to the shared
// anomaly Coordinator and registers it as a Pro engine. It runs after
// initAnomalyPlatform has loaded the persisted instances, so a restart never
// re-raises an instance that is still open, and before the SNMP poller starts
// feeding the Coordinator. Below Pro the registry never starts the bridge, so
// it raises only the types that alert at every tier (duplicate IP, rogue DHCP).
func (s *Server) registerAnomalyAlerts(b *alertbridge.Bridge, err error) {
	if err != nil {
		logging.GetLogger().Warn("anomaly alert bridge init failed", "error", err)
		return
	}
	if s.anomalyCoord == nil {
		return
	}
	s.anomalyCoord.SetAlertSink(b)
	if regErr := s.registerEngineIfLicensed(b); regErr != nil {
		logging.GetLogger().Warn("anomaly alert bridge registry registration failed", "error", regErr)
	}
}
