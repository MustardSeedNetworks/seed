package api

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	wificapture "github.com/MustardSeedNetworks/seed/internal/wifi/capture"
)

// A capture that comes back by itself is held to today's approvals.
func TestWiFiCaptureProblem(t *testing.T) {
	host, err := hostInterfaceNames()
	require.NoError(t, err)
	require.NotEmpty(t, host)
	s := ssoGateServer(t)
	s.interfaces = ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))

	require.Equal(t, wificapture.ProblemNotApproved, s.wifiCaptureProblem(host[0]))
	_, err = s.interfaces.Approve(t.Context(), host[0])
	require.NoError(t, err)
	require.Equal(t, wificapture.ProblemNone, s.wifiCaptureProblem(host[0]))
}

// A capture nobody stopped is recorded too, as Seed's own doing.
func TestWiFiCaptureThatEndsByItselfIsAudited(t *testing.T) {
	s := ssoGateServer(t)
	var got []app.AuditRecord
	s.auditLog = func(ctx context.Context, rec app.AuditRecord) error { got = append(got, rec); return ctx.Err() }
	stopping, cancel := context.WithCancel(t.Context())
	cancel()
	s.auditWiFiCaptureEnded(stopping, "wlan0", wificapture.ProblemUplink)
	require.Equal(t, []app.AuditRecord{{
		Action: "wifi.capture.ended", User: "system", ResourceType: auditResourceWiFiCapture, ResourceID: "wlan0",
		After: map[string]any{"state": "off", "problem": "uplink"},
	}}, got)
}
