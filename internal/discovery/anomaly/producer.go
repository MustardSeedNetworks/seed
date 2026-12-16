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

var errNilCoordinator = errors.New("discoveryanomaly: nil coordinator")

// Producer opens a duplicate-IP anomaly when the problem detector first finds
// a conflict and resolves it when a later scan no longer does. It ignores
// every other kind of problem.
//
// The problem detector starts empty after a restart, while the Coordinator
// restores the anomalies still open. A conflict that persists coalesces onto
// its restored anomaly and raises no second alert; one that ended while Seed
// was down is never reported resolved, so its anomaly stays open.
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
	if problem.Category != discovery.ProblemCategoryIPConflict {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if err := p.coord.Observe(ctx, detection(problem), problem.LastSeen.UTC()); err != nil {
		p.logger.WarnContext(ctx, "duplicate IP anomaly persist failed", "ip", problem.IPAddress, "error", err)
	}
}

// OnProblemResolved implements discovery.ProblemListener.
func (p *Producer) OnProblemResolved(problem *discovery.NetworkProblem) {
	if problem.Category != discovery.ProblemCategoryIPConflict {
		return
	}
	at := time.Now()
	if problem.ResolvedAt != nil {
		at = *problem.ResolvedAt
	}
	ctx, cancel := context.WithTimeout(context.Background(), writeTimeout)
	defer cancel()
	if _, err := p.coord.ResolveSubject(ctx, subject(problem.IPAddress), at.UTC()); err != nil {
		p.logger.WarnContext(ctx, "duplicate IP anomaly resolve failed", "ip", problem.IPAddress, "error", err)
	}
}

// detection is the duplicate-IP anomaly for a conflict problem, stamped
// source=wired.
func detection(problem *discovery.NetworkProblem) anomaly.Detection {
	macs := strings.Split(problem.AffectedMACs, ",")
	finding := fmt.Sprintf("%s is answered by %d hardware addresses (%s); one owner is expected.",
		problem.IPAddress, len(macs), strings.Join(macs, ", "))
	return anomaly.Detection{
		DefKey:  DefDuplicateIP,
		Subject: subject(problem.IPAddress),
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

func subject(ip string) anomaly.SubjectRef {
	return anomaly.SubjectRef{Kind: anomaly.SubjectAddress, ID: ip}
}
