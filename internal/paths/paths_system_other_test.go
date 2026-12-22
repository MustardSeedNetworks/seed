//go:build !windows

package paths_test

import (
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// The system layout is the installed service's: on macOS the daemon works in
// /usr/local/seed, so a command that resolved /var/lib/seed read and wrote
// state the daemon never sees (#4175).
func TestSystemLayoutPerPlatform(t *testing.T) {
	t.Parallel()
	tests := []struct {
		goos string
		want paths.Paths
	}{
		{"linux", paths.Paths{
			Mode: paths.ModeSystem, ConfigDir: "/etc/seed", DataDir: "/var/lib/seed",
			LogDir: "/var/log/seed", CacheDir: "/var/cache/seed", BinaryDir: "/usr/local/bin",
		}},
		{"darwin", paths.Paths{
			Mode: paths.ModeSystem, ConfigDir: "/etc/seed", DataDir: "/usr/local/seed",
			LogDir: "/usr/local/seed/logs", CacheDir: "/var/cache/seed", BinaryDir: "/usr/local/seed",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			t.Parallel()
			if got := *paths.ExportSystemPathsFor(tt.goos); got != tt.want {
				t.Errorf("system layout = %+v, want %+v", got, tt.want)
			}
		})
	}
}
