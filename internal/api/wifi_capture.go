package api

import (
	"context"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
	"github.com/MustardSeedNetworks/seed/internal/wifi/radio"
)

// featureWiFiCapture gates a capture: what it adds is the airspace view.
const featureWiFiCapture = "wifi_analysis"

const auditResourceWiFiCapture = "wifi-capture"

// wifiCaptureAuditTimeout bounds the record of a capture that ended by itself.
const wifiCaptureAuditTimeout = 10 * time.Second

// initWiFiCapture gives the background components the capture, which needs the
// database, the license and the interface approvals.
func (s *Server) initWiFiCapture() {
	cards := radio.New()
	if s.background != nil && s.background.WiFiCards != nil {
		cards = *s.background.WiFiCards
	}
	s.wifiCards = hostWiFiCards{cards}
	if !radio.Supported || s.persist == nil || s.background == nil || s.background.WiFiVisibility == nil {
		return
	}
	s.background.WiFiCapture = app.NewWiFiCapture(
		cards, s.background.WiFiVisibility, s.persist, s.wifiCaptureProblem, s.auditWiFiCaptureEnded)
}

// wifiCaptureProblem is why a capture may not come back on card by itself.
func (s *Server) wifiCaptureProblem(card string) wificapture.Problem {
	switch {
	case !s.hasFeature(featureWiFiCapture):
		return wificapture.ProblemUnlicensed
	case !s.backgroundInterfaceApproved("wifi-capture", card, actionWiFi):
		return wificapture.ProblemNotApproved
	}
	return wificapture.ProblemNone
}

// auditWiFiCaptureEnded records a capture that went off, or did not come back
// after a restart, with nobody asking.
func (s *Server) auditWiFiCaptureEnded(ctx context.Context, card string, why wificapture.Problem) {
	if s.auditLog == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), wifiCaptureAuditTimeout)
	defer cancel()
	const action = "wifi.capture.ended"
	if err := s.auditLog(ctx, app.AuditRecord{
		Action: action, User: "system", ResourceType: auditResourceWiFiCapture, ResourceID: card,
		After: map[string]any{"state": string(wificapture.StateOff), "problem": string(why)},
	}); err != nil {
		logging.GetLogger().WarnContext(ctx, "audit write failed", "action", action, "error", err)
	}
}
