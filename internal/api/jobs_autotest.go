package api

// jobs_autotest.go registers AutoTest (P-E1) as a job kind: the link, Wi-Fi, cable,
// DHCP, DNS, gateway, VLAN and internet checks run in turn on the selected
// interface and come back as one verdict with every stage's answer. It is a
// job because the run takes seconds, and the runner already gives a caller the
// handle, the progress and the cancel. Every completed run is kept as a record
// (P-E2) before the job reports it.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/cable"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/gateway"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
	"github.com/MustardSeedNetworks/seed/internal/wifi"
)

// autotestJobKind is the registered kind name for an AutoTest run.
const autotestJobKind = "autotest"

// newAutotestHandler returns the job Handler for the kind. iface names the
// interface a run checks, and approved refuses it when no administrator
// approved it; stages are the checks bound to it; store keeps the
// finished run and finds the earlier run of the same label it re-tests. A run
// that cannot be kept fails, rather than handing back a record id that does
// not exist.
func newAutotestHandler(
	iface func() string, approved func(string) error, stages []autotest.Stage, store autotest.Store,
) jobs.Handler {
	return func(ctx context.Context, params any, report func(float64)) (any, error) {
		var req autotest.Spec
		if raw, ok := params.(json.RawMessage); ok && len(raw) > 0 {
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&req); err != nil {
				return nil, fmt.Errorf("invalid autotest params: %w", err)
			}
		}
		if err := req.Validate(); err != nil {
			return nil, fmt.Errorf("invalid autotest params: %w", err)
		}
		name := iface()
		if err := approved(name); err != nil {
			return nil, err
		}
		res := autotest.Run(ctx, name, req, stages, report)
		if res.Labelled() {
			prev, err := store.LatestForLabel(ctx, res.JackLabel, res.AssetTag)
			switch {
			case err == nil:
				res.PreviousID = prev.ID
			case !errors.Is(err, autotest.ErrNotFound):
				return nil, fmt.Errorf("find the previous autotest result: %w", err)
			}
		}
		if err := store.Insert(ctx, res); err != nil {
			return nil, fmt.Errorf("keep autotest result: %w", err)
		}
		return res, nil
	}
}

// autotestStages binds each stage to the tester the matching per-check page
// uses, so a stage and its page cannot disagree about the same port.
func (s *Server) autotestStages() []autotest.Stage {
	readLink := func(iface string) (*netif.LinkStatus, error) {
		if err := s.netManager().RefreshInterfaces(); err != nil {
			return nil, err
		}
		return s.netManager().GetLinkStatus(iface)
	}
	return []autotest.Stage{
		autotest.LinkStage(readLink),
		autotest.WiFiStage(autotest.WiFiLink{
			Wireless: wifi.IsWirelessInterface,
			Observe:  s.wifiManager().ObserveInterface,
			Scan:     s.autotestWiFiScan,
			Thresholds: func() autotest.WiFiThresholds {
				s.config.RLock()
				defer s.config.RUnlock()
				sig := s.config.Thresholds.WiFi.Signal
				return autotest.WiFiThresholds{Warning: sig.Warning, Critical: sig.Critical}
			},
		}),
		autotest.CableStage(readLink, func() *cable.TestResult { return s.cableTester().Test() }),
		autotest.DHCPStage(readLink, dhcp.CurrentLease),
		autotest.DNSStage(func(ctx context.Context) *dns.TestResult { return s.dnsTester().Test(ctx) }),
		autotest.GatewayStage(func(ctx context.Context) *gateway.PingStats { return s.gatewayTester().Test(ctx) }),
		autotest.VLANStage(s.getVLANsFromDiscovery),
		autotest.InternetStage(s.autotestInternetTargets, autotest.PingHost),
	}
}

// scanOverlap is how much earlier than this scan an access point may have been heard:
// the operating system can end it with one that was running already.
const scanOverlap = 5 * time.Second

var errNotCompared = errors.New(
	"the access points could not be compared: the system does not say that any of them was heard just now")

// autotestWiFiScan scans from the radio under test through the same use-case
// the Wi-Fi scan page calls, so an unavailable scanner reads as the same error. An
// access point that this scan did not hear is no advice, so it is left out; with none
// left, nothing was compared.
func (s *Server) autotestWiFiScan(iface string) ([]*wifi.ScannedNetwork, error) {
	begun := time.Now()
	res := s.wifiManagement.Scan(iface)
	if !res.Available || res.Error != "" {
		return nil, errors.New(res.Error)
	}
	if res.Old {
		return nil, wifi.ErrNotScanned
	}
	found := len(res.Networks) > 0
	heard := slices.DeleteFunc(res.Networks, func(n *wifi.ScannedNetwork) bool {
		return n.LastSeen.Before(begun.Add(-scanOverlap))
	})
	if found && len(heard) == 0 {
		return nil, errNotCompared
	}
	return heard, nil
}

// autotestInternetTargets returns the enabled ping targets of the
// health-check settings: the hosts the operator already chose to prove
// internet reachability with.
func (s *Server) autotestInternetTargets(ctx context.Context) ([]autotest.Target, error) {
	st, err := s.healthSettings.Get(ctx)
	if err != nil {
		return nil, fmt.Errorf("health-check settings: %w", err)
	}
	var targets []autotest.Target
	for _, t := range st.Endpoints.PingTargets {
		if t.Enabled {
			targets = append(targets, autotest.Target{Name: t.Name, Host: t.Host})
		}
	}
	return targets, nil
}

// registerAutotestKind registers the kind on the selected interface.
func (s *Server) registerAutotestKind() {
	handler := newAutotestHandler(
		func() string { return s.netManager().GetCurrentInterface() },
		s.interfaceGate(actionAutotest),
		s.autotestStages(),
		s.autotestResults,
	)
	if err := s.jobsRunner().Register(autotestJobKind, handler); err != nil {
		logging.GetLogger().Error("failed to register autotest job kind", "error", err)
	}
}
