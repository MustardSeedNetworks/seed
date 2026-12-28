package dhcpanomaly

import (
	"cmp"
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
	// EvidenceDevices is the devices behind the finding, each as its address, a
	// slash and its hardware address, comma-separated. A restart reads it back.
	EvidenceDevices = "devices"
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
// and resolves it once every server in it has stopped. It keeps a second one
// open while several devices offer as one known server.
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
	servers map[serverDevice]dhcp.RogueServer
	// sharedIface is the interface of the open anomaly about shared addresses,
	// empty with none open.
	sharedIface string
}

type serverDevice struct{ ip, mac string }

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
	return &Producer{
		coord: coord, logger: logger, captureIface: iface,
		servers: make(map[serverDevice]dhcp.RogueServer),
	}, nil
}

// Restore takes up the anomalies left open on the capture interface before a
// restart and returns the devices in their evidence, for the detector to watch.
// It resolves one left open on any other interface, or on every interface when
// watching is false: nothing could ever report that rogue gone.
func (p *Producer) Restore(watching bool) ([]dhcp.RogueServer, []dhcp.SharedAddress) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	iface := p.captureIface()
	take := func(def string) []serverDevice {
		var devices []serverDevice
		for _, a := range p.coord.OpenOf(def) {
			found := readDevices(a.Evidence[EvidenceDevices])
			if watching && a.Subject == subject(iface) && len(found) > 0 {
				devices = found
				p.coord.KeepRestored(def, a.Subject)
				continue
			}
			if _, err := p.coord.ResolveInstance(ctx, def, a.Subject, time.Now().UTC()); err != nil {
				p.logger.WarnContext(ctx, "DHCP anomaly resolve failed", "interface", a.Subject.ID, "error", err)
			}
		}
		return devices
	}
	var rogues []dhcp.RogueServer
	for _, d := range take(DefRogueServer) {
		p.iface = iface
		server := dhcp.RogueServer{IP: d.ip, MAC: d.mac}
		p.servers[d] = server
		rogues = append(rogues, server)
	}
	var shared []dhcp.SharedAddress
	for _, d := range take(DefSharedAddress) {
		p.sharedIface = iface
		if n := len(shared); n == 0 || shared[n-1].IP != d.ip {
			shared = append(shared, dhcp.SharedAddress{IP: d.ip})
		}
		last := &shared[len(shared)-1]
		last.MACs = append(last.MACs, d.mac)
	}
	return rogues, shared
}

// writeDevices is the evidence that readDevices reads.
func writeDevices(devices []serverDevice) string {
	out := make([]string, len(devices))
	for i, d := range devices {
		out[i] = d.ip + "/" + d.mac
	}
	return strings.Join(out, ",")
}

func readDevices(evidence string) []serverDevice {
	var devices []serverDevice
	for entry := range strings.SplitSeq(evidence, ",") {
		if ip, mac, ok := strings.Cut(entry, "/"); ok {
			devices = append(devices, serverDevice{ip, mac})
		}
	}
	return devices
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
	p.servers[serverDevice{server.IP, server.MAC}] = server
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
	key := serverDevice{server.IP, server.MAC}
	if _, tracked := p.servers[key]; !tracked {
		return
	}
	delete(p.servers, key)
	now := time.Now().UTC()
	var err error
	if len(p.servers) == 0 {
		_, err = p.coord.ResolveInstance(ctx, DefRogueServer, subject(p.iface), now)
	} else {
		err = p.observe(ctx, now)
	}
	if err != nil {
		p.logger.WarnContext(ctx, "rogue DHCP anomaly resolve failed",
			"interface", p.iface, "server", server.IP, "error", err)
	}
}

// OnSharedAddresses implements dhcp.RogueListener: the anomaly about them is
// open while there is one, with all of them in its evidence.
func (p *Producer) OnSharedAddresses(shared []dhcp.SharedAddress) {
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	var err error
	switch {
	case len(shared) > 0:
		if p.sharedIface == "" {
			p.sharedIface = p.captureIface()
		}
		err = errors.Join(p.coord.Observe(ctx, sharedDetection(p.sharedIface, shared), now), p.coord.Flush(ctx))
	case p.sharedIface != "":
		_, err = p.coord.ResolveInstance(ctx, DefSharedAddress, subject(p.sharedIface), now)
		p.sharedIface = ""
	}
	if err != nil {
		p.logger.WarnContext(ctx, "shared DHCP server address persist failed", "interface", p.sharedIface, "error", err)
	}
}

// sharedDetection is the anomaly for the shared addresses on iface. It names at
// most MaxListedServers of them.
func sharedDetection(iface string, shared []dhcp.SharedAddress) anomaly.Detection {
	listed := shared[:min(len(shared), MaxListedServers)]
	addrs := make([]string, 0, len(listed))
	names := make([]string, 0, len(listed)+1)
	var devices []serverDevice
	for _, s := range listed {
		count := strconv.Itoa(len(s.MACs))
		if len(s.MACs) >= dhcp.MaxServerDevices {
			count += " or more"
		}
		addrs = append(addrs, s.IP)
		names = append(names, fmt.Sprintf("%s devices as %s (MAC %s)", count, s.IP, strings.Join(s.MACs, ", ")))
		for _, mac := range s.MACs {
			devices = append(devices, serverDevice{s.IP, mac})
		}
	}
	if more := len(shared) - len(listed); more > 0 {
		names = append(names, fmt.Sprintf("and %d more addresses", more))
	}
	return anomaly.Detection{
		DefKey:  DefSharedAddress,
		Subject: subject(iface),
		Source:  anomaly.SourceWired,
		Evidence: map[string]string{
			anomaly.EvidenceFinding: fmt.Sprintf(
				"Several devices offered addresses as one known DHCP server on %s: %s.",
				iface, strings.Join(names, "; "),
			),
			anomaly.EvidenceTarget: iface,
			EvidenceServers:        strings.Join(addrs, ","),
			EvidenceDevices:        writeDevices(devices),
			EvidenceTotal:          strconv.Itoa(len(shared)),
		},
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
	devices := make([]serverDevice, 0, len(listed))
	for _, s := range listed {
		if !slices.Contains(addrs, s.IP) {
			addrs = append(addrs, s.IP)
		}
		devices = append(devices, serverDevice{s.IP, s.MAC})
		name := s.IP
		switch {
		case s.KnownAddress:
			name = fmt.Sprintf("%s (MAC %s, not the hardware address on the list)", s.IP, cmp.Or(s.MAC, "unknown"))
		case s.MAC != "":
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
			EvidenceDevices:         writeDevices(devices),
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
		return cmp.Or(compareIP(a.IP, b.IP), strings.Compare(a.MAC, b.MAC))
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
