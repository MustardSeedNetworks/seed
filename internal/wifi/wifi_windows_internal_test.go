//go:build windows

package wifi

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/seed/internal/wlanapi"
)

func accessPoint(last byte) net.HardwareAddr { return net.HardwareAddr{0, 0, 0x5e, 0, 0x53, last} }

// beacon is a WPA2 network 80 MHz wide on channel 36.
func beacon(ssid string) []byte {
	elements := append([]byte{0, byte(len(ssid))}, ssid...)
	elements = append(elements, 45, 26)
	elements = append(elements, make([]byte, 26)...)
	elements = append(elements, 48, 20, 1, 0, 0, 0x0f, 0xac, 4, 1, 0, 0, 0x0f, 0xac, 4, 1, 0, 0, 0x0f, 0xac, 2, 0, 0)
	elements = append(elements, 61, 22, 36, 5)
	elements = append(elements, make([]byte, 20)...)
	elements = append(elements, 191, 12)
	elements = append(elements, make([]byte, 12)...)
	return append(elements, 192, 5, 1, 42, 0, 0, 0)
}

func TestObservationOf(t *testing.T) {
	t.Parallel()
	joined := link{
		connection: wlanapi.Connection{
			SSID: []byte("corp"), BSSID: accessPoint(1), RxMbps: 866.7, Auth: wlanapi.AuthRSNAPSK, Cipher: 4,
		},
		rssi: -51,
		table: []wlanapi.BSS{
			{BSSID: accessPoint(2), RSSI: -80, FreqMHz: 2412, IEs: beacon("other")},
			{BSSID: accessPoint(1), RSSI: -55, FreqMHz: 5180, Capability: 0x11, IEs: beacon("corp")},
		},
	}
	unmeasured, unheard := joined, joined
	unmeasured.rssiErr = errors.New("the driver does not measure it")
	unheard.table = nil
	unknown := unheard
	unknown.rssiErr = unmeasured.rssiErr
	withheldState := Observation{
		Status: StatusDetailsWithheld, Reason: withheldReason, Remediation: withheldRemediation,
	}
	for name, tt := range map[string]struct {
		link link
		err  error
		want Observation
	}{
		"connected": {link: joined, want: Observation{Status: StatusAssociated, Info: &Info{
			SSID: "corp", BSSID: "00:00:5E:00:53:01", SignalDBm: new(-51), Channel: 36, Frequency: 5180, Security: "WPA2",
			ChannelWidthMHz: new(80), RxRateMbps: new(866.7),
		}}},
		"signal from the access point's beacon": {link: unmeasured, want: Observation{
			Status: StatusAssociated, Info: &Info{
				SSID: "corp", BSSID: "00:00:5E:00:53:01", SignalDBm: new(-55), Channel: 36, Frequency: 5180, Security: "WPA2",
				ChannelWidthMHz: new(80), RxRateMbps: new(866.7),
			},
		}},
		"nothing invented without the scan table": {link: unheard, want: Observation{
			Status: StatusAssociated, Info: &Info{
				SSID: "corp", BSSID: "00:00:5E:00:53:01", SignalDBm: new(-51), Security: "WPA2", RxRateMbps: new(866.7),
			},
		}},
		"a signal nobody measured is unknown": {link: unknown, want: Observation{
			Status: StatusAssociated, Info: &Info{
				SSID: "corp", BSSID: "00:00:5E:00:53:01", Security: "WPA2", RxRateMbps: new(866.7),
			},
		}},
		"adapter gone": {err: wlanapi.ErrNoInterface, want: Observation{
			Status: StatusUnknown, Cause: CauseNoAdapter, Reason: "Windows does not have this Wi-Fi adapter now.",
		}},
		"anything else":        {err: errors.New("the RPC server is unavailable"), want: Observation{Status: StatusUnknown, Cause: CauseFailed}},
		"permission off":       {err: fmt.Errorf("read: %w", wlanapi.ErrLocationDenied), want: withheldState},
		"permission undecided": {err: wlanapi.ErrNoAnswer, want: withheldState},
		"not connected":        {err: wlanapi.ErrNotConnected, want: Observation{Status: StatusNotAssociated}},
		"service off": {err: explained(wlanapi.ErrServiceOff), want: Observation{
			Status: StatusUnknown, Cause: CauseServiceOff, Reason: "The Windows service WLAN AutoConfig is not running.",
			Remediation: "Start it in the Services app (services.msc), then try again. " +
				"On Windows Server 2022 and earlier, install the feature Wireless LAN Service first.",
		}},
	} {
		if got := observationOf(tt.link, tt.err); !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s:\n got %s\nwant %s", name, asJSON(got), asJSON(tt.want))
		}
	}
}

