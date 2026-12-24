// SPDX-License-Identifier: BUSL-1.1

package linuxnet_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The polkit rule of the package covers every interface where NetworkManager
// runs them, and the root helper is not bound by one, so what asks a network
// manager stays in the places that work on the interface a request named and an
// administrator approved. The Wi-Fi radio only reads whether one manages its
// card, and changes nothing through it.
// This finds a new place that names a manager. It does not show that the places
// listed ask for the approval first: the tests of their routes in internal/api
// do. It does not see scripts, or a program whose name is put together.
func TestWhatAsksANetworkManager(t *testing.T) {
	const root = "../../.."
	want := []string{
		"internal/diagnostics/dhcp/renew_linux.go",
		"internal/ifaddress/addresshelper/networkd_linux.go",
		"internal/ifaddress/addresshelper/networkmanager_linux.go",
		"internal/netif/current_linux.go",
		"internal/netif/settings_linux.go",
		"internal/platform/linuxnet/linuxnet_linux.go",
		"internal/wifi/radio/host_linux.go",
		"internal/wifi/wifi_linux.go",
	}
	found := slices.Concat(asking(t, root, "internal"), asking(t, root, "cmd"))
	slices.Sort(found)
	if !slices.Equal(found, want) {
		t.Errorf("a network manager is asked by\n%q, want\n%q", found, want)
	}
}

// asking lists the files of dir that name a network manager's command, this
// package or an action of polkit.
func asking(t *testing.T, root, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		asks := slices.ContainsFunc([]string{`"nmcli"`, `"networkctl"`, `"busctl"`, "linuxnet.", "org.freedesktop."},
			func(call string) bool { return strings.Contains(string(source), call) })
		if !asks {
			return nil
		}
		name, err := filepath.Rel(root, path)
		found = append(found, filepath.ToSlash(name))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}
