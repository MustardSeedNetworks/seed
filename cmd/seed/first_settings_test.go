// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// A first start writes the settings file, and with nothing chosen for the operator.
func TestAFirstStartWritesTheSettings(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a real daemon; -short skips it")
	}
	if runtime.GOOS == "windows" {
		t.Skip("windows-service-check.ps1 -Stage data covers the service there")
	}
	t.Setenv("SEED_HTTPS_PORT", "19785")
	runDir := t.TempDir()
	path := filepath.Join(runDir, "seed.json")
	startDaemon(t, buildSeedBinary(t), runDir)

	require.FileExists(t, path)
	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.True(t, cfg.Interface.Chosen.Automatic())
}