func asJSON(v any) string {
	text, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}
	return string(text)
}

func TestScanErrorSaysWhatIsWrong(t *testing.T) {
	t.Parallel()
	for _, err := range []error{wlanapi.ErrLocationDenied, wlanapi.ErrNoAnswer} {
		if got := scanError("Wi-Fi", err); !errors.Is(got, ErrDetailsWithheld) {
			t.Errorf("%v became %v, want ErrDetailsWithheld", err, got)
		}
	}
	off := scanError("Wi-Fi", explained(wlanapi.ErrServiceOff))
	if e, ok := apierr.As(off); !ok || !strings.Contains(e.Message, "WLAN AutoConfig") || e.Hint == "" {
		t.Errorf("service off became %v", off)
	}
	if got := scanError("Wi-Fi", wlanapi.ErrScanFailed); errors.Is(got, ErrDetailsWithheld) || got == nil {
		t.Errorf("a failed scan became %v", got)
	}
	if got := scanError("Wi-Fi", nil); got != nil {
		t.Errorf("no error became %v", got)
	}
}

func TestANetworkFromWindowsTable(t *testing.T) {
	t.Parallel()
	seen := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	n := networkFromBSS(wlanapi.BSS{
		BSSID: accessPoint(1), RSSI: -61, FreqMHz: 5180, Capability: 0x11, IEs: beacon("corp"),
	}, seen)
	if n.SSID != "corp" || n.Signal != -61 || n.Channel != 36 || n.ChannelWidth != 80 || n.HTMode != "VHT80" ||
		n.Security != "WPA2" || !n.LastSeen.Equal(seen) || n.NoiseFloor != 0 {
		t.Errorf("got %+v", *n)
	}
	bare := networkFromBSS(wlanapi.BSS{BSSID: accessPoint(1), SSID: []byte("bare"), FreqMHz: 2437}, time.Time{})
	if bare.SSID != "bare" || bare.Channel != 6 || bare.Signal != signalDbmMinimum || !bare.LastSeen.IsZero() {
		t.Errorf("without elements: %+v", *bare)
	}
}

// TestNetworksKeepTheirAge: what Windows still has from earlier is not passed off as
// heard now, and only a scan that the radio gave up falls back to it.
func TestNetworksKeepTheirAge(t *testing.T) {
	t.Parallel()
	now := time.Now()
	got := networksFrom([]wlanapi.BSS{
		{BSSID: accessPoint(1), FreqMHz: 2412, SeenAgo: time.Minute, HasSeenAgo: true},
		{BSSID: accessPoint(2), FreqMHz: 2412},
	}, now)
	if len(got) != 2 || !got[0].LastSeen.Equal(now.Add(-time.Minute)) || !got[1].LastSeen.IsZero() {
		t.Errorf("got %s", asJSON(got))
	}
	for err, want := range map[error]bool{
		wlanapi.ErrScanFailed: true, context.DeadlineExceeded: true,
		wlanapi.ErrNoAnswer: false, wlanapi.ErrLocationDenied: false, wlanapi.ErrServiceOff: false,
	} {
		if gaveUp(fmt.Errorf("wlanapi: scan: %w", err)) != want {
			t.Errorf("%v: want earlier results: %v", err, want)
		}
	}
	if err := scanError(
		"Wi-Fi",
		fmt.Errorf("%w: %w", ErrNotScanned, wlanapi.ErrScanFailed),
	); !errors.Is(
		err,
		ErrNotScanned,
	) {
		t.Errorf("scan error = %v, want ErrNotScanned", err)
	}
}

