package support_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/support"
)

const asideSuffix = ".unread-20270101T000000Z"

// A settings file that was set aside comes back beside the settings file, never in its
// place, and never over a file that has its name on this machine.
func TestRestorePutsASetAsideSettingsFileBesideTheSettingsFile(t *testing.T) {
	src := newInstall(t)
	src.write(t, support.EntryConfig, "settings")
	members := src.members(t)
	for suffix, content := range map[string]string{asideSuffix: "first", asideSuffix + "-2": "second"} {
		path := src.path(support.EntryConfig) + suffix
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		member, ok := support.SetAsideMember(src.path(support.EntryConfig), path)
		require.True(t, ok)
		members = append(members, member)
	}
	archive := backupBytes(t, members)

	dst := newInstall(t)
	dst.write(t, support.EntryConfig, "old settings")
	config := dst.path(support.EntryConfig)
	require.NoError(t, os.WriteFile(config+asideSuffix, []byte("this machine's own"), 0o600))
	restored, err := support.Restore(bytes.NewReader(archive), dst.targets, securedir.Options{}, nil)
	require.NoError(t, err)
	require.Equal(t, []string{support.EntryConfig, support.EntryConfig + asideSuffix + "-2"}, restored)
	for path, want := range map[string]string{
		config: "settings", config + asideSuffix: "this machine's own", config + asideSuffix + "-2": "second",
	} {
		got, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		require.Equal(t, want, string(got))
	}
	info, err := os.Stat(config + asideSuffix + "-2")
	require.NoError(t, err)
	if fs.FileMode(0o600).Perm() != info.Mode().Perm() && os.PathSeparator == '/' {
		t.Errorf("mode %v, want 0600", info.Mode())
	}

	extracted, err := support.Extract(bytes.NewReader(archive), t.TempDir())
	require.NoError(t, err)
	require.Len(t, extracted.Files, 1, "only the settings in use are looked at before a restore")
	entry := support.EntryConfig + asideSuffix
	require.Equal(t, []string{entry, entry + "-2"}, extracted.SetAside)
}

func TestARestoreThatStopsLeavesNothingBesideTheSettingsFile(t *testing.T) {
	src := newInstall(t)
	src.write(t, support.EntryConfig, "settings")
	path := src.path(support.EntryConfig) + asideSuffix
	require.NoError(t, os.WriteFile(path, []byte("first"), 0o600))
	member, _ := support.SetAsideMember(src.path(support.EntryConfig), path)
	archive := backupBytes(t, append(src.members(t), member))

	dst := newInstall(t)
	dst.write(t, support.EntryConfig, "old settings")
	beside := dst.path(support.EntryConfig) + asideSuffix
	stop := errors.New("no copy could be made")
	_, err := support.Restore(bytes.NewReader(archive), dst.targets, securedir.Options{}, func() error {
		require.FileExists(t, beside)
		return stop
	})
	require.ErrorIs(t, err, stop)
	require.NoFileExists(t, beside)
}

func TestOnlyASetAsideSettingsFileGoesBeside(t *testing.T) {
	for _, name := range []string{
		"/etc/seed/seed.json", "/etc/seed/seed.json.unread-", "/etc/seed/seed.json.unread-../../x",
		"/etc/seed/seed.json.backup.2027-01-01", "/etc/seed/other.json" + asideSuffix,
	} {
		_, ok := support.SetAsideMember("/etc/seed/seed.json", name)
		require.False(t, ok, name)
	}
}
