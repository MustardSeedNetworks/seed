package autotest

import (
	"context"
	"runtime"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

// Wi-Fi stage limits. SNR below snrWarnDB leaves little margin for a busy
// channel; below snrFailDB the link cannot hold its higher rates. A BSS of the
// same network strongerBSSMarginDB above the joined one means the client is
// holding on to an access point it should have roamed from.
const (
	snrWarnDB           = 25
	snrFailDB           = 15
	strongerBSSMarginDB = 10
)

// WiFiThresholds are the signal levels in dBm at or below which the Wi-Fi
// stage warns and fails: the operator's Wi-Fi signal thresholds.
type WiFiThresholds struct {
	Warning  int
	Critical int
}

// WiFiLink is what the Wi-Fi stage reads: whether an interface is a Wi-Fi
// radio, its association, the networks it hears, and the signal thresholds.
type WiFiLink struct {
	Wireless   func(iface string) bool
	Observe    func(iface string) wifi.Observation
	Scan       func(iface string) ([]*wifi.ScannedNetwork, error)
	Thresholds func() WiFiThresholds
}

// WiFiStage grades the link of a wireless interface: its signal and SNR, then
// whether a faster band or a stronger access point of the same network is in
// reach. A wired interface skips it. A failed scan leaves the link's own
// grade standing, with the scan's error as the message.
func WiFiStage(link WiFiLink) Stage {
	return Stage{Name: StageWiFi, Run: func(_ context.Context, iface string, _ Spec) StageReport {
		if !link.Wireless(iface) {
			return StageReport{Outcome: OutcomeSkipped, Reason: ReasonWired}
		}
		obs := link.Observe(iface)
		switch obs.Status {
		case wifi.StatusNotAssociated:
			return StageReport{Outcome: OutcomeFail, Reason: ReasonNotAssociated}
		case wifi.StatusDetailsWithheld:
			return StageReport{
				Outcome: OutcomeUnknown, Reason: ReasonWithheld, Message: obs.Reason, Cause: withheldBy(runtime.GOOS),
			}
		case wifi.StatusUnknown:
			return StageReport{
				Outcome: OutcomeUnknown, Reason: ReasonError, Message: obs.Reason, Cause: unreadWiFi(obs.Cause),
			}
		case wifi.StatusAssociated:
		}
		th := link.Thresholds()
		r := gradeWiFiLink(obs.Info, th)
		if obs.Info.SignalDBm == nil {
			return r // nothing to compare the neighbours with
		}
		nets, err := link.Scan(iface)
		if err != nil {
			r.explain(err)
			return r
		}
		if r.Outcome == OutcomePass {
			r.Outcome, r.Reason = gradeWiFiNeighbours(obs.Info, nets, th)
		}
		return r
	}}
}

func gradeWiFiLink(info *wifi.Info, th WiFiThresholds) StageReport {
	r := StageReport{Outcome: OutcomePass, Reason: ReasonOK, Readings: []Reading{
		{Label: "ssid", Value: info.SSID},
		{Label: "bssid", Value: info.BSSID},
	}}
	if info.SignalDBm != nil {
		r.Readings = append(r.Readings, Reading{Label: "signal", Value: strconv.Itoa(*info.SignalDBm) + " dBm"})
	}
	snr, haveSNR := info.SNR()
	if haveSNR {
		r.Readings = append(r.Readings, Reading{Label: "snr", Value: strconv.Itoa(snr) + " dB"})
	}
	r.Readings = append(r.Readings, Reading{Label: "band", Value: info.Band()})
	if info.Channel != 0 {
		r.Readings = append(r.Readings, Reading{Label: "channel", Value: strconv.Itoa(info.Channel)})
	}
	if info.TxRateMbps != nil {
		r.Readings = append(
			r.Readings,
			Reading{Label: "txRate", Value: strconv.FormatFloat(*info.TxRateMbps, 'f', -1, 64) + " Mbps"},
		)
	}
	r.Readings = compact(r.Readings)

	switch {
	case info.SignalDBm == nil:
		r.Outcome, r.Reason = OutcomeUnknown, ReasonSignalUnknown
	case *info.SignalDBm <= th.Critical:
		r.Outcome, r.Reason = OutcomeFail, ReasonWeakSignal
	case haveSNR && snr < snrFailDB:
		r.Outcome, r.Reason = OutcomeFail, ReasonLowSNR
	case *info.SignalDBm <= th.Warning:
		r.Outcome, r.Reason = OutcomeWarn, ReasonWeakSignal
	case haveSNR && snr < snrWarnDB:
		r.Outcome, r.Reason = OutcomeWarn, ReasonLowSNR
	}
	return r
}

// gradeWiFiNeighbours compares the joined BSS with the others of its network
// in the scan. A usable BSS is one above the warning threshold: a faster band
// the client could not hold is no advice. A hidden network has no name to
// match, and the scanners spell a BSSID in either case. The link's signal is known.
func gradeWiFiNeighbours(info *wifi.Info, nets []*wifi.ScannedNetwork, th WiFiThresholds) (Outcome, Reason) {
	if info.SSID == "" {
		return OutcomePass, ReasonOK
	}
	joinedBand := info.Band()
	slower := false
	for _, n := range nets {
		if n.SSID != info.SSID || strings.EqualFold(n.BSSID, info.BSSID) || n.Signal <= th.Warning {
			continue
		}
		if n.Signal >= *info.SignalDBm+strongerBSSMarginDB {
			return OutcomeWarn, ReasonStrongerBSS
		}
		if joinedBand == wifi.Band24GHz {
			if band := wifi.BandOf(n.Frequency); band == wifi.Band5GHz || band == wifi.Band6GHz {
				slower = true
			}
		}
	}
	if slower {
		return OutcomeWarn, ReasonSlowerBand
	}
	return OutcomePass, ReasonOK
}
