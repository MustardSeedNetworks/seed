package discoveryanomaly

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/anomaly"
	"github.com/MustardSeedNetworks/seed/internal/discovery"
)

// EvidenceMACs is the evidence key of the hardware addresses that answered
// for the address, sorted and comma-separated.
const EvidenceMACs = "macs"

// writeTimeout bounds one anomaly write. The problem detector calls its
// listeners from a sweep, with no context of their own.
const writeTimeout = 10 * time.Second

// EvidenceReferenceSource is the evidence key, on a bad mask, naming where
// the reference mask came from: the gateway, the routers, or how many
// neighbours agree.
const EvidenceReferenceSource = "reference"

var errNilCoordinator = errors.New("discoveryanomaly: nil coordinator")

// Producer opens an anomaly when the problem detector first finds a
// duplicate IP address, a bad subnet mask or an SNMPv3 device that answers a
// community, and resolves it when a later scan no longer does. It ignores
// every other kind of problem.
//
// The problem detector starts empty after a restart, while the Coordinator
// restores the anomalies still open. A problem that persists coalesces onto
// its restored anomaly and raises no second alert. One that ended while Seed was
// down is resolved by ResolveEndedDuplicates or ResolveEndedSNMP.
type Producer struct {
	coord  *anomaly.Coordinator
	logger *slog.Logger
}

var _ discovery.ProblemListener = (*Producer)(nil)

