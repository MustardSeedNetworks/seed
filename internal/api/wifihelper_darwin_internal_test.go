//go:build darwin

package api

import (
	"os"
	"testing"
)

// A daemon that is not root must not touch the helper socket: the directory is
// root-owned, and on a Mac with the service installed the socket is the
// service's. Before the fix it tried to create the directory or remove the
// service's socket and logged the refusal as a warning.
func TestStartWiFiHelperLeavesTheServiceSocketToRoot(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("runs as root, which hosts the socket")
	}

	s := &Server{}
	records := captureLogs(t, s.startWiFiHelper)

	if s.wifiHelper != nil {
		t.Fatal("non-root daemon started the helper socket")
	}
	var skipped bool
	for _, r := range records {
		if r["event"] == "wifi.helper.unavailable" {
			t.Errorf("non-root daemon tried the helper socket: %v", r)
		}
		skipped = skipped || r["event"] == "wifi.helper.skipped"
	}
	if !skipped {
		t.Errorf("no wifi.helper.skipped record in %v", records)
	}
}
