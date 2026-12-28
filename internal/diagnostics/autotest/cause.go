package autotest

import (
	"context"
	"errors"
	"net"
	"os"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

// Cause is what stopped a check, as a code: the page and the printed result
// word it in the reader's language. An error that has none is told by its
// message alone, which is in whatever language its source writes.
type Cause string

// Causes.
const (
	CauseTimeout          Cause = "timeout"
	CauseNotPermitted     Cause = "notPermitted"
	CauseNameNotFound     Cause = "nameNotFound"
	CauseNoLease          Cause = "noLease"
	CauseInterfaceMissing Cause = "interfaceMissing"
	CauseAddressInvalid   Cause = "addressInvalid"
	CauseLocationServices Cause = "locationServices"
	CauseWindowsLocation  Cause = "windowsLocation"
	CauseWiFiServiceOff   Cause = "wifiServiceOff"
	CauseWiFiNoAdapter    Cause = "wifiNoAdapter"
	CauseWiFiFailed       Cause = "wifiFailed"
)

// unreadWiFi is the cause of a Wi-Fi connection that the system could not be asked about.
func unreadWiFi(cause wifi.Cause) Cause {
	switch cause {
	case wifi.CauseServiceOff:
		return CauseWiFiServiceOff
	case wifi.CauseNoAdapter:
		return CauseWiFiNoAdapter
	case wifi.CauseFailed:
	}
	return CauseWiFiFailed
}

// withheldBy names the setting that hides Wi-Fi details on a system.
func withheldBy(goos string) Cause {
	if goos == "windows" {
		return CauseWindowsLocation
	}
	return CauseLocationServices
}

// causeOf is the cause of a check's error, or empty for one that has no code.
func causeOf(err error) Cause {
	lease, isLease := errors.AsType[*dhcp.InterfaceError](err)
	lookup, isLookup := errors.AsType[*net.DNSError](err)
	network, isNetwork := errors.AsType[net.Error](err)
	switch {
	case isLease && lease.Kind == dhcp.KindMissing:
		return CauseInterfaceMissing
	case isLease && lease.Kind == dhcp.KindNoLease:
		return CauseNoLease
	case isLookup && lookup.IsNotFound:
		return CauseNameNotFound
	case errors.Is(err, gateway.ErrNoReply), errors.Is(err, context.DeadlineExceeded), isNetwork && network.Timeout():
		return CauseTimeout
	case errors.Is(err, gateway.ErrNoPinger), errors.Is(err, os.ErrPermission):
		return CauseNotPermitted
	case errors.Is(err, gateway.ErrBadAddress):
		return CauseAddressInvalid
	}
	return ""
}

// explain records err as what stopped the stage's check.
func (r *StageReport) explain(err error) {
	if err != nil {
		r.Message, r.Cause = err.Error(), causeOf(err)
	}
}

// failed is a stage whose check returned err.
func failed(outcome Outcome, reason Reason, err error) StageReport {
	r := StageReport{Outcome: outcome, Reason: reason}
	r.explain(err)
	return r
}