// New builds a producer over the server-owned Coordinator.
func New(coord *anomaly.Coordinator, logger *slog.Logger) (*Producer, error) {
	if coord == nil {
		return nil, errNilCoordinator
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Producer{coord: coord, logger: logger}, nil
}

// OnProblemDetected implements discovery.ProblemListener.
func (p *Producer) OnProblemDetected(problem *discovery.NetworkProblem) {
	det, ok := detection(problem)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := p.coord.Observe(ctx, det, problem.LastSeen.UTC()); err != nil {
		p.logger.WarnContext(ctx, "wired anomaly persist failed",
			"def", det.DefKey, "subject", det.Subject.ID, "error", err)
	}
}

// OnProblemResolved implements discovery.ProblemListener. It resolves only
// the problem's own def, so an address that is both duplicated and badly
// masked keeps the anomaly that has not cleared.
func (p *Producer) OnProblemResolved(problem *discovery.NetworkProblem) {
	det, ok := detection(problem)
	if !ok {
		return
	}
	at := time.Now()
	if problem.ResolvedAt != nil {
		at = *problem.ResolvedAt
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if _, err := p.coord.ResolveInstance(ctx, det.DefKey, det.Subject, at.UTC()); err != nil {
		p.logger.WarnContext(ctx, "wired anomaly resolve failed",
			"def", det.DefKey, "subject", det.Subject.ID, "error", err)
	}
}

// ResolveEndedDuplicates resolves every open duplicate-IP anomaly whose
// address probe does not name. probe returns the addresses a completed
// duplicate-address probe found duplicated, and false when none has completed.
// probe is called after the open anomalies are read, so one a newer probe opened
// meanwhile is not mistaken for ended.
func (p *Producer) ResolveEndedDuplicates(ctx context.Context, probe func() (map[string][]string, bool)) {
	open := p.coord.OpenOf(DefDuplicateIP)
	if len(open) == 0 {
		return
	}
	duplicated, ok := probe()
	if !ok {
		return
	}
	for _, a := range open {
		if _, still := duplicated[a.Subject.ID]; still {
			continue
		}
		p.resolve(ctx, DefDuplicateIP, a.Subject)
	}
}

// ResolveEndedSNMP resolves every open bad-mask and answering-community anomaly
// that devices show has ended. A device not yet profiled since the restart shows
// nothing, so its anomalies stay open.
func (p *Producer) ResolveEndedSNMP(ctx context.Context, devices []*discovery.DiscoveredDevice, gateway string) {
	for def, ended := range map[string]func(ip string) bool{
		DefBadMask:          func(ip string) bool { return discovery.BadMaskEnded(devices, gateway, ip) },
		DefSNMPv3AnswersV2c: func(ip string) bool { return discovery.CommunityExposureEnded(devices, ip) },
	} {
		for _, a := range p.coord.OpenOf(def) {
			if ended(a.Subject.ID) {
				p.resolve(ctx, def, a.Subject)
			}
		}
	}
}

func (p *Producer) resolve(ctx context.Context, def string, subject anomaly.SubjectRef) {
	if _, err := p.coord.ResolveInstance(ctx, def, subject, time.Now().UTC()); err != nil {
		p.logger.WarnContext(ctx, "wired anomaly resolve failed", "def", def, "subject", subject.ID, "error", err)
	}
}

// detection is the anomaly for a problem, stamped source=wired; false for a
// problem this producer does not raise.
func detection(problem *discovery.NetworkProblem) (anomaly.Detection, bool) {
	switch {
	case problem.Category == discovery.ProblemCategoryIPConflict:
		return duplicateIP(problem), true
	case problem.Type == discovery.ProblemTypeBadMask:
		return badMask(problem), true
	case problem.Type == discovery.ProblemTypeSNMPCommunity:
		return communityAnswered(problem), true
	default:
		return anomaly.Detection{}, false
	}
}

func duplicateIP(problem *discovery.NetworkProblem) anomaly.Detection {
	macs := strings.Split(problem.AffectedMACs, ",")
	finding := fmt.Sprintf("%s is answered by %d hardware addresses (%s); one owner is expected.",
		problem.IPAddress, len(macs), strings.Join(macs, ", "))
	return anomaly.Detection{
		DefKey:  DefDuplicateIP,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: problem.IPAddress},
		Source:  anomaly.SourceWired,
		Evidence: map[string]string{
			anomaly.EvidenceFinding: finding,
			anomaly.EvidenceTarget:  problem.IPAddress,
			EvidenceMACs:            problem.AffectedMACs,
			"value":                 strconv.Itoa(len(macs)),
			"threshold":             "1",
		},
	}
}

// badMask is the bad-mask anomaly for an address. The value is the address's
// prefix length and the threshold the reference prefix length.
func badMask(problem *discovery.NetworkProblem) anomaly.Detection {
	source, _ := problem.Metadata[discovery.MetadataReferenceSource].(string)
	device, _ := problem.Metadata[discovery.MetadataDeviceName].(string)
	return anomaly.Detection{
		DefKey:  DefBadMask,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: problem.IPAddress},
		Source:  anomaly.SourceWired,
		Evidence: map[string]string{
			anomaly.EvidenceFinding: problem.Description,
			anomaly.EvidenceTarget:  problem.IPAddress,
			anomaly.EvidenceDevice:  device,
			EvidenceReferenceSource: source,
			"value":                 strconv.Itoa(int(problem.CurrentValue)),
			"threshold":             strconv.Itoa(int(problem.ThresholdValue)),
		},
	}
}

// communityAnswered is the SNMPv3-answers-v2c anomaly for a device. The
// problem carries no community, so neither can the evidence.
func communityAnswered(problem *discovery.NetworkProblem) anomaly.Detection {
	device, _ := problem.Metadata[discovery.MetadataDeviceName].(string)
	return anomaly.Detection{
		DefKey:  DefSNMPv3AnswersV2c,
		Subject: anomaly.SubjectRef{Kind: anomaly.SubjectDevice, ID: problem.IPAddress},
		Source:  anomaly.SourceWired,
		Evidence: map[string]string{
			anomaly.EvidenceFinding: problem.Description,
			anomaly.EvidenceTarget:  problem.IPAddress,
			anomaly.EvidenceDevice:  device,
			"value":                 "1",
			"threshold":             "0",
		},
	}
}
