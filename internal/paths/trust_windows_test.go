//go:build windows

package paths_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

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

// Another name for the service's tree is still the service's tree, and what only
// looks like it is not.
func TestInsideSeesThroughOtherNames(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	root := filepath.Join(base, "A long directory name")
	data := filepath.Join(root, "data")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{data, outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	junction := func(name, target string) string {
		link := filepath.Join(base, name)
		mklink := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link, target)
		if out, err := mklink.CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v: %s", err, out)
		}
		return link
	}
	own := paths.ServiceTrust(base)
	cases := []struct {
		name, dir string
		want      bool
	}{
		{name: "the plain name", dir: data, want: true},
		{name: "a prefix", dir: `\\?\` + data, want: true},
		{name: "a junction to the tree", dir: filepath.Join(junction("whole", root), "data"), want: true},
		{name: "a junction into the tree", dir: junction("part", data), want: true},
		{name: "a directory that is not there yet", dir: filepath.Join(data, "new", "deeper"), want: true},
		{name: "beside the tree", dir: outside},
		{name: "a junction elsewhere", dir: junction("away", outside)},
	}
	if short := shortName(t, data); !strings.EqualFold(short, data) {
		cases = append(cases, struct {
			name, dir string
			want      bool
		}{name: "a short name", dir: short, want: true})
	} else {
		t.Log("this volume keeps no short names")
	}
	for _, tc := range cases {
		if got := paths.ExportInside(root, tc.dir, own); got != tc.want {
			t.Errorf("%s: inside(%q) = %v, want %v", tc.name, tc.dir, got, tc.want)
		}
	}
}

func shortName(t *testing.T, path string) string {
	t.Helper()
	long, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, windows.MAX_LONG_PATH)
	if _, err = windows.GetShortPathName(long, &buf[0], uint32(len(buf))); err != nil {
		t.Fatal(err)
	}
	return windows.UTF16ToString(buf)
}
