//go:build windows

package paths_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// The service refuses to start on a tree that grants anyone but SYSTEM and
// Administrators access, so nothing kept there may add the console's account.
func TestServiceTrustAddsNoAccountInTheServiceTree(t *testing.T) {
	t.Parallel()

	system := paths.Resolve(paths.ModeSystem)
	for _, tc := range []struct {
		name, dir string
		wantOwn   bool
	}{
		{name: "the tree itself", dir: system.Root},
		{name: "the data directory", dir: system.DataDir},
		{name: "another case", dir: strings.ToUpper(system.ConfigDir)},
		{name: "a name that only starts the same", dir: system.Root + "-old", wantOwn: true},
		{name: "a way out of the tree", dir: filepath.Join(system.Root, "..", "Other"), wantOwn: true},
		{name: "a user's directory", dir: t.TempDir(), wantOwn: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := len(paths.ServiceTrust(tc.dir).ExtraTrustedSIDs) == 1; got != tc.wantOwn {
				t.Errorf("ServiceTrust(%q) adds the running account: %v, want %v", tc.dir, got, tc.wantOwn)
			}
		})
	}
}
