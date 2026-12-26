//go:build linux || windows

package wifi

import (
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/dot11"

	"github.com/MustardSeedNetworks/seed/internal/wifi/protection"
)

// signalDbmMinimum also stands for a signal that nobody measured: such an access point
// ranks weakest, not strongest.
const signalDbmMinimum = -100

// heard is one access point in the operating system's scan table.
type heard struct {
	bssid      net.HardwareAddr
	signal     int // dBm
	freqMHz    int
	capability uint16
	elements   []byte
	seen       time.Time
}

// measured treats 0 dBm as what it is on a real link: a value that nobody filled in.
func measured(dbm int) *int {
	if dbm == 0 {
		return nil
	}
	return &dbm
}

// networkFrom decodes what the access point says about itself.
func networkFrom(h heard) *ScannedNetwork {
	bss := dot11.ParseBSS(h.elements, h.capability, h.freqMHz)
	channel := bss.Channel
	if channel == 0 {
		// 5 and 6 GHz beacons carry no DS Parameter Set element, and an AP
		// may omit HT Operation too; the scan frequency names the channel.
		_, channel = dot11.BandAndChannel(h.freqMHz)
	}
	return &ScannedNetwork{
		SSID:               bss.SSID,
		BSSID:              strings.ToUpper(h.bssid.String()),
		Signal:             h.signal,
		Channel:            channel,
		Frequency:          h.freqMHz,
		Security:           protection.Classify(bss.Protection).String(),
		ChannelWidth:       bss.ChannelWidthMHz,
		HTMode:             htModeFor(bss.Standard, bss.ChannelWidthMHz),
		IsDFS:              isDFSFrequency(h.freqMHz),
		LastSeen:           h.seen,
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
