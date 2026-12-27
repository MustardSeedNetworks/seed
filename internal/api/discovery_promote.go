package api

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/promote"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/polling"
	"github.com/MustardSeedNetworks/seed/internal/polling/targets"
	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

// promoteDiscoveredDevices turns the devices the last sweep found answering
// SNMP into polling targets, so the topology is built from what discovery saw
// rather than from a list typed in by hand (seed#2692).
//
// It only ever adds: an address that already has a target on this network, or one of
// the operator's, is left alone, enabled or disabled. Like the
// learner it runs after a sweep, because the sweep's result is its whole
// input, and it is best-effort — a promotion that cannot write must not make
// a scan look failed.
func (s *Server) promoteDiscoveredDevices(
	ctx context.Context, discovered []*discovery.DiscoveredDevice,
) {
	if s.pollingTargets == nil || s.persistence() == nil || s.where == nil {
		return
	}
	logger := logging.FromContext(ctx)
	here := s.where.SweptHere()
	if here.Prefix == "" {
		logger.DebugContext(ctx, "Discovered devices not promoted, as the network is not known")
		return
	}
	discovered = slices.DeleteFunc(slices.Clone(discovered), func(device *discovery.DiscoveredDevice) bool {
		return device == nil || !s.where.HasAddress(device)
	})
	if len(discovered) == 0 {
		return
	}
	var heard []targets.Heard
	for _, device := range discovered {
		if device.MAC != "" {
			heard = append(heard, targets.Heard{Address: device.IP, MAC: device.MAC})
		}
	}
	devices := promotionViews(discovered)

	clientID, err := discovery.SingleClientID(ctx, app.NewClientIDLister(s.persistence()))
	if err != nil {
		logger.WarnContext(ctx, "Discovered devices not promoted to polling targets",
			"error", err)
		return
	}

	candidates := make([]*polling.Target, 0, len(devices))
	for _, target := range promote.Targets(devices) {
		candidates = append(candidates, &polling.Target{
			ClientID:      clientID,
			Name:          target.Name,
			IPAddress:     target.IP,
			SNMPVersion:   target.SNMPVersion,
			CredentialsID: target.CredentialID,
			Enabled:       true,
		})
	}

	promoted, err := s.pollingTargets.CreateMissing(ctx, clientID, polling.Network(here), heard, candidates)
	s.promotionHeld.Store(int64(promoted.PastLimit))
	var limitErr targets.LimitError
	switch {
	case err == nil:
	case errors.As(err, &limitErr):
		// Expected below Pro on any estate larger than the licence, and every
		// sweep finds it again, so it is not a warning.
		logger.InfoContext(ctx, "Discovered devices past the licence's polling-target limit not promoted",
			"limit", limitErr.Limit, "addresses", promoted.PastLimit, "error", err)
	default:
		logger.WarnContext(ctx, "Some discovered devices could not be promoted",
			"error", err)
	}
	for _, target := range promoted.Created {
		logger.InfoContext(ctx, "Polling target added", "target_id", target.ID, "address", target.IPAddress,
			"by", "scan", "network", here.Prefix, "gateway", here.GatewayMAC)
	}
	// The live poller reads its target list once and reloads when the
	// list changes, exactly as the create handler does. Without this the
	// promoted targets sit in the table until the next restart, and the
	// topology the promotion exists to fill stays empty.
	if len(promoted.Created) > 0 || promoted.Settled > 0 {
		s.reloadSNMPPoller(ctx)
	}
}

// promotionViews reduces the discovered devices to what a polling target
// needs, skipping every device no SNMP credential answered.
//
// Both SNMP paths are read because both run: the profiler's own probe fills
// Profile.SNMPInfo, and the MIB collection that follows it fills SNMPData.
// Reading only one would promote nothing on a sweep that took the other.
func promotionViews(devices []*discovery.DiscoveredDevice) []promote.Device {
	views := make([]promote.Device, 0, len(devices))
	for _, device := range devices {
		if device == nil || device.IP == "" {
			continue
		}
		cred := deviceCredential(device)
		if cred.ID == "" {
			continue
		}
		views = append(views, promote.Device{
			IP:         device.IP,
			Name:       deviceName(device),
			Credential: cred,
		})
	}
	return views
}

// deviceCredential returns the credential this device answered, from whichever
// SNMP exchange reached it.
func deviceCredential(device *discovery.DiscoveredDevice) snmp.CredentialRef {
	if device.SNMPData != nil && device.SNMPData.Credential.ID != "" {
		return device.SNMPData.Credential
	}
	if device.Profile != nil && device.Profile.SNMPInfo != nil {
		return device.Profile.SNMPInfo.Credential
	}
	return snmp.CredentialRef{}
}

// deviceName is the name the operator will recognise in the target list. A
// device SNMP answered has a sysName; the rest is what the UI already shows.
func deviceName(device *discovery.DiscoveredDevice) string {
	if device.SNMPData != nil && device.SNMPData.System != nil &&
		device.SNMPData.System.SysName != "" {
		return device.SNMPData.System.SysName
	}
	if device.Profile != nil && device.Profile.SNMPInfo != nil &&
		device.Profile.SNMPInfo.SysName != "" {
		return device.Profile.SNMPInfo.SysName
	}
	if device.DisplayName != "" {
		return device.DisplayName
	}
	return device.Hostname
}

// afterSweepTimeout bounds the work the sweep observer does with a sweep's
// result: target-list reads and writes, ARP-binding reads, alert writes.
const afterSweepTimeout = 30 * time.Second

// afterSweep is the one observer the discovery service calls when a sweep
// finishes. Every consumer reads the same result, and the service holds a
// single observer.
//
// A sweep runs until its own deadline on any real network, so the context it
// hands over has usually expired. The consumers get a budget of their own,
// keeping only the sweep's logging values (seed#3540).
func (s *Server) afterSweep(sweepCtx context.Context, discovered []*discovery.DiscoveredDevice) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(sweepCtx), afterSweepTimeout)
	defer cancel()
	s.learnTargetNetworks(ctx, discovered)
	s.noteSweepEvidence(discovered)
	s.promoteDiscoveredDevices(ctx, discovered)
	s.alertExhaustedScopes(ctx, discovered)
	s.detectProblems(ctx, discovered)
	s.checkDeviceAuthorizations(ctx, discovered)
}

// checkDeviceAuthorizations raises an anomaly for each device in the sweep an
// operator classed unauthorized or flagged, and resolves the ones that ended.
func (s *Server) checkDeviceAuthorizations(ctx context.Context, discovered []*discovery.DiscoveredDevice) {
	if s.deviceAuth == nil {
		return
	}
	if err := s.deviceAuth.Sweep(ctx, discovered, time.Now()); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "device authorization check after sweep failed", "error", err)
	}
}

// detectProblems runs problem detection over the sweep, which is what opens
// and resolves wired anomalies between operator-requested scans.
func (s *Server) detectProblems(ctx context.Context, discovered []*discovery.DiscoveredDevice) {
	if s.problemDet == nil {
		return
	}
	if _, err := s.problemDet.Scan(ctx, discovered); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "problem detection after sweep failed", "error", err)
	}
	if s.wiredProducer == nil {
		return
	}
	s.wiredProducer.ResolveEndedSNMP(ctx, discovered, hostGateway())
	if s.deviceDisc != nil {
		s.wiredProducer.ResolveEndedDuplicates(ctx, func() (map[string][]string, bool) {
			return s.deviceDisc.IPConflicts(), s.deviceDisc.LastConflictProbe().Unavailable == ""
		})
	}
}
