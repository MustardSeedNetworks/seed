package config_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestAStartRemovesOldSettingsOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.json")
	require.NoError(t, config.DefaultConfig().Save(path))
	read := func() map[string]any {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		var doc map[string]any
		require.NoError(t, json.Unmarshal(data, &doc))
		return doc
	}
	want := read()
	old := read()
	old["ip"] = map[string]any{"mode": "dhcp"}
	old["interface"].(map[string]any)["default"] = "eth0"
	data, err := json.Marshal(old)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, data, 0o600))

	_, err = config.Load(path)
	require.NoError(t, err)
	require.Equal(t, old, read(), "reading the file changed it")

	removed, err := config.RemoveOldSettings(path, func(string, []byte) error { return errors.New("read-only") })
	require.Error(t, err)
	require.False(t, removed)
	require.Equal(t, old, read())

	removed, err = config.RemoveOldSettings(path, config.WriteFile)
	require.NoError(t, err)
	require.True(t, removed)
	require.Equal(t, want, read(), "something else changed, or an interface was chosen")

	removed, err = config.RemoveOldSettings(path, func(string, []byte) error {
		t.Error("the second start wrote the file")
		return nil
	})
	require.NoError(t, err)
	require.False(t, removed)

	_, err = config.RemoveOldSettings(filepath.Join(t.TempDir(), "none.json"), config.WriteFile)
	require.NoError(t, err)
}
