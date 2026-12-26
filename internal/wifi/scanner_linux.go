//go:build linux

package wifi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/nl80211"
	"github.com/mdlayher/wifi"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// scanTimeout bounds one triggered scan; a scan across 2.4 and 5 GHz takes a
// few seconds, a stuck wireless stack must not hang the caller. Reading the
// table gets its own, shorter budget so a scan that used all of scanTimeout
// still returns the last results.
const (
	scanTimeout = 30 * time.Second
	readTimeout = 5 * time.Second
)

const (
	mBmPerDBm            = 100
	signalPercentMaximum = 100
	signalDbmRange       = 70
	signalDbmMinimum     = -100
)

// scanPlatform triggers an nl80211 scan and reads the kernel's BSS table with
// each entry's raw information elements, which dot11 decodes into the fields
// the Wi-Fi anomaly rules read (ADR-0030: the nmcli and iw text it replaces
// carried none of them beyond the security suite).
func scanPlatform(iface string, _ Helper) ([]*ScannedNetwork, error) {
	client, err := nl80211.Dial()
	if err != nil {
		return nil, fmt.Errorf("open nl80211: %w", err)
	}
	defer client.Close()

	ifi, err := scanInterface(client, iface)
	if err != nil {
		return nil, err
	}

	// Triggering needs CAP_NET_ADMIN, and waits out a scan another process
	// (usually wpa_supplicant) already started. The kernel table still holds
	// the most recent scan's results when either stops us, so read those.
	scanCtx, cancelScan := context.WithTimeout(context.Background(), scanTimeout)
	scanErr := client.TriggerScan(scanCtx, ifi.Index)
	cancelScan()
	switch {
	case scanErr == nil:
	case errors.Is(scanErr, os.ErrPermission),
		errors.Is(scanErr, context.DeadlineExceeded), errors.Is(scanErr, os.ErrDeadlineExceeded):
		logging.GetLogger().Debug("wifi scan not triggered; reading the last results",
			"interface", iface, "error", scanErr)
	default:
		return nil, fmt.Errorf("trigger scan on %s: %w", iface, scanErr)
	}

	readCtx, cancelRead := context.WithTimeout(context.Background(), readTimeout)
	defer cancelRead()
	found, err := client.ScanResults(readCtx, ifi.Index)
	if err != nil {
		return nil, fmt.Errorf("read scan results on %s: %w", iface, err)
	}
	now := time.Now()
	networks := networksFrom(found, now)

	// Survey noise is per channel and most drivers report it only for the one
	// the radio is tuned to; elsewhere NoiseFloor stays 0, never a guess.
	// roots' nl80211 has no survey, so this read stays on mdlayher/wifi.
	if surveys, surveyErr := surveyInfo(ifi); surveyErr == nil {
		applySurveyNoise(networks, surveys)
	}
	if scanErr != nil {
		return networks, fmt.Errorf("%w on %s: %w", ErrNotScanned, iface, scanErr)
	}
	return networks, nil
}

func scanInterface(client *nl80211.Client, name string) (nl80211.Interface, error) {
	ctx, cancel := context.WithTimeout(context.Background(), readTimeout)
	defer cancel()
	interfaces, err := client.Interfaces(ctx)
	if err != nil {
		return nl80211.Interface{}, fmt.Errorf("list wireless interfaces: %w", err)
	}
	for _, ifi := range interfaces {
		if ifi.Name == name {
			return ifi, nil
		}
	}
	return nl80211.Interface{}, fmt.Errorf("%s is not a wireless interface", name)
}

func surveyInfo(ifi nl80211.Interface) ([]*wifi.SurveyInfo, error) {
	client, err := wifi.New()
	if err != nil {
		return nil, err
	}
	defer client.Close()
	survey := &wifi.Interface{Index: int(ifi.Index), Name: ifi.Name}
	if netIfi, lookupErr := net.InterfaceByName(ifi.Name); lookupErr == nil {
		survey.HardwareAddr = netIfi.HardwareAddr
	}
	return client.SurveyInfo(survey)
}

// networksFrom reads the kernel's scan table at now, each network with when it
// was last heard, or no time if the kernel does not say.
func networksFrom(found []nl80211.BSS, now time.Time) []*ScannedNetwork {
	networks := make([]*ScannedNetwork, 0, len(found))
	for _, b := range found {
		var seen time.Time
		if b.HasSeenAgo {
			seen = now.Add(-b.SeenAgo)
		}
		networks = append(networks, networkFromBSS(b, seen))
	}
	return networks
}

// networkFromBSS reads one kernel scan entry. The probe response's elements
// are preferred; a BSS the kernel kept only a beacon for falls back to it.
func networkFromBSS(b nl80211.BSS, seen time.Time) *ScannedNetwork {
	ies := b.IEs
	if len(ies) == 0 {
		ies = b.BeaconIEs
	}
	// A BSS with no signal attribute ranks weakest, not strongest.
	signal := signalDbmMinimum
	switch {
	case b.HasSignalMBm:
		signal = int(b.SignalMBm) / mBmPerDBm
	case b.HasSignalUnspec:
		// Only a few full-MAC drivers report an unspecified 0-100 figure.
		signal = percentToDbm(int(b.SignalUnspec))
	}

	return networkFrom(heard{
		bssid: b.BSSID, signal: signal, freqMHz: b.FreqMHz, capability: b.Capability, elements: ies, seen: seen,
	})
}

func applySurveyNoise(networks []*ScannedNetwork, surveys []*wifi.SurveyInfo) {
	noise := make(map[int]int, len(surveys))
	for _, s := range surveys {
		if s.Noise != 0 {
			noise[s.Frequency] = s.Noise
		}
	}
	for _, n := range networks {
		if floor, ok := noise[n.Frequency]; ok {
			n.NoiseFloor = floor
			n.SNR = n.Signal - floor
		}
	}
}

// percentToDbm maps a 0-100 signal figure linearly onto -100..-30 dBm.
func percentToDbm(percent int) int {
	return signalDbmMinimum + (percent * signalDbmRange / signalPercentMaximum)
}
