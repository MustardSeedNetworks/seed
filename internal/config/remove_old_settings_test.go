package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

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

	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.Equal(t, old, read(), "reading the file changed it")

	removed, err := cfg.RemoveOldSettings(path)
	require.NoError(t, err)
	require.True(t, removed)
	require.Equal(t, want, read(), "something else changed, or an interface was chosen")

	require.NoError(t, os.Chtimes(path, time.Time{}, time.Unix(1, 0)))
	removed, err = cfg.RemoveOldSettings(path)
	require.NoError(t, err)
	require.False(t, removed)
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, time.Unix(1, 0), info.ModTime(), "the second start wrote the file")

	_, err = cfg.RemoveOldSettings(filepath.Join(t.TempDir(), "none.json"))
	require.NoError(t, err)
}

// The rest of the file comes out as it was written.
func TestRemovingOldSettingsKeepsLargeNumbers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "seed.json")
	const large = "9007199254740993" // 2^53 + 1, which a float64 rounds
	doc := `{"version": 1, "interface": {"default": "eth0"}, "thresholds": {"large": ` + large + `}}`
	require.NoError(t, os.WriteFile(path, []byte(doc), 0o600))
	removed, err := config.DefaultConfig().RemoveOldSettings(path)
	require.NoError(t, err)
	require.True(t, removed)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), large)
	require.NotContains(t, string(data), "default")
}

func TestWhatIsNotOneJSONObjectIsLeftAlone(t *testing.T) {
	for _, doc := range []string{`{"interface": {"default": "eth0"}}}`, `[]`, `{"interface": {"default"`} {
		path := filepath.Join(t.TempDir(), "seed.json")
		require.NoError(t, os.WriteFile(path, []byte(doc), 0o600))
		removed, err := config.DefaultConfig().RemoveOldSettings(path)
		require.True(t, config.Unusable(err), "%v", err)
		require.False(t, removed)
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		require.Equal(t, doc, string(data))
	}
}
