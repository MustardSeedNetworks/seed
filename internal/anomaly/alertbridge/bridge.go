// Package alertbridge raises an alert for each instance of an anomaly type that
// opts in ([anomaly.Def.RaisesAlert]) and resolves it when the instance clears.
// It is the shared Coordinator's [anomaly.AlertSink]: the anomaly catalog keeps
// the one threshold and the one text per condition, and the alert carries that
// text rather than a copy of it.
//
// Alerting is a Pro feature, so the bridge is an engine gated like the alert
// pipelines. Until the registry starts it, it raises only the types marked
// [anomaly.Def.AlertsAtEveryTier]; every other type raises nothing.
package alertbridge

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/anomaly"
)

// EngineName is the bridge's engine identifier.
const EngineName = "anomaly-alerts"

var errNilStore = errors.New("alertbridge: writer and store are required")

// Writer is the alert write chain (store, correlation, delivery) a raised
// alert goes through, so it is correlated and delivered like any other.
type Writer interface {
	Create(ctx context.Context, alert *alerts.Alert) error
}

// Store changes the open alerts raised for anomaly instances.
type Store interface {
	ResolveAnomalies(ctx context.Context, ids []string, at time.Time) (int64, error)
	EscalateAnomaly(ctx context.Context, id, severity string, below []string, at time.Time) (bool, error)
}

// Bridge implements [anomaly.AlertSink] and engine.Engine.
type Bridge struct {
	writer Writer
	store  Store
	logger *slog.Logger

	mu      sync.Mutex
	running bool
}

// New returns a stopped bridge.
func New(writer Writer, store Store, logger *slog.Logger) (*Bridge, error) {
	if writer == nil || store == nil {
		return nil, errNilStore
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Bridge{writer: writer, store: store, logger: logger}, nil
}

// Name implements engine.Engine.
func (*Bridge) Name() string { return EngineName }

// Start implements engine.Engine. Idempotent.
func (b *Bridge) Start(context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running = true
	return nil
}

// Stop implements engine.Engine. Safe when never started.
func (b *Bridge) Stop(context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.running = false
	return nil
}

// raises reports whether an instance of def raises its alert now: a type
// that alerts at every tier always does, any other only while the Pro engine
// runs.
func (b *Bridge) raises(def anomaly.Def) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.running || def.AlertsAtEveryTier
}

// Raise implements [anomaly.AlertSink]. An instance whose alert is still open,
// as after a restart whose load of the anomaly store failed, raises nothing.
func (b *Bridge) Raise(ctx context.Context, def anomaly.Def, rec anomaly.Record) error {
	if !b.raises(def) {
		return nil
	}
	err := b.writer.Create(ctx, Alert(def, rec))
	if errors.Is(err, alerts.ErrAnomalyAlertOpen) {
		b.logger.DebugContext(ctx, "anomaly alert already open", "anomaly", rec.ID)
		return nil
	}
	return err
}

// Resolve implements [anomaly.AlertSink]. It runs whether or not the bridge is
// started, so an alert raised before a licence change still resolves.
func (b *Bridge) Resolve(ctx context.Context, ids []string, at time.Time) error {
	_, err := b.store.ResolveAnomalies(ctx, ids, at)
	return err
}

// Escalate implements [anomaly.AlertSink]: an open alert follows its instance
// up in severity, as the old pipeline raised a critical alert past a warning
// one, and never down, so a recovering condition keeps the urgency it reached
// until it clears.
func (b *Bridge) Escalate(ctx context.Context, def anomaly.Def, rec anomaly.Record) error {
	if !b.raises(def) {
		return nil
	}
	sev := rec.Anomaly.Severity
	var below []string
	for _, s := range anomaly.Severities() {
		if sev.Outranks(s) {
			below = append(below, string(s))
		}
	}
	raised, err := b.store.EscalateAnomaly(ctx, rec.ID, string(sev), below, rec.Anomaly.LastSeen)
	if raised {
		b.logger.InfoContext(ctx, "anomaly alert escalated", "anomaly", rec.ID, "severity", sev)
	}
	return err
}

// Alert words the alert for one instance. The title is the catalog title on
// the subject, named by the device's display name; the message is the
// measured finding, then the catalog's impact (why it matters) and
// recommendation (what to check).
func Alert(def anomaly.Def, rec anomaly.Record) *alerts.Alert {
	a := rec.Anomaly
	target := firstNonEmpty(a.Evidence[anomaly.EvidenceTarget], a.Subject.ID)
	message := strings.Join(nonEmpty(a.Evidence[anomaly.EvidenceFinding], def.Impact, def.Recommendation), " ")
	meta := maps.Clone(a.Evidence)
	if meta == nil {
		meta = map[string]string{}
	}
	delete(meta, anomaly.EvidenceRestore)
	meta[alerts.AnomalySubjectKind] = string(a.Subject.Kind)
	meta[alerts.AnomalySubjectID] = a.Subject.ID
	// A map of strings, which json.Marshal cannot fail on.
	metadata, _ := json.Marshal(meta)
	return &alerts.Alert{
		Type:      alertType(def.Category),
		Severity:  string(a.Severity),
		Title:     def.Title + ": " + subjectName(a, target),
		Message:   message,
		Source:    target,
		Rule:      def.ID,
		AnomalyID: rec.ID,
		Metadata:  string(metadata),
		CreatedAt: a.FirstSeen,
	}
}

// subjectName names the subject with the device's display name in place of its
// target id, so two ports of one device read "core-sw1/Gi0/1" and
// "core-sw1/Gi0/2" rather than one name twice.
func subjectName(a anomaly.Anomaly, target string) string {
	device := a.Evidence[anomaly.EvidenceDevice]
	if device == "" {
		return a.Subject.ID
	}
	if rest, ok := strings.CutPrefix(a.Subject.ID, target); ok {
		return device + rest
	}
	return device
}

func alertType(c anomaly.Category) string {
	switch c {
	case anomaly.CategorySecurity, anomaly.CategoryAuthorization:
		return alerts.TypeSecurity
	case anomaly.CategoryNetHealth:
		return alerts.TypeSystem
	case anomaly.CategoryRF, anomaly.CategoryRoaming, anomaly.CategoryCapacity, anomaly.CategoryStandards:
		return alerts.TypePerformance
	default:
		return alerts.TypeSystem
	}
}

func firstNonEmpty(s ...string) string {
	for _, v := range s {
		if v != "" {
			return v
		}
	}
	return ""
}

func nonEmpty(s ...string) []string {
	out := s[:0]
	for _, v := range s {
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}
