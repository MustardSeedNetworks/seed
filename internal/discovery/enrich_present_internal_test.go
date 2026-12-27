package discovery

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

const (
	enrichFirst  = "192.0.2.5"
	enrichSecond = "192.0.2.6"
)

// noSession counts how often a device was about to be asked over SNMP, and never is.
type noSession struct{ begun atomic.Int32 }

func (n *noSession) SNMPSession(context.Context) (*snmp.Session, error) {
	n.begun.Add(1)
	return nil, context.Canceled
}

// scannerFunc is a port scanner.
type scannerFunc func(ctx context.Context, target string) *PortScanResult

func (f scannerFunc) QuickScan(ctx context.Context, target string) *PortScanResult {
	return f(ctx, target)
}

func enrichStageFor(profiler *DeviceProfiler, session *noSession, scan scannerFunc) *enrichStage {
	registry := NewDeviceRegistry(NewEventBus(nil), nil)
	registry.AddOrUpdate(&DiscoveredDevice{MAC: "02:00:00:00:00:05", IP: enrichFirst})
	registry.AddOrUpdate(&DiscoveredDevice{MAC: "02:00:00:00:00:06", IP: enrichSecond})
	return &enrichStage{
		registry:      registry,
		config:        &EngineConfig{EnableSNMP: true, EnablePortScan: true},
		snmpCollector: NewSNMPCollector(session, SNMPMIBSelection{System: true}),
		portScanner:   scan,
		profiler:      profiler,
		hasAddress:    func(*DiscoveredDevice) bool { return true },
	}
}

func enrichOptions() *ScanOptions { return &ScanOptions{IncludeSNMP: true, IncludePortScan: true} }

func openPort() *PortScanResult {
	return &PortScanResult{Services: []ServiceInfo{{Port: 80, State: "open"}}}
}

func TestAFullScanAsksOnlyDevicesThatAreThere(t *testing.T) {
	profiler := NewDeviceProfiler(DefaultProfilerConfig(), nil)
	profiler.SetPresent(map[string]bool{enrichSecond: true})
	session := &noSession{}
	var scanned []string
	stage := enrichStageFor(profiler, session, func(_ context.Context, target string) *PortScanResult {
		scanned = append(scanned, target)
		return openPort()
	})

	stage.Enrich(t.Context(), enrichOptions(), &ScanStats{})
	require.Equal(t, []string{enrichSecond}, scanned)
	require.EqualValues(t, 1, session.begun.Load())
}

func TestAFullScanAsksNobodyUntilItIsKnownWhoIsThere(t *testing.T) {
	for name, tc := range map[string]struct {
		profiler *DeviceProfiler
		anywhere bool // the engine has nobody to tell it
		want     int32
	}{
		"before the first sweep": {profiler: NewDeviceProfiler(DefaultProfilerConfig(), nil)},
		"without a profiler":     {},
		"nobody to tell it":      {anywhere: true, want: 2},
	} {
		session := &noSession{}
		stage := enrichStageFor(tc.profiler, session, func(context.Context, string) *PortScanResult { return nil })
		stage.anywhere = tc.anywhere
		stage.Enrich(t.Context(), enrichOptions(), &ScanStats{})
		require.Equal(t, tc.want, session.begun.Load(), name)
	}
}

func TestAFullScanStopsAskingWhenTheLinkComesUp(t *testing.T) {
	profiler := NewDeviceProfiler(DefaultProfilerConfig(), nil)
	profiler.SetPresent(map[string]bool{enrichFirst: true, enrichSecond: true})
	session := &noSession{}
	scans := 0
	stage := enrichStageFor(profiler, session, func(ctx context.Context, _ string) *PortScanResult {
		scans++
		profiler.Pause() // the link came up
		select {
		case <-ctx.Done():
		case <-time.After(10 * time.Second):
			t.Error("the scan that was running goes on")
		}
		return openPort()
	})

	stage.Enrich(t.Context(), enrichOptions(), &ScanStats{})
	require.Equal(t, 1, scans)
	require.EqualValues(t, 1, session.begun.Load())
	for _, device := range stage.registry.GetDevices() {
		require.Nil(t, device.Profile, "found while the network may have changed")
	}
}

// oneSwitch is a source whose LLDP neighbor is a switch at enrichFirst.
type oneSwitch struct{ *DeviceProfiler }

func (oneSwitch) GetDevices() []*DiscoveredDevice { return nil }

func (oneSwitch) GetDeviceByIP(ip string) *DiscoveredDevice {
	return &DiscoveredDevice{MAC: ip, IP: ip, LLDPInfo: &LLDPDeviceInfo{ManagementAddress: enrichFirst}}
}

func TestAPathAsksOnlyASwitchThatIsThere(t *testing.T) {
	profiler := NewDeviceProfiler(DefaultProfilerConfig(), nil)
	session := &noSession{}
	builder := NewL2PathBuilder(oneSwitch{profiler}, session)
	for _, step := range []struct {
		present bool
		asked   int32
	}{{false, 0}, {true, 1}} {
		profiler.SetPresent(map[string]bool{enrichFirst: step.present})
		_, _ = builder.BuildPath(t.Context(), "192.0.2.10", "192.0.2.11")
		require.Equal(t, step.asked, session.begun.Load())
	}
}

func TestTheRegistryKeepsWhenAnAddressWasLastHeard(t *testing.T) {
	const mac = "02:00:00:00:00:05"
	registry := NewDeviceRegistry(NewEventBus(nil), nil)
	heard := time.Now()
	for _, step := range []struct {
		name string
		ip   string
		seen time.Time
		want time.Time
	}{
		{"first", enrichFirst, heard, heard},
		{"a source without a time", enrichFirst, time.Time{}, heard},
		{"an older one", enrichFirst, heard.Add(-time.Hour), heard},
		{"a later one", enrichFirst, heard.Add(time.Minute), heard.Add(time.Minute)},
		{"another address", enrichSecond, heard, heard},
	} {
		registry.AddOrUpdate(&DiscoveredDevice{MAC: mac, IP: step.ip, AddressSeen: step.seen})
		device := registry.GetDevices()[0]
		require.Equal(t, step.ip, device.IP, step.name)
		require.True(t, step.want.Equal(device.AddressSeen), "%s: %v", step.name, device.AddressSeen)
	}
}
