package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func settingsFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "seed.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func requireContent(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, want, string(got))
}

func TestASettingsFileThatCannotBeUsedStaysAsItIs(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		content string
		want    error
		says    string
	}{
		"later":          {`{"version": 99, "new_setting": 1}`, fileformat.ErrNewer, "Install the later version again"},
		"no number":      {`{"server": {"port": 8443}}`, fileformat.ErrUnreadable, `Add the line "version": 2,`},
		"damaged":        {`{"version": 2, "server"`, fileformat.ErrUnreadable, "Correct the file"},
		"empty":          {``, fileformat.ErrUnreadable, "Correct the file"},
		"later, damaged": {`{"version": 99, "readable_from": 2, "server": 1}`, fileformat.ErrUnreadable, "Correct the file"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := settingsFile(t, tt.content)
			_, err := config.Load(path)
			require.ErrorIs(t, err, tt.want)
			require.True(t, config.Unusable(err))
			require.ErrorContains(t, err, path)
			require.ErrorContains(t, err, tt.says)
			if name != "later, damaged" { // its numbers are in order, and only they are read before a save
				require.ErrorIs(t, config.DefaultConfig().Save(path), tt.want)
			}
			requireContent(t, path, tt.content)

			aside, err := config.SetAside(path)
			require.NoError(t, err)
			require.Contains(t, filepath.Base(aside), "seed.json"+fileformat.UnreadMark)
			require.NoError(t, config.DefaultConfig().Save(path))
			requireContent(t, aside, tt.content)
		})
	}
}

// A later version may say that this one can still read its file. That version's own
// settings are left out, and its file is not converted.
func TestALaterSettingsFileThatNamesThisFormatIsRead(t *testing.T) {
	t.Parallel()
	const later = `{"version": 99, "readable_from": 2, "server": {"port": 9443, "new": true}, "pipeline": {}}`
	path := settingsFile(t, later)
	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.Equal(t, 9443, cfg.Server.Port)
	require.Equal(t, config.ConfigVersion, cfg.Version)

	changed, err := cfg.RemoveOldSettings(path)
	require.NoError(t, err)
	require.False(t, changed)
	requireContent(t, path, later)

	require.NoError(t, cfg.Save(path))
	again, err := config.Load(path)
	require.NoError(t, err)
	require.Equal(t, 9443, again.Server.Port)
}

func TestACopyOfALaterVersionReplacesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "seed.json")
	require.NoError(t, config.DefaultConfig().Save(path))
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	const name = "seed.json.backup.2027-01-01T00-00-00.000000000"
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(`{"version": 99}`), 0o600))

	copies := config.NewBackupManager(path, dir, 5)
	require.ErrorIs(t, copies.RestoreBackup(name), fileformat.ErrNewer)
	requireContent(t, path, string(before))
	list, err := copies.ListBackups()
	require.NoError(t, err)
	require.Len(t, list, 1, "a refused restore makes no copy of its own")
}

func TestTheAdviceNamesACommandThatExists(t *testing.T) {
	t.Parallel()
	_, err := config.Load(settingsFile(t, `{"version": 99}`))
	require.Error(t, err)
	source, readErr := os.ReadFile(filepath.Join("..", "..", "cmd", "seed", "cmd_reset.go"))
	require.NoError(t, readErr)
	require.Contains(t, err.Error(), "seed reset-config")
	require.Contains(t, string(source), `Use:   "reset-config"`)
}

// A settings file of an earlier format is saved in this version's form, so with its number.
func TestASaveWritesTheCurrentNumber(t *testing.T) {
	t.Parallel()
	path := settingsFile(t, `{"version": 1}`)
	cfg, err := config.Load(path)
	require.NoError(t, err)
	require.NoError(t, cfg.Save(path))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(data), `"version": 2,`)
}

// Undoing an update does not bring the settings file back: it is outside the data
// directory. So a Seed that reads formats up to 2 has to read what this one saves. When
// ConfigVersion goes up, the file names 2 in readable_from, or the updater keeps a copy.
func TestAnEarlierSeedReadsWhatThisOneSaves(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "seed.json")
	require.NoError(t, config.DefaultConfig().Save(path))
	saved, err := os.ReadFile(path)
	require.NoError(t, err)
	earlier := fileformat.Format{Product: "Seed", Field: "version", Number: 2}
	var fields map[string]any
	require.NoError(t, earlier.Decode(saved, &fields))
}
