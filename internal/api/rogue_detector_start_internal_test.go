package api

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
)

// rogueServer is a real server whose rogue DHCP detector watches rogue0 over a
// fake capture. Its default interface is another one, unapproved, so nothing
// else captures.
func rogueServer(t *testing.T, enabled bool, approved ...string) *Server {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Server.Port = 0
	cfg.Interface.Default = "unapproved0"
	cfg.NetworkDiscovery.Enabled = false
	cfg.DHCP.RogueDetection.Enabled = enabled
	s := MustNewServer(t, Deps{
		Config: cfg, ConfigPath: filepath.Join(t.TempDir(), "seed.json"), CertDir: t.TempDir(),
	})
	t.Cleanup(s.Close)
	ApproveInterfacesForTest(t, s, approved...)
	s.rogueDet = dhcp.NewRogueDetector(&dhcp.RogueDetectorConfig{Interface: "rogue0"}, dhcp.WithCapture(&quietOpener{}))
	return s
}

// The detector follows its configuration from server start, with nobody
// touching the API, and stops with the server.
func TestServerStartStartsTheRogueDetector(t *testing.T) {
	tests := []struct {
		name     string
		enabled  bool
		approved []string
		want     bool
	}{
		{"turned on", true, []string{"rogue0"}, true},
		{"turned off", false, []string{"rogue0"}, false},
		{"turned on, interface not approved", true, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := rogueServer(t, tt.enabled, tt.approved...)
			served := make(chan error, 1)
			go func() { served <- s.Start() }()
			require.Eventually(t, func() bool { return s.listener.Load() != nil }, 30*time.Second, 10*time.Millisecond)
			require.Equal(t, tt.want, s.rogueDetector().IsRunning())

			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			require.NoError(t, s.Shutdown(ctx))
			require.NoError(t, <-served)
			require.False(t, s.rogueDetector().IsRunning())
		})
	}
}

// Choosing an approved interface moves the detector there and starts it;
// choosing an unapproved one leaves it where it was.
func TestRogueDetectorFollowsTheSelectedInterface(t *testing.T) {
	s := rogueServer(t, true, "rogue1")
	s.syncRogueDetector()
	require.False(t, s.rogueDetector().IsRunning(), "started on an unapproved interface")

	s.moveRogueDetector("rogue1")
	require.True(t, s.rogueDetector().IsRunning())
	s.moveRogueDetector("rogue2")
	require.Equal(t, "rogue1", s.rogueDetector().GetConfig().Interface)

	s.config.DHCP.RogueDetection.Enabled = false
	s.syncRogueDetector()
	require.False(t, s.rogueDetector().IsRunning())
}
