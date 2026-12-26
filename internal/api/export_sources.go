package api

// export_sources.go adapts the live diagnostic services to the export use-case's
// Sources port (ADR-0020, WS-A10). Each method gathers and shapes one card from
// the corresponding domain service; an absent service yields a nil card, which
// the document leaves out. The card-shaping that used to live as a fan-out of
// *Server.export* methods on the handler now lives here, behind the port.

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/dns"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/export"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/health/probemap"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/scrape"
)

// serverExportSources implements export.Sources over the server's diagnostic
// service accessors.
type serverExportSources struct {
	s *Server
}

func (a serverExportSources) RefreshInterfaces() error {
	return a.s.netManager().RefreshInterfaces()
}

func (a serverExportSources) DeviceMAC(iface string) string {
	if info, err := a.s.netManager().GetInterface(iface); err == nil {
		return info.HardwareAddr
	}
	return ""
}

// IPMode is empty where the system does not tell.
func (a serverExportSources) IPMode(iface string) string {
	settings, err := a.s.networkIP.Settings(iface)
	if err != nil {
		return ""
	}
	return settings.Mode
}

// Cards gathers every present diagnostic card for iface. The dashboard cards it
// leaves out are listed, with the reason, in export_coverage_test.go.
func (a serverExportSources) Cards(ctx context.Context, iface string) (export.Cards, error) {
	cards := export.Cards{
		Link:      a.linkCard(iface),
		IPConfig:  a.ipConfigCard(iface),
		Switch:    a.switchCard(),
		DNS:       a.dnsCard(ctx),
		Gateway:   a.gatewayCard(),
		VLAN:      a.vlanCard(),
		WiFi:      a.wifiCard(iface),
		Cable:     a.cableCard(),
		Speedtest: a.speedtestCard(),
		Iperf:     a.iperfCard(),

		PublicIP: a.publicIPCard(),
		Devices:  a.devicesCard(),
	}
	checks, err := a.healthChecks(ctx)
	switch {
	case err == nil:
		cards.HealthChecks = &export.HealthChecksCard{Checks: checks}
	case !errors.Is(err, scrape.ErrUnavailable):
		return export.Cards{}, err
	}
	return cards, nil
}

func (a serverExportSources) publicIPCard() *export.PublicIPCard {
	if a.s.publicipChecker() == nil {
		return nil
	}
	result := a.s.publicipChecker().LastResult()
	if result == nil {
		return nil
	}
	return &export.PublicIPCard{
		IPv4: result.IPv4, IPv6: result.IPv6, ISP: result.ISP, ASN: result.ASN,
		LastChecked: result.LastChecked, Error: result.Error,
	}
}

func (a serverExportSources) healthChecks(ctx context.Context) ([]export.HealthCheckRecord, error) {
	statuses, err := a.s.scrape.ProbeStatuses(ctx, auth.DefaultClientID)
	if err != nil {
		return nil, err
	}
	kinds := probemap.Kinds()
	checks := make([]export.HealthCheckRecord, 0, len(statuses))
	for _, st := range statuses {
		if !slices.Contains(kinds, st.Kind) {
			continue
		}
		check := export.HealthCheckRecord{Name: st.Name, Kind: st.Kind}
		if !st.LastRun.IsZero() {
			check.Result = &export.HealthCheckResult{
				Timestamp: st.LastRun, Success: st.Success, Latency: st.LatencyMs, Error: st.Error,
			}
		}
		checks = append(checks, check)
	}
	return checks, nil
}

func (a serverExportSources) devicesCard() *export.DevicesCard {
	if a.s.deviceDiscovery() == nil {
		return nil
	}
	return exportDevices(a.s.deviceDiscovery().GetDevices())
}

func exportDevices(found []*discovery.DiscoveredDevice) *export.DevicesCard {
	records := make([]export.DeviceRecord, 0, len(found))
	for _, d := range found {
		methods := make([]string, 0, len(d.DiscoveryMethod))
		for _, m := range d.DiscoveryMethod {
			methods = append(methods, string(m))
		}
		records = append(records, export.DeviceRecord{
			IP: d.IP, IPv6Addresses: emptyIfNil(d.IPv6Addresses), MAC: d.MAC,
			Name: d.ComputeDisplayName(), Vendor: d.Vendor, OS: d.OSGuess,
			DiscoveryMethod: methods, LastSeen: d.LastSeen,
		})
	}
	slices.SortFunc(records, func(x, y export.DeviceRecord) int { return cmp.Compare(x.MAC, y.MAC) })
	return &export.DevicesCard{Devices: records}
}

func (a serverExportSources) linkCard(iface string) *export.LinkCard {
	linkStatus, err := a.s.netManager().GetLinkStatus(iface)
	if err != nil {
		return nil
	}
	return &export.LinkCard{
		LinkUp: linkStatus.LinkUp, Speed: linkStatus.Speed,
		Duplex: linkStatus.Duplex, AutoNeg: linkStatus.AutoNeg,
	}
}

