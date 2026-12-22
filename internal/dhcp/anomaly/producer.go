package dhcpanomaly

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/dhcp"
)

// Evidence keys beyond the shared finding and target.
const (
	// EvidenceServers is the listed rogue servers' addresses, most credible
	// first, comma-separated.
	EvidenceServers = "servers"
	// EvidenceTotal is how many rogue servers offer, listed or not.
	EvidenceTotal = "total"
)

// MaxListedServers is how many rogue servers the finding names; the total
// still counts the rest. A flood of spoofed server identifiers that each sent
// one offer therefore rewrites one anomaly rather than opening one per
// identifier, and cannot push a real rogue out of the list.
const MaxListedServers = 16

// writeTimeout bounds one anomaly write. The detector calls its listener from
// its capture loop, with no context of its own.
const writeTimeout = 10 * time.Second

var errNilCoordinator = errors.New("dhcpanomaly: nil coordinator")

// Producer keeps one rogue DHCP anomaly per capture interface open while any
// rogue server offers there, folds every further server into its evidence,
// and resolves it once every server in it has stopped.
//
// After a restart the Coordinator restores the anomalies still open, and
// Restore hands their servers back to the detector: a rogue that keeps
// offering raises no second alert, and one that stopped while Seed was down is
// resolved after the detector's quiet window.
type Producer struct {
	coord        *anomaly.Coordinator
	logger       *slog.Logger
	captureIface func() string

	mu sync.Mutex
	// iface is the interface the open anomaly is about, kept so it still
	// resolves if the detector moves to another interface.
	iface   string
	servers map[string]dhcp.RogueServer
}

var _ dhcp.RogueListener = (*Producer)(nil)

// New builds a producer over the server-owned Coordinator; iface names the
// detector's capture interface.
func New(coord *anomaly.Coordinator, iface func() string, logger *slog.Logger) (*Producer, error) {
	if coord == nil {
		return nil, errNilCoordinator
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Producer{coord: coord, logger: logger, captureIface: iface, servers: make(map[string]dhcp.RogueServer)}, nil
}

// Restore takes up the anomaly left open on the capture interface before a
// restart and returns the servers in its evidence, for the detector to watch.
// It resolves one left open on any other interface, or on every interface when
// watching is false: nothing could ever report that rogue gone.
func (p *Producer) Restore(watching bool) []string {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	iface := p.captureIface()
	var restored []string
	for _, a := range p.coord.OpenOf(DefRogueServer) {
		if watching && a.Subject == subject(iface) && a.Evidence[EvidenceServers] != "" {
			p.iface = iface
			restored = strings.Split(a.Evidence[EvidenceServers], ",")
			p.coord.KeepRestored(DefRogueServer, a.Subject)
			continue
		}
		if _, err := p.coord.ResolveInstance(ctx, DefRogueServer, a.Subject, time.Now().UTC()); err != nil {
			p.logger.WarnContext(ctx, "rogue DHCP anomaly resolve failed", "interface", a.Subject.ID, "error", err)
		}
	}
	for _, ip := range restored {
		p.servers[ip] = dhcp.RogueServer{IP: ip}
	}
	return restored
}

// OnRogueDetected implements dhcp.RogueListener: the interface's first rogue
// server opens its anomaly, and every later one is added to its evidence.
func (p *Producer) OnRogueDetected(server dhcp.RogueServer) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.servers) == 0 {
		p.iface = p.captureIface()
	}
	p.servers[server.IP] = server
	if err := p.observe(ctx, server.LastSeen); err != nil {
		p.logger.WarnContext(ctx, "rogue DHCP anomaly persist failed",
			"interface", p.iface, "server", server.IP, "error", err)
	}
}

// OnRogueResolved implements dhcp.RogueListener: a server that stopped leaves
// the evidence, and the anomaly resolves once none is left.
func (p *Producer) OnRogueResolved(server dhcp.RogueServer) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, tracked := p.servers[server.IP]; !tracked {
		return
	}
	delete(p.servers, server.IP)
	now := time.Now().UTC()
	var err error
	if len(p.servers) == 0 {
		_, err = p.coord.ResolveSubject(ctx, subject(p.iface), now)
	} else {
		err = p.observe(ctx, now)
	}
	if err != nil {
		p.logger.WarnContext(ctx, "rogue DHCP anomaly resolve failed",
			"interface", p.iface, "server", server.IP, "error", err)
	}
}

// observe records the interface's current rogue servers and persists the
// evidence at once: a changed server list is not a material change, so it
// would otherwise wait for another source's flush. Caller holds p.mu.
func (p *Producer) observe(ctx context.Context, at time.Time) error {
	d := detection(p.iface, slices.Collect(maps.Values(p.servers)))
	return errors.Join(p.coord.Observe(ctx, d, at.UTC()), p.coord.Flush(ctx))
}

// detection is the rogue DHCP anomaly for the servers offering on iface,
// stamped source=wired. The finding lists at most MaxListedServers of them,
// led by those with the most evidence of being real (byEvidence).
func detection(iface string, servers []dhcp.RogueServer) anomaly.Detection {
	slices.SortFunc(servers, byEvidence)
	listed := servers[:min(len(servers), MaxListedServers)]
	addrs := make([]string, 0, len(listed))
	names := make([]string, 0, len(listed))
	for _, s := range listed {
		addrs = append(addrs, s.IP)
		name := s.IP
		if s.MAC != "" {
			name = fmt.Sprintf("%s (MAC %s)", s.IP, s.MAC)
		}
		names = append(names, name)
	}
	if more := len(servers) - len(listed); more > 0 {
		names = append(names, fmt.Sprintf("and %d more", more))
	}
	finding := fmt.Sprintf("%d DHCP servers not on the known list offered addresses on %s: %s.",
		len(servers), iface, strings.Join(names, ", "))
	if len(servers) == 1 {
		finding = fmt.Sprintf("A DHCP server not on the known list offered addresses on %s: %s.",
			iface, names[0])
	}
	return anomaly.Detection{
		DefKey:  DefRogueServer,
		Subject: subject(iface),
		Source:  anomaly.SourceWired,
		Evidence: map[string]string{
			anomaly.EvidenceFinding: finding,
			anomaly.EvidenceTarget:  iface,
			EvidenceServers:         strings.Join(addrs, ","),
			EvidenceTotal:           strconv.Itoa(len(servers)),
		},
	}
}

func subject(iface string) anomaly.SubjectRef {
	return anomaly.SubjectRef{Kind: anomaly.SubjectInterface, ID: iface}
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
