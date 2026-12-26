package api

// jobs_vuln.go registers the vulnerability scan as a unified job kind
// (ADR-0005), the first discovery-coupled long-op on the runner. It is a thin
// wrapper over the public scanner + device-registry methods (both ctx-aware)
// behind an interface seam. It is the only way to start a scan: the legacy
// POST /security/vulnerabilities/scan was retired with #2960, because the UI
// and the handler had drifted onto two request shapes.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"

	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/discovery/vuln"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
	"github.com/MustardSeedNetworks/seed/internal/validation"
)

const (
	// vulnScanJobKind is the registered kind name for a vulnerability scan.
	vulnScanJobKind = "vuln-scan"
	// vulnScanFeature is the licence feature the scan is sold under (Pro,
	// LICENSE_STRATEGY §2).
	vulnScanFeature = "compliance_advanced"
)

// VulnScanRequest is the job params for a vulnerability scan. An empty IP scans
// every discovered device; a set IP scans just that one.
type VulnScanRequest struct {
	IP string `json:"ip,omitempty"`
}

// VulnScanJobResult is the job Result for a vulnerability scan: the aggregated
// per-device vulnerabilities plus how many devices were scanned and how many
// failed (surfaced, not silently dropped, unlike the legacy log-and-continue).
type VulnScanJobResult struct {
	Results []*discovery.DeviceVulnerabilities `json:"results"`
	Count   int                                `json:"count"`
	Scanned int                                `json:"scanned"`
	Failed  int                                `json:"failed"`
}

// vulnScanService is the slice of behaviour the vuln-scan kind needs:
// enumerate target devices, scan one (ctx-aware), and read aggregated results.
// The Server adapts its scanner + device registry into this seam, which also
// keeps the kind unit-testable without the real discovery services.
type vulnScanService interface {
	Devices(targetIP string) []*discovery.DiscoveredDevice
	ScanDevice(ctx context.Context, device *discovery.DiscoveredDevice) (*discovery.DeviceVulnerabilities, error)
	Results() []*discovery.DeviceVulnerabilities
}

// newVulnScanHandler returns the job Handler for the "vuln-scan" kind. It scans
// each target device in turn, reports per-device progress onto the job, and
// returns the aggregated results. Per-device errors are counted (not fatal) so
// one offline device does not fail the whole scan; a scan where every device
// failed, or there was nothing to scan, is a failure that says why. A
// cancelled context unwinds the scan between (or during) devices.
func newVulnScanHandler(newSvc func() vulnScanService) jobs.Handler {
	return func(ctx context.Context, params any, report func(float64)) (any, error) {
		p, err := decodeVulnScanParams(params)
		if err != nil {
			return nil, err
		}

		svc := newSvc()
		devices := svc.Devices(p.IP)
		total := len(devices)
		if total == 0 {
			return nil, noVulnScanTargets(p.IP)
		}

		result, firstErr, err := scanVulnDevices(ctx, svc, devices, report)
		if err != nil {
			return nil, err
		}
		if result.Scanned == 0 {
			return nil, allVulnScansFailed(total, firstErr)
		}

		result.Results = svc.Results()
		result.Count = len(result.Results)
		return result, nil
	}
}

// inScanOrder puts the records without a MAC address first. A device can have one of
// each, and the scan of the one with it closes the findings of the other.
func inScanOrder(devices []*discovery.DiscoveredDevice) []*discovery.DiscoveredDevice {
	slices.SortStableFunc(devices, func(a, b *discovery.DiscoveredDevice) int {
		return min(len(a.MAC), 1) - min(len(b.MAC), 1)
	})
	return devices
}

