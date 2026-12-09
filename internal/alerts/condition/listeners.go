package condition

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// writeTimeout bounds one alert write a detector's callback makes. The
// callbacks have no context of their own: they run on a scan or capture loop.
const writeTimeout = 10 * time.Second

// IPDuplicateAlerts raises an ip.duplicate alert for each duplicate-IP
// problem the problem detector finds and resolves it when a scan no longer
// does. Every other kind of problem is ignored.
type IPDuplicateAlerts struct{ tracker *Tracker }

var _ discovery.ProblemListener = IPDuplicateAlerts{}

// NewIPDuplicateAlerts returns the listener over tracker, whose rule must be
// alerts.RuleIPDuplicate.
func NewIPDuplicateAlerts(tracker *Tracker) IPDuplicateAlerts {
	return IPDuplicateAlerts{tracker: tracker}
}

// OnProblemDetected raises the alert for a new duplicate-IP problem.
func (l IPDuplicateAlerts) OnProblemDetected(p *discovery.NetworkProblem) {
	if p.Category != discovery.ProblemCategoryIPConflict {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := l.tracker.Raise(ctx, IPDuplicateAlert(p)); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "raise duplicate IP alert failed",
			"ip", p.IPAddress, "error", err)
	}
}

// OnProblemResolved resolves the alert of a duplicate-IP problem that cleared.
func (l IPDuplicateAlerts) OnProblemResolved(p *discovery.NetworkProblem) {
	if p.Category != discovery.ProblemCategoryIPConflict {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := l.tracker.Clear(ctx, p.IPAddress); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "resolve duplicate IP alert failed",
			"ip", p.IPAddress, "error", err)
	}
}

// IPDuplicateAlert is the ip.duplicate alert for a duplicate-IP problem; its
// copy is the problem's own.
func IPDuplicateAlert(p *discovery.NetworkProblem) *alerts.Alert {
	macs := strings.Split(p.AffectedMACs, ",")
	evidence, _ := json.Marshal(alerts.IPDuplicateEvidence{Address: p.IPAddress, MACs: macs})
	return &alerts.Alert{
		Type:     alerts.TypeConnectivity,
		Severity: alerts.SeverityCritical,
		Title:    p.Title,
		Message:  p.Description,
		Source:   p.IPAddress,
		Rule:     alerts.RuleIPDuplicate,
		Metadata: string(evidence),
	}
}

// RogueDHCPAlerts keeps one dhcp.rogue_server alert per capture interface
// open while any rogue DHCP server offers there. Each further server is folded
// into that alert's evidence, which lists at most
// alerts.MaxRogueEvidenceServers of them, and the alert resolves once every
// server in it has stopped. A flood of spoofed server identifiers therefore
// rewrites one alert rather than filling the store; the servers it tracks are
// the rogue detector's, which holds at most its own cap.
type RogueDHCPAlerts struct {
	tracker      *Tracker
	captureIface func() string

	mu sync.Mutex
	// source is the interface the open alert was raised for, kept so the
	// alert is still found if the detector moves to another interface.
	source  string
	servers map[string]dhcp.RogueServer
}

var _ dhcp.RogueListener = (*RogueDHCPAlerts)(nil)

// NewRogueDHCPAlerts returns the listener over tracker, whose rule must be
// alerts.RuleDHCPRogueServer; iface names the detector's capture interface.
func NewRogueDHCPAlerts(tracker *Tracker, iface func() string) *RogueDHCPAlerts {
	return &RogueDHCPAlerts{tracker: tracker, captureIface: iface, servers: make(map[string]dhcp.RogueServer)}
}

// OnRogueDetected raises the interface's alert for its first rogue server and
// folds every later one into it.
func (l *RogueDHCPAlerts) OnRogueDetected(server dhcp.RogueServer) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.servers) == 0 {
		l.source = l.captureIface()
	}
	l.servers[server.IP] = server
	if err := l.tracker.Upsert(ctx, RogueDHCPAlert(l.source, slices.Collect(maps.Values(l.servers)))); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "raise rogue DHCP alert failed",
			"interface", l.source, "server", server.IP, "error", err)
	}
}

