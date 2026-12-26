package config_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestTheScanTimeIsAutomaticUnlessChosen(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Auth.DefaultPasswordHash = "hash"
	document, err := cfg.Marshal()
	require.NoError(t, err)
	require.NotContains(t, string(document), "scan_timeout")

	for _, limit := range []time.Duration{0, config.MinScanTimeout} {
		cfg.NetworkDiscovery.ScanTimeout = limit
		require.NoError(t, cfg.Validate())
	}
}
