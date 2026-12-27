package autotest_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

// A stage names what stopped its check by a code, and keeps the check's own
// text for an error that has none.
func TestAStageNamesWhatStoppedItsCheck(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		err  error
		want autotest.Cause
	}{
		{&dhcp.InterfaceError{Message: "no lease file found", Kind: dhcp.KindNoLease}, autotest.CauseNoLease},
		{&dhcp.InterfaceError{Message: "interface not found: x", Kind: dhcp.KindMissing}, autotest.CauseInterfaceMissing},
		{&dhcp.InterfaceError{Message: "failed to list interfaces"}, ""},
		{&net.DNSError{Err: "no such host", Name: "x.example", IsNotFound: true}, autotest.CauseNameNotFound},
		{&net.DNSError{Err: "i/o timeout", Name: "x.example", IsTimeout: true}, autotest.CauseTimeout},
		{&net.DNSError{Err: "server misbehaving", Name: "x.example"}, ""},
		{fmt.Errorf("probe: %w", context.DeadlineExceeded), autotest.CauseTimeout},
		{gateway.ErrNoReply, autotest.CauseTimeout},
		{gateway.ErrNoPinger, autotest.CauseNotPermitted},
		{fmt.Errorf("open socket: %w", syscall.EACCES), autotest.CauseNotPermitted},
		{gateway.ErrBadAddress, autotest.CauseAddressInvalid},
		{errors.New("something else"), ""},
	} {
		stage := autotest.LinkStage(func(string) (*netif.LinkStatus, error) { return nil, tt.err })
		got := stage.Run(t.Context(), "eth0", autotest.Spec{})
		assert.Equal(t, tt.want, got.Cause, "%v", tt.err)
		assert.Equal(t, tt.err.Error(), got.Message)
	}
}

// The DNS and gateway testers hand their answers on as results, which carry
// the error too.
func TestAResultHandsItsErrorOn(t *testing.T) {
	t.Parallel()
	notFound := &net.DNSError{Err: "no such host", Name: "x.example", IsNotFound: true}
	got := autotest.DNSStage(func(context.Context) *dns.TestResult {
		return &dns.TestResult{Forward: &dns.LookupResult{
			Outcome: dns.OutcomeNoRecord, Error: notFound.Error(), Err: notFound,
		}}
	}).Run(t.Context(), "eth0", autotest.Spec{})
	assert.Equal(t, autotest.CauseNameNotFound, got.Cause)
	assert.Equal(t, notFound.Error(), got.Message)

	got = autotest.GatewayStage(func(context.Context) *gateway.PingStats {
		return &gateway.PingStats{Gateway: "192.0.2.1", Results: []gateway.PingResult{
			{Error: gateway.ErrNoReply.Error(), Err: gateway.ErrNoReply},
		}}
	}).Run(t.Context(), "eth0", autotest.Spec{})
	assert.Equal(t, autotest.CauseTimeout, got.Cause)
}

// The tester itself fills both.
func TestALookupKeepsItsError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res := dns.NewTester("192.0.2.53", "x.example", dns.Thresholds{}).ForwardLookup(ctx, "x.example")
	assert.Equal(t, res.Error, fmt.Sprint(res.Err))
}

// Hidden Wi-Fi details lead to a setting of this system, not of another one.
func TestHiddenWiFiDetailsNameThisSystemsSetting(t *testing.T) {
	t.Parallel()
	want := autotest.CauseLocationServices
	if runtime.GOOS == "windows" {
		want = autotest.CauseWindowsLocation
	}
	got := autotest.WiFiStage(wifiLink(wifi.Observation{Status: wifi.StatusDetailsWithheld}, nil, nil)).
		Run(t.Context(), "eth0", autotest.Spec{})
	assert.Equal(t, want, got.Cause)
}