// OnRogueResolved drops a server that stopped from the interface's alert and
// resolves the alert once none is left.
func (l *RogueDHCPAlerts) OnRogueResolved(server dhcp.RogueServer) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, tracked := l.servers[server.IP]; !tracked {
		return
	}
	delete(l.servers, server.IP)
	var err error
	if len(l.servers) == 0 {
		err = l.tracker.Clear(ctx, l.source)
	} else {
		err = l.tracker.Upsert(ctx, RogueDHCPAlert(l.source, slices.Collect(maps.Values(l.servers))))
	}
	if err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "resolve rogue DHCP alert failed",
			"interface", l.source, "server", server.IP, "error", err)
	}
}

// RogueDHCPAlert is the dhcp.rogue_server alert for the rogue servers offering
// on iface, its evidence capped at alerts.MaxRogueEvidenceServers and led by
// the servers with the most evidence of being real (byEvidence).
func RogueDHCPAlert(iface string, servers []dhcp.RogueServer) *alerts.Alert {
	slices.SortFunc(servers, byEvidence)
	listed := servers[:min(len(servers), alerts.MaxRogueEvidenceServers)]
	evidence := alerts.DHCPRogueServerEvidence{Interface: iface, Total: len(servers)}
	names := make([]string, 0, len(listed))
	for _, s := range listed {
		evidence.Servers = append(evidence.Servers, alerts.RogueDHCPServer{
			IP: s.IP, MAC: s.MAC, Offers: s.OfferCount, FirstSeen: s.FirstSeen, Corroborated: s.Corroborated,
		})
		name := s.IP
		if s.MAC != "" {
			name = fmt.Sprintf("%s (MAC %s)", s.IP, s.MAC)
		}
		names = append(names, name)
	}
	if more := len(servers) - len(listed); more > 0 {
		names = append(names, fmt.Sprintf("and %d more", more))
	}
	metadata, _ := json.Marshal(evidence)
	alert := &alerts.Alert{
		Type:     alerts.TypeSecurity,
		Severity: alerts.SeverityCritical,
		Source:   iface,
		Rule:     alerts.RuleDHCPRogueServer,
		Metadata: string(metadata),
	}
	if len(servers) == 1 {
		alert.Title = fmt.Sprintf("Rogue DHCP server %s is offering addresses on %s", servers[0].IP, iface)
		alert.Message = fmt.Sprintf("%s offered DHCP leases on %s and is not an authorized DHCP server. A client "+
			"that accepts its offer takes that server's gateway and DNS and can lose the network or have its "+
			"traffic redirected. Find the device with that address and turn its DHCP service off; if it is "+
			"one of yours, add %s to the known DHCP servers (dhcp.rogue_detection.known_servers).",
			names[0], iface, servers[0].IP)
		return alert
	}
	alert.Title = fmt.Sprintf("%d rogue DHCP servers are offering addresses on %s", len(servers), iface)
	alert.Message = fmt.Sprintf("%s offered DHCP leases on %s and are not authorized DHCP servers. A client that "+
		"accepts one of their offers takes that server's gateway and DNS and can lose the network or have its "+
		"traffic redirected. Find each device and turn its DHCP service off; add any that is yours to the "+
		"known DHCP servers (dhcp.rogue_detection.known_servers).", strings.Join(names, ", "), iface)
	return alert
}

// byEvidence orders rogue servers by how much they look like a real server:
// corroborated ones first, then the most offers, then the longest seen, then
// by address.
func byEvidence(a, b dhcp.RogueServer) int {
	switch {
	case a.Corroborated != b.Corroborated:
		if a.Corroborated {
			return -1
		}
		return 1
	case a.OfferCount != b.OfferCount:
		return b.OfferCount - a.OfferCount
	case !a.FirstSeen.Equal(b.FirstSeen):
		return a.FirstSeen.Compare(b.FirstSeen)
	default:
		return compareIP(a.IP, b.IP)
	}
}

// compareIP orders addresses numerically, unparsable ones last by text.
func compareIP(a, b string) int {
	x, errA := netip.ParseAddr(a)
	y, errB := netip.ParseAddr(b)
	switch {
	case errA == nil && errB == nil:
		return x.Compare(y)
	case errA == nil:
		return -1
	case errB == nil:
		return 1
	default:
		return strings.Compare(a, b)
	}
}
