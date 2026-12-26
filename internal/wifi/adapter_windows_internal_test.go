//go:build windows

package wifi

import (
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/wlanapi"
)

// TestRealAdapter is one step of scripts/windows-wifi-check.ps1, on a computer with a
// Wi-Fi adapter and a network to join. CI has neither.
func TestRealAdapter(t *testing.T) {
	step, iface := os.Getenv("SEED_WIFI_STEP"), os.Getenv("SEED_WIFI_ADAPTER")
	if step == "" {
		t.Skip("scripts/windows-wifi-check.ps1 sets the step")
	}
	ssid, password := os.Getenv("SEED_WIFI_SSID"), os.Getenv("SEED_WIFI_PASSWORD")
	steps := map[string]func(t *testing.T){
		"scan":           func(t *testing.T) { realScan(t, iface, ssid) },
		"connect":        func(t *testing.T) { realConnect(t, iface, ssid, password) },
		"wrong-password": func(t *testing.T) { realWrongPassword(t, iface, ssid) },
		"while-joining":  func(t *testing.T) { realDisconnectWhileJoining(t, iface, ssid, password) },
		"denied":         func(t *testing.T) { realDenied(t, iface) },
		"pulled":         func(t *testing.T) { realPulled(t, iface, ssid) },
	}
	run, known := steps[step]
	if !known {
		t.Fatalf("no step %q", step)
	}
	if !isWirelessPlatform(iface) && step != "pulled" {
		t.Fatalf("Windows does not count %q as a Wi-Fi adapter", iface)
	}
	run(t)
}

func realScan(t *testing.T, iface, ssid string) {
	t.Helper()
	begun := time.Now()
	networks, err := scanPlatform(iface, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d access points in %v", len(networks), time.Since(begun).Round(time.Millisecond))
	aged := 0
	for _, n := range networks {
		t.Logf("%q %s %d dBm, channel %d (%d MHz, %d wide), %s, %s, heard %s", n.SSID, n.BSSID, n.Signal,
			n.Channel, n.Frequency, n.ChannelWidth, n.Security, n.Standard, n.LastSeen.Format(time.TimeOnly))
		if n.BSSID == "" || n.Signal >= 0 || n.Channel == 0 || n.Frequency == 0 {
			t.Errorf("incomplete: %+v", *n)
		}
		if !n.LastSeen.IsZero() {
			aged++
		}
	}
	if !slices.ContainsFunc(networks, func(n *ScannedNetwork) bool { return n.SSID == ssid }) {
		t.Errorf("%q is not in the scan", ssid)
	}
	t.Logf("%d of %d have the time they were heard", aged, len(networks))
}

func realConnect(t *testing.T, iface, ssid, password string) {
	t.Helper()
	result, err := connectPlatform(iface, ssid, password)
	if err != nil || !result.Success {
		t.Fatalf("connect = %+v, %v", result, err)
	}
	got := observePlatform(iface, nil)
	t.Logf("connected: %s", asJSON(got))
	if got.Status != StatusAssociated || got.Info.SSID != ssid || got.Info.SignalDBm == nil ||
		*got.Info.SignalDBm >= 0 || got.Info.Channel == 0 {
		t.Errorf("the connection reads as %s", asJSON(got))
	}
	if saved, savedErr := getSavedNetworksPlatform(nil); savedErr != nil ||
		!slices.ContainsFunc(saved, func(n SavedNetwork) bool { return n.SSID == ssid }) {
		t.Errorf("saved networks = %+v, %v", saved, savedErr)
	}
	if result, err = disconnectPlatform(iface); err != nil || !result.Success {
		t.Errorf("disconnect = %+v, %v", result, err)
	}
	if got = observePlatform(iface, nil); got.Status != StatusNotAssociated {
		t.Errorf("after disconnecting: %s", asJSON(got))
	}
	if result, err = connectPlatform(iface, ssid, ""); err != nil || !result.Success {
		t.Errorf("connect with the saved password = %+v, %v", result, err)
	}
	if err = forgetNetworkPlatform(ssid); err != nil {
		t.Errorf("forget: %v", err)
	}
	if err = forgetNetworkPlatform(ssid); !errors.Is(err, wlanapi.ErrNoProfile) {
		t.Errorf("forget again = %v, want ErrNoProfile", err)
	}
}

func realWrongPassword(t *testing.T, iface, ssid string) {
	t.Helper()
	_ = forgetNetworkPlatform(ssid)
	begun := time.Now()
	result, err := connectPlatform(iface, ssid, "not-the-password")
	took := time.Since(begun).Round(time.Millisecond)
	t.Logf("after %v: %+v, %v", took, result, err)
	if err != nil || result.Success {
		t.Fatal("want a refusal")
	}
	// A minute means that Windows' failure did not count as one of this attempt.
	if took > 50*time.Second {
		t.Error("the refusal came as a timeout, without Windows' reason")
	}
	if saved, savedErr := getSavedNetworksPlatform(nil); savedErr != nil ||
		slices.ContainsFunc(saved, func(n SavedNetwork) bool { return n.SSID == ssid }) {
		t.Errorf("the wrong password stayed saved: %+v, %v", saved, savedErr)
	}
}

func realDisconnectWhileJoining(t *testing.T, iface, ssid, password string) {
	t.Helper()
	joined := make(chan string, 1)
	go func() {
		result, err := connectPlatform(iface, ssid, password)
		joined <- asJSON(result) + " " + asJSON(err != nil)
	}()
	time.Sleep(300 * time.Millisecond)
	begun := time.Now()
	result, err := disconnectPlatform(iface)
	t.Logf("disconnect after %v: %+v, %v", time.Since(begun).Round(time.Millisecond), result, err)
	t.Logf("the attempt to join ended with %s", <-joined)
	if got := observePlatform(iface, nil); got.Status != StatusNotAssociated {
		t.Errorf("still connected: %s", asJSON(got))
	}
	_ = forgetNetworkPlatform(ssid)
}

func realDenied(t *testing.T, iface string) {
	t.Helper()
	if _, err := scanPlatform(iface, nil); !errors.Is(err, ErrDetailsWithheld) {
		t.Errorf("scan = %v, want ErrDetailsWithheld", err)
	}
	t.Logf("observed: %s", asJSON(observePlatform(iface, nil)))
}

func realPulled(t *testing.T, iface, ssid string) {
	t.Helper()
	_, scanErr := scanPlatform(iface, nil)
	result, err := connectPlatform(iface, ssid, "")
	t.Logf("scan: %v; connect: %+v, %v", scanErr, result, err)
	if scanErr == nil || err == nil || errors.Is(err, wlanapi.ErrNoProfile) {
		t.Error("want the missing adapter named")
	}
}
