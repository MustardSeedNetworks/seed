//go:build linux

package wifi

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/foundation/pkg/dot11"
	"github.com/MustardSeedNetworks/foundation/pkg/nl80211"
	"github.com/mdlayher/wifi"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/wifi/protection"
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
	networks := make([]*ScannedNetwork, 0, len(found))
	for _, b := range found {
		networks = append(networks, networkFromBSS(b, now))
	}

	// Survey noise is per channel and most drivers report it only for the one
	// the radio is tuned to; elsewhere NoiseFloor stays 0, never a guess.
	// foundation's nl80211 has no survey, so this read stays on mdlayher/wifi.
	if surveys, surveyErr := surveyInfo(ifi); surveyErr == nil {
		applySurveyNoise(networks, surveys)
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

// networkFromBSS reads one kernel scan entry. The probe response's elements
// are preferred; a BSS the kernel kept only a beacon for falls back to it.
func networkFromBSS(b nl80211.BSS, seen time.Time) *ScannedNetwork {
	ies := b.IEs
	if len(ies) == 0 {
		ies = b.BeaconIEs
	}
	bss := dot11.ParseBSS(ies, b.Capability, b.FreqMHz)

	channel := bss.Channel
	if channel == 0 {
		// 5 and 6 GHz beacons carry no DS Parameter Set element, and an AP
		// may omit HT Operation too; the scan frequency names the channel.
		_, channel = dot11.BandAndChannel(b.FreqMHz)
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

	return &ScannedNetwork{
		SSID:               bss.SSID,
		BSSID:              strings.ToUpper(b.BSSID.String()),
		Signal:             signal,
		Channel:            channel,
		Frequency:          b.FreqMHz,
		Security:           protection.Classify(bss.Protection).String(),
		ChannelWidth:       bss.ChannelWidthMHz,
		HTMode:             htModeFor(bss.Standard, bss.ChannelWidthMHz),
		IsDFS:              isDFSFrequency(b.FreqMHz),
		LastSeen:           seen,
		Hidden:             bss.Hidden,
		Standard:           bss.Standard.String(),
		CountryCode:        bss.CountryCode,
		PMFRequired:        bss.Protection.PMFRequired,
		WPSEnabled:         bss.WPSEnabled,
		RRMNeighbor:        bss.RRMEnabled,
		BTMSupported:       bss.BTMSupported,
		FTSupported:        bss.FTSupported,
		HasBSSLoad:         bss.HasBSSLoad,
		ChannelUtil:        int(bss.ChannelUtilization),
		AdvertisedStations: bss.StationCount,
	}
}

// htModeFor names the PHY and width in the vocabulary detectChannelWidth and
// the discovery bridge parse (HT40, VHT80, HE20, EHT320). Pre-HT PHYs have none.
func htModeFor(standard dot11.Standard, width int) string {
	var phy string
	switch standard {
	case dot11.Standard80211n:
		phy = "HT"
	case dot11.Standard80211ac:
		phy = "VHT"
	case dot11.Standard80211ax:
		phy = "HE"
	case dot11.Standard80211be:
		phy = "EHT"
	case dot11.StandardUnknown, dot11.Standard80211a, dot11.Standard80211b, dot11.Standard80211g:
		return ""
	}
	return fmt.Sprintf("%s%d", phy, width)
}

// isDFSFrequency reports the 5 GHz U-NII-2A and U-NII-2C ranges, where an AP
// must vacate a channel on detecting radar.
func isDFSFrequency(freq int) bool {
	return (freq >= 5250 && freq <= 5350) || (freq >= 5470 && freq <= 5725)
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
