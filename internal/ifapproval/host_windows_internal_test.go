//go:build windows

package ifapproval

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// renameEnv allows the test below to rename this computer's adapters.
const renameEnv = "SEED_TEST_RENAME_ADAPTERS"

// adminFolder is a folder only administrators write, like the one of the
// installed file.
func adminFolder(t *testing.T) string {
	t.Helper()
	t.Setenv("TMP", os.Getenv("ProgramData"))
	dir := filepath.Dir(t.TempDir())
	sd, err := windows.SecurityDescriptorFromString("D:P(A;OICI;FA;;;BA)(A;OICI;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err = windows.SetNamedSecurityInfo(
		dir,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	); err != nil {
		t.Fatal(err)
	}
	return dir
}

func rename(t *testing.T, from, to string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "powershell", "-NoProfile", "-Command",
		"Rename-NetAdapter -IncludeHidden -Name $env:SEED_FROM -NewName $env:SEED_TO -ErrorAction Stop")
	cmd.Env = append(os.Environ(), "SEED_FROM="+from, "SEED_TO="+to)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("rename %s to %s: %v\n%s", from, to, err, out)
	}
}

// Two adapters of this computer get new names while one of them is approved.
func TestEveryAdapterKeepsItsApproval(t *testing.T) {
	if os.Getenv(renameEnv) == "" {
		t.Skip("set " + renameEnv + "=1 to let this test rename two adapters for a moment")
	}
	names := pickTwo(t)
	path := filepath.Join(adminFolder(t), FileName)
	if err := os.WriteFile(path, []byte(names[0]+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := Own(path)
	if _, err := store.Load(); err != nil {
		t.Fatal(err)
	}
	want := func(name string, state State) {
		t.Helper()
		if got, err := store.Of(name); err != nil || got != state {
			t.Errorf("Of(%q) = %q, %v; want %q", name, got, err, state)
		}
	}
	want(names[0], NameOnly)
	if _, err := store.Approve(t.Context(), names[0]); err != nil {
		t.Fatal(err)
	}
	want(names[0], Approved)
	want(names[1], "")

	const renamed = "seed test"
	rename(t, names[0], renamed)
	defer rename(t, renamed, names[0])
	rename(t, names[1], names[0])
	defer rename(t, names[0], names[1])
	want(renamed, Approved)
	want(names[0], "")
	want(names[1], "")

	if _, err := store.Remove(renamed); err != nil {
		t.Fatal(err)
	}
	want(renamed, "")
	data, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(data)) != "" {
		t.Errorf("left in the file: %q, %v", data, err)
	}
}

// pickTwo is two network cards, real or virtual.
func pickTwo(t *testing.T) [2]string {
	t.Helper()
	adapters, err := hostAdapters()()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, a := range adapters {
		if strings.Contains(a.name, "Ethernet") || strings.Contains(a.name, "Wi-Fi") {
			names = append(names, a.name)
		}
	}
	if len(names) < 2 {
		t.Fatalf("this test needs two network cards, found %q", names)
	}
	return [2]string{names[0], names[1]}
}