func TestConnectResult(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		err     error
		success bool
		says    string
	}{
		"joined":               {success: true, says: "Connected to corp"},
		"refused":              {err: fmt.Errorf("connect: %w", &wlanapi.ReasonError{Code: 0x48005}), says: "Windows did not connect"},
		"nothing saved":        {err: wlanapi.ErrNoProfile, says: "has not saved"},
		"no word from Windows": {err: fmt.Errorf("connect: %w", context.DeadlineExceeded), says: "did not say in time"},
	} {
		got, err := connectResult("corp", tt.err)
		if err != nil || got.Success != tt.success || !strings.Contains(got.Message, tt.says) || got.SSID != "corp" {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
	for _, err := range []error{explained(wlanapi.ErrServiceOff), wlanapi.ErrLocationDenied, wlanapi.ErrNoAnswer} {
		if got, gotErr := connectResult("corp", err); got != nil || !errors.Is(gotErr, err) {
			t.Errorf("%v became %+v, %v", err, got, gotErr)
		}
	}
}

func TestProfileXMLEscapes(t *testing.T) {
	t.Parallel()
	const ssid, password = `a&b<"c">`, `p<&>"'word`
	text, err := profileXML(ssid, password)
	if err != nil {
		t.Fatal(err)
	}
	var got wlanProfile
	if err = xml.Unmarshal([]byte(text), &got); err != nil {
		t.Fatal(err)
	}
	if got.Name != ssid || got.SSIDName != ssid || got.SSIDHex != "6126623C2263223E" ||
		got.Security.KeyMaterial != password || got.Security.Authentication != "WPA2PSK" || got.Security.Protected {
		t.Errorf("got %+v", got)
	}
}

func TestSavedNetworksListsEachOnce(t *testing.T) {
	t.Parallel()
	got := savedNetworks([]string{"corp", "home", "corp"})
	want := []SavedNetwork{{SSID: "corp", Type: "wifi"}, {SSID: "home", Type: "wifi"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// TestThisComputer: without a Wi-Fi adapter nothing is wireless, and every way in
// ends with an error rather than a crash or an empty result.
func TestThisComputer(t *testing.T) {
	t.Parallel()
	adapters, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	for _, adapter := range adapters {
		if IsWirelessInterface(adapter.Name) {
			t.Skipf("%s is a Wi-Fi adapter", adapter.Name)
		}
	}
	for _, adapter := range adapters {
		networks, scanErr := scanPlatform(adapter.Name, nil)
		if scanErr == nil || networks != nil {
			t.Errorf("scan on %s = %v, %v", adapter.Name, networks, scanErr)
		}
		t.Logf("scan on %s: %v", adapter.Name, scanErr)
		cause := CauseNoAdapter
		if errors.Is(scanErr, wlanapi.ErrServiceOff) {
			cause = CauseServiceOff
		}
		if got := observePlatform(adapter.Name, nil); got.Status != StatusUnknown || got.Cause != cause || got.Info != nil {
			t.Errorf("%s is observed as %+v, want the cause %q", adapter.Name, got, cause)
		}
		if _, connectErr := connectPlatform(adapter.Name, "corp", "made-up password"); connectErr == nil {
			t.Errorf("%s joined a network", adapter.Name)
		}
	}
	if err = forgetNetworkPlatform("corp"); err == nil {
		t.Error("a network that is not saved was forgotten")
	}
}