func (a serverExportSources) ipConfigCard(iface string) *export.IPConfigCard {
	ifaceInfo, err := a.s.netManager().GetInterface(iface)
	if err != nil {
		return nil
	}
	card := &export.IPConfigCard{Addresses: emptyIfNil(ifaceInfo.Addresses)}
	if leaseInfo, leaseErr := dhcp.GetLeaseInfo(iface); leaseErr == nil && leaseInfo != nil {
		card.Lease = &export.LeaseCard{
			DHCPServer: leaseInfo.DHCPServer, Gateway: leaseInfo.Gateway,
			LeaseTime: leaseInfo.LeaseTime, DNS: emptyIfNil(leaseInfo.DNS),
		}
	}
	return card
}

func (a serverExportSources) switchCard() *export.SwitchCard {
	if a.s.discoveryService() == nil {
		return nil
	}
	neighbors := a.s.discoveryService().GetNeighbors()
	records := make([]export.NeighborRecord, 0, len(neighbors))
	for _, n := range neighbors {
		records = append(records, export.NeighborRecord{
			Protocol: string(n.Protocol), SystemName: n.SystemName, PortID: n.PortID,
			PortDescription: n.PortDescription, ManagementAddress: n.ManagementAddress,
		})
	}
	return &export.SwitchCard{Running: a.s.discoveryService().IsRunning(), Neighbors: records}
}

func (a serverExportSources) dnsCard(ctx context.Context) *export.DNSCard {
	if a.s.dnsTester() == nil {
		return nil
	}
	result := a.s.dnsTester().Test(ctx)
	return &export.DNSCard{
		Server:       result.Server,
		TestHostname: result.TestHostname,
		Forward:      exportLookup(result.Forward),
		Reverse:      exportLookup(result.Reverse),
	}
}

func exportLookup(r *dns.LookupResult) *export.DNSLookup {
	if r == nil {
		return nil
	}
	return &export.DNSLookup{
		Result: emptyIfNil(r.Resolved), Time: r.Time.Milliseconds(),
		Status: string(r.Status), Error: r.Error,
	}
}

func (a serverExportSources) gatewayCard() *export.GatewayCard {
	if a.s.gatewayTester() == nil {
		return nil
	}
	stats := a.s.gatewayTester().GetStats()
	return &export.GatewayCard{
		Gateway: stats.Gateway, Reachable: stats.Reachable, Sent: stats.Sent,
		Received: stats.Received, LossPercent: stats.LossPercent,
		AvgTime: stats.AvgTime, Status: string(stats.Status),
	}
}

func (a serverExportSources) vlanCard() *export.VLANCard {
	if a.s.vlanManager() == nil {
		return nil
	}
	vlanInfo := a.s.vlanManager().GetInfo()
	return &export.VLANCard{
		NativeVlan: vlanInfo.NativeVlan, TaggedVlans: emptyIfNil(vlanInfo.TaggedVlans),
		VoiceVlan: vlanInfo.VoiceVlan, TaggedVlansUnknown: vlanInfo.TaggedVlans == nil,
		Configured: export.VLANConfigured{
			Enabled: vlanInfo.Configured.Enabled, ID: vlanInfo.Configured.ID,
		},
	}
}

func (a serverExportSources) wifiCard(iface string) *export.WiFiCard {
	if !a.s.netManager().IsWireless(iface) || a.s.wifiManager() == nil {
		return nil
	}
	wifiInfo := a.s.wifiManager().GetInfo()
	if wifiInfo == nil || wifiInfo.SSID == "" { // not joined, or the system withholds it
		return nil
	}
	return &export.WiFiCard{
		SSID: wifiInfo.SSID, BSSID: wifiInfo.BSSID, Signal: wifiInfo.SignalDBm,
		Channel: wifiInfo.Channel, Frequency: wifiInfo.Frequency, Security: wifiInfo.Security,
	}
}

func (a serverExportSources) cableCard() *export.CableCard {
	if a.s.cableTester() == nil {
		return nil
	}
	cableResult := a.s.cableTester().Test()
	return &export.CableCard{
		Supported: cableResult.Supported, Length: cableResult.Length,
		Status: string(cableResult.Status), Faults: emptyIfNil(cableResult.Faults),
	}
}

func (a serverExportSources) speedtestCard() *export.SpeedtestCard {
	if a.s.speedtestTester() == nil {
		return nil
	}
	result := a.s.speedtestTester().GetLastResult()
	if result == nil {
		return nil
	}
	return &export.SpeedtestCard{
		Download: result.Download, Upload: result.Upload, Latency: result.Latency,
		Server: result.Server, Location: result.Location, Host: result.Host,
		Distance: result.Distance, Timestamp: result.Timestamp, TestDuration: result.TestDuration,
	}
}

func (a serverExportSources) iperfCard() *export.IperfCard {
	if a.s.iperfManager() == nil {
		return nil
	}
	result := a.s.iperfManager().GetLastResult()
	if result == nil {
		return nil
	}
	return &export.IperfCard{
		Bandwidth: result.Bandwidth, Transfer: result.Transfer, Retransmits: result.Retransmits,
		Jitter: result.Jitter, LostPackets: result.LostPackets, LostPercent: result.LostPercent,
		Protocol: result.Protocol, Direction: result.Direction, Duration: result.Duration,
		Server: result.Server, Port: result.Port, Timestamp: result.Timestamp,
	}
}
