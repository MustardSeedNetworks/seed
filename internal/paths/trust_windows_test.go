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

// invalidName makes Windows refuse a path without saying that it does not exist.
const invalidName = "what?"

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
	gone := filepath.Join(data, "gone")
	cases := []struct {
		name, dir string
		want      bool
	}{
		{name: "the plain name", dir: data, want: true},
		{name: "a prefix", dir: `\\?\` + data, want: true},
		{name: "a junction to the tree", dir: filepath.Join(junction("whole", root), "data"), want: true},
		{name: "a junction into the tree", dir: junction("part", data), want: true},
		{name: "a directory that is not there yet", dir: filepath.Join(data, "new", "deeper"), want: true},
		{name: "not there yet, by a junction", dir: filepath.Join(junction("later", data), "new"), want: true},
		{name: "a junction to a missing folder", dir: junction("missing", gone), want: true},
		{name: "below such a junction", dir: filepath.Join(junction("below", gone), "new"), want: true},
		{name: "a name that cannot be looked up", dir: filepath.Join(base, invalidName), want: true},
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
	if !paths.ExportInside(filepath.Join(base, invalidName), base, own) {
		t.Error("a tree that cannot be looked up has a directory outside it")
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

func TestMayBeSameFileSeesThroughNames(t *testing.T) {
	t.Parallel()

	base := t.TempDir()
	data := filepath.Join(base, "data")
	if err := os.Mkdir(data, 0o700); err != nil {
		t.Fatal(err)
	}
	config, other := filepath.Join(data, "seed.json"), filepath.Join(base, "seed.json")
	for _, file := range []string{config, other} {
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(base, "link")
	mklink := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", link, data)
	if out, err := mklink.CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
	gone := filepath.Join(data, "gone.json")
	for _, tc := range []struct {
		name, a, b string
		want       bool
	}{
		{"the plain name", config, config, true},
		{"a prefix", `\\?\` + config, config, true},
		{"a short name", shortName(t, config), config, true},
		{"a junction", filepath.Join(link, "seed.json"), config, true},
		{"not there yet, in another case", strings.ToUpper(gone), gone, true},
		{"not there yet, through a junction", filepath.Join(link, "gone.json"), gone, true},
		{"a name that cannot be looked up", filepath.Join(base, invalidName), config, true},
		{"another file", other, config, false},
		{"another that is not there yet", other, gone, false},
	} {
		if got := paths.MayBeSameFile(tc.a, tc.b); got != tc.want {
			t.Errorf("%s: MayBeSameFile(%q, %q) = %v, want %v", tc.name, tc.a, tc.b, got, tc.want)
		}
	}
}
