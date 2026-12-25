package ifapproval

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"
)

func ownStore(t *testing.T) Store {
	t.Helper()
	return Own(filepath.Join(t.TempDir(), FileName))
}

func TestOwnStoreApprovesAndWithdraws(t *testing.T) {
	store := ownStore(t)
	store.adapters = nil // eth1 is no adapter of a Windows computer
	if names, err := store.Load(); err != nil || len(names) != 0 {
		t.Fatalf("a missing file approves %v (%v), want nothing", names, err)
	}
	for _, want := range []ifpolicy.Outcome{ifpolicy.Added, ifpolicy.Present} {
		got, err := store.Approve(t.Context(), "eth1")
		if err != nil || got != want {
			t.Fatalf("Approve = %s, %v; want %s", got, err, want)
		}
	}
	if ok, err := store.IsApproved("eth1"); err != nil || !ok {
		t.Fatalf("IsApproved(eth1) = %v, %v", ok, err)
	}
	if _, err := store.Remove("eth1"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := store.Remove("eth1"); !errors.Is(err, ifpolicy.ErrAbsent) {
		t.Fatalf("second Remove: %v, want ErrAbsent", err)
	}
	if ok, _ := store.IsApproved("eth1"); ok {
		t.Fatal("eth1 is still approved after Remove")
	}
}

// A malformed file approves nothing rather than whatever lines parse.
func TestMalformedFileApprovesNothing(t *testing.T) {
	store := ownStore(t)
	if err := os.WriteFile(store.Path(), []byte("eth1\neth1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := store.IsApproved("eth1"); !errors.Is(err, ifpolicy.ErrMalformed) {
		t.Fatalf("IsApproved on a file listing eth1 twice: %v, want ErrMalformed", err)
	}
}

func TestCommandIsTheExactCommand(t *testing.T) {
	want := "sudo seed interface approve eth1"
	if runtime.GOOS == "windows" {
		want = "seed interface approve eth1"
	}
	if got := Command("approve", "eth1"); got != want {
		t.Fatalf("Command = %q, want %q", got, want)
	}
	if hint := HelperHint(); (runtime.GOOS == "linux") != strings.Contains(hint, SocketUnit) {
		t.Fatalf("HelperHint = %q on %s", hint, runtime.GOOS)
	}
}

func TestDefaultPathIsTheOperatorsDirectory(t *testing.T) {
	want := map[string]string{
		"linux":  "/etc/seed-policy/interfaces",
		"darwin": "/usr/local/seed/interfaces",
	}[runtime.GOOS]
	if want != "" && DefaultPath() != want {
		t.Fatalf("DefaultPath = %q, want %q", DefaultPath(), want)
	}
	if Installed().Path() != DefaultPath() {
		t.Fatal("the installed store does not read DefaultPath")
	}
}

func TestCommandOnlyForNamesATerminalReadsAsNames(t *testing.T) {
	names := map[string]string{
		"br.100":                   `br.100`,
		"Büro":                     `Büro`,
		"Ethernet 2":               `"Ethernet 2"`,
		"vEthernet (nat)":          `"vEthernet (nat)"`,
		"LAN #2":                   `"LAN #2"`,
		"eth0:1":                   `"eth0:1"`,
		"@eth":                     `"@eth"`,
		"":                         "",
		"-h":                       "",
		"Kris's LAN":               "",
		"Kris’s LAN":               "",
		"$(whoami)":                "",
		"a`b":                      "",
		"a;b":                      "",
		"a$&b&c":                   "",
		"%PATH%":                   "",
		`LAN \`:                    "",
		"Ethernet* 1":              "",
		"a\u202eb":                 "",
		"no\u00a0plain\u200bspace": "",
	}
	for name, want := range names {
		if want != "" {
			want = AdminCommand("interface remove " + want)
		}
		if got := Command("remove", name); got != want {
			t.Errorf("Command(%q) = %s, want %s", name, got, want)
		}
	}
}