// scanVulnDevices scans each device in turn, counting per-device failures and
// keeping the first one's cause. Only a cancelled context stops it early.
func scanVulnDevices(
	ctx context.Context, svc vulnScanService, devices []*discovery.DiscoveredDevice, report func(float64),
) (VulnScanJobResult, error, error) {
	var result VulnScanJobResult
	var firstErr error
	for i, device := range devices {
		if cerr := ctx.Err(); cerr != nil {
			return result, nil, cerr
		}
		if _, scanErr := svc.ScanDevice(ctx, device); scanErr != nil {
			if cerr := ctx.Err(); cerr != nil {
				return result, nil, cerr
			}
			result.Failed++
			if firstErr == nil {
				firstErr = scanErr
			}
		} else {
			result.Scanned++
		}
		report(float64(i+1) / float64(len(devices)))
	}
	return result, firstErr, nil
}

// noVulnScanTargets is a scan with nothing to scan: no device discovered, or
// the requested IP is not one Seed has found.
func noVulnScanTargets(ip string) *apierr.Error {
	if ip != "" {
		return apierr.New(apierr.NotFound,
			fmt.Sprintf("Seed has not discovered a device at %s, so there is nothing to scan.", ip),
			"Run a device scan first, or check the address.").WithField("ip")
	}
	return apierr.New(apierr.Precondition, "No devices have been discovered yet, so there is nothing to scan.",
		"Run a device scan first, then start the vulnerability scan.")
}

// allVulnScansFailed is a scan in which no device could be scanned: it failed,
// it did not partly succeed. The first device's cause, classified, says why.
func allVulnScansFailed(total int, first error) *apierr.Error {
	if e := classify.Cause(first); e != nil {
		return apierr.Wrap(first, e.Code,
			fmt.Sprintf("None of the %d devices could be scanned: %s", total, e.Message), e.Hint)
	}
	return apierr.Wrap(
		first,
		apierr.Unreachable,
		fmt.Sprintf("None of the %d devices could be scanned.", total),
		"Check that the devices are up and reachable from this host, then scan again. The service log has each device's cause.",
	)
}

// decodeVulnScanParams parses the optional job params; absent params scan all
// devices. Unknown fields are refused: a misspelt target must not widen a
// one-device scan to every device (#2960).
func decodeVulnScanParams(params any) (VulnScanRequest, error) {
	raw, ok := params.(json.RawMessage)
	if !ok || len(raw) == 0 {
		return VulnScanRequest{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var p VulnScanRequest
	if err := dec.Decode(&p); err != nil {
		return VulnScanRequest{}, fmt.Errorf("invalid vuln-scan params: %w", err)
	}
	if p.IP != "" && !validation.IsValidIP(p.IP) {
		return VulnScanRequest{}, errors.New("invalid vuln-scan params: ip is not an IP address")
	}
	return p, nil
}

// serverVulnScanService adapts the Server's scanner + device registry to the
// vulnScanService seam.
type serverVulnScanService struct {
	scanner *vuln.VulnerabilityScanner
	devices *enumerate.DeviceDiscovery
}

func (a serverVulnScanService) Devices(targetIP string) []*discovery.DiscoveredDevice {
	if targetIP != "" {
		if d := a.devices.GetDeviceByIP(targetIP); d != nil {
			return []*discovery.DiscoveredDevice{d}
		}
		return nil
	}
	return inScanOrder(a.devices.GetDevices())
}

func (a serverVulnScanService) ScanDevice(
	ctx context.Context, device *discovery.DiscoveredDevice,
) (*discovery.DeviceVulnerabilities, error) {
	return a.scanner.ScanDevice(ctx, device)
}

func (a serverVulnScanService) Results() []*discovery.DeviceVulnerabilities {
	return a.scanner.GetAllVulnerabilities()
}

// registerVulnScanKind registers the vuln-scan kind with an injectable service
// factory (the seam that makes the wiring testable without the real scanner).
func (s *Server) registerVulnScanKind(newSvc func() vulnScanService) {
	if err := s.jobsRunner().Register(vulnScanJobKind, newVulnScanHandler(newSvc)); err != nil {
		logging.GetLogger().Error("failed to register vuln-scan job kind", "error", err)
	}
}
