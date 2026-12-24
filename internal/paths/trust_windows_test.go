//go:build windows

package paths_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// The service refuses to start on a tree that grants anyone but SYSTEM and
// Administrators access, so nothing kept there may add the console's account.
func TestServiceTrustAddsNoAccountInTheServiceTree(t *testing.T) {
	t.Parallel()

	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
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

			var want []string
			if tc.wantOwn {
				want = []string{user.User.Sid.String()}
			}
			if got := paths.ServiceTrust(tc.dir).ExtraTrustedSIDs; !slices.Equal(got, want) {
				t.Errorf("ServiceTrust(%q) adds %q, want %q", tc.dir, got, want)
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
		{name: "not there yet, by a junction into the tree", dir: filepath.Join(junction("later", data), "new"), want: true},
		{name: "a directory that cannot be opened", dir: unreadable(t, base), want: true},
		{name: "beside the tree", dir: outside},
		{name: "not there yet, beside the tree", dir: filepath.Join(outside, "new")},
		{name: "a junction elsewhere", dir: junction("away", outside)},
	}
	if short := shortName(t, data); !strings.EqualFold(short, data) {
		cases = append(cases, struct {
			name, dir string
			want      bool
		}{name: "a short name", dir: short, want: true})
	} else if os.Getenv("CI") != "" {
		t.Error("this volume keeps no short names, so nothing tests them")
	} else {
		t.Log("this volume keeps no short names")
	}
	for _, tc := range cases {
		if got := paths.ExportInside(root, tc.dir, own); got != tc.want {
			t.Errorf("%s: inside(%q) = %v, want %v", tc.name, tc.dir, got, tc.want)
		}
	}
}

func TestInsideWithoutATree(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	own := paths.ServiceTrust(base)
	gone := filepath.Join(base, "gone")
	if !paths.ExportInside(gone, filepath.Join(gone, "data"), own) {
		t.Error("a directory below a tree that is not there counts as outside")
	}
	if paths.ExportInside(gone, base, own) {
		t.Error("the parent of a tree that is not there counts as inside")
	}
	if !paths.ExportInside(unreadable(t, base), base, own) {
		t.Error("a tree that cannot be opened has a directory outside it")
	}
}

// unreadable is a directory whose attributes this process may not read.
func unreadable(t *testing.T, base string) string {
	t.Helper()
	parent := filepath.Join(base, "closed")
	child := filepath.Join(parent, "child")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{child, parent} {
		icacls := func(args ...string) {
			if out, err := exec.Command("icacls", append([]string{dir}, args...)...).CombinedOutput(); err != nil {
				t.Errorf("icacls %q: %v: %s", args, err, out)
			}
		}
		icacls("/inheritance:r")
		t.Cleanup(func() { icacls("/reset") })
	}
	if _, err := os.Stat(child); err == nil {
		t.Fatal("the directory can still be read")
	}
	return child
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
