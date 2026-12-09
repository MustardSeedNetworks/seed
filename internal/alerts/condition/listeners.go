package condition

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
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

// RogueDHCPAlerts raises a dhcp.rogue_server alert for each rogue DHCP server
// the rogue detector reports and resolves it when the detector says it
// stopped.
type RogueDHCPAlerts struct{ tracker *Tracker }

var _ dhcp.RogueListener = RogueDHCPAlerts{}

// NewRogueDHCPAlerts returns the listener over tracker, whose rule must be
// alerts.RuleDHCPRogueServer.
func NewRogueDHCPAlerts(tracker *Tracker) RogueDHCPAlerts {
	return RogueDHCPAlerts{tracker: tracker}
}

// OnRogueDetected raises the alert for a server that started offering.
func (l RogueDHCPAlerts) OnRogueDetected(server dhcp.RogueServer) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := l.tracker.Raise(ctx, RogueDHCPAlert(server)); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "raise rogue DHCP alert failed",
			"server", server.IP, "error", err)
	}
}

// OnRogueResolved resolves the alert of a server that stopped offering.
func (l RogueDHCPAlerts) OnRogueResolved(server dhcp.RogueServer) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := l.tracker.Clear(ctx, server.IP); err != nil {
		logging.FromContext(ctx).WarnContext(ctx, "resolve rogue DHCP alert failed",
			"server", server.IP, "error", err)
	}
}

// RogueDHCPAlert is the dhcp.rogue_server alert for server.
func RogueDHCPAlert(server dhcp.RogueServer) *alerts.Alert {
	evidence, _ := json.Marshal(alerts.DHCPRogueServerEvidence{
		ServerIP: server.IP, ServerMAC: server.MAC, Offers: server.OfferCount, FirstSeen: server.FirstSeen,
	})
	identity := server.IP
	if server.MAC != "" {
		identity = fmt.Sprintf("%s (MAC %s)", server.IP, server.MAC)
	}
	return &alerts.Alert{
		Type:     alerts.TypeSecurity,
		Severity: alerts.SeverityCritical,
		Title:    fmt.Sprintf("Rogue DHCP server %s is offering addresses", server.IP),
		Message: fmt.Sprintf("%s offered DHCP leases and is not an authorized DHCP server. A client that "+
			"accepts its offer takes that server's gateway and DNS and can lose the network or have its "+
			"traffic redirected. Find the device with that address and turn its DHCP service off; if it "+
			"is one of yours, add %s to the known DHCP servers (dhcp.rogue_detection.known_servers).",
			identity, server.IP),
		Source:   server.IP,
		Rule:     alerts.RuleDHCPRogueServer,
		Metadata: string(evidence),
	}
}
