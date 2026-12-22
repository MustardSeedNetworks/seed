package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/alerts"
	"github.com/MustardSeedNetworks/seed/internal/listener"
)

// listenerHighWaterKey is the settings key holding the latest
// ObservedAt the listener alert pipeline has already processed.
const listenerHighWaterKey = "alerts.listener.high_water"

// evaluate applies every rule to evt and writes any alerts that
// match + pass suppression. Returns the count of alerts emitted.
func (p *ListenerPipeline) evaluate(ctx context.Context, evt *listener.EventRecord) int {
	now := p.now()
	count := 0
	rules := p.snapshotRules()
	for _, rule := range rules {
		if !rule.Match(evt) {
			continue
		}
		fingerprint := fingerprintFor(rule.ID, evt.SourceAddr, evt.Kind)
		suppressed, suppErr := p.suppress.IsSuppressed(ctx, fingerprint, now)
		if suppErr != nil {
			p.logger.WarnContext(ctx, "suppression check failed",
				"rule", rule.ID, "error", suppErr)
		}
		if suppressed {
			continue
		}
		// Time-windowed threshold (#1379): only fire when the rule's
		// counter crosses Threshold inside Window. Counter==nil means
		// fire on first match (legacy path).
		if rule.counter != nil {
			if !rule.counter.Hit(evt.SourceAddr, now) {
				continue
			}
		}
		alert := rule.Build(evt)
		if alert == nil {
			continue
		}
		// Same reason as the observation pipeline: the rule, not the title, is
		// what identifies why this alert fired.
		alert.Rule = rule.ID
		if writeErr := p.alerts.Create(ctx, alert); writeErr != nil {
			p.logger.WarnContext(ctx, "alert create failed",
				"rule", rule.ID, "source", evt.SourceAddr, "error", writeErr)
			continue
		}
		markErr := p.suppress.Mark(
			ctx, fingerprint, rule.ID, evt.SourceAddr, now.Add(p.suppression),
		)
		if markErr != nil {
			p.logger.WarnContext(ctx, "suppression mark failed",
				"rule", rule.ID, "error", markErr)
		}
		count++
	}
	return count
}

// fingerprintFor builds the suppression key.
func fingerprintFor(ruleID, source, kind string) string {
	h := sha256.New()
	h.Write([]byte(ruleID))
	h.Write([]byte{0x00})
	h.Write([]byte(source))
	h.Write([]byte{0x00})
	h.Write([]byte(kind))
	return hex.EncodeToString(h.Sum(nil))[:24]
}

func (p *ListenerPipeline) loadHighWater(ctx context.Context) (time.Time, error) {
	raw, err := p.settings.GetWithDefault(ctx, listenerHighWaterKey, "")
	if err != nil {
		return time.Time{}, err
	}
	if raw == "" {
		return time.Time{}, nil
	}
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse high-water %q: %w", raw, err)
	}
	return parsed, nil
}

func (p *ListenerPipeline) saveHighWater(ctx context.Context, t time.Time) error {
	return p.settings.Set(ctx, listenerHighWaterKey, t.UTC().Format(time.RFC3339Nano))
}

// pinnedListenerRules are the rules held in Go rather than in alert_rules.
// They run whatever rows are enabled: each acts on events from a listener the
// operator enabled for that purpose, a threat list or a VoIP interface, so the
// operator has already asked for its alert.
func pinnedListenerRules() []Rule {
	return []Rule{ruleFlowIndicator(), ruleVoIPQuality()}
}

// withPinned returns rules followed by the pinned rules, leaving rules
// untouched.
func withPinned(rules []Rule) []Rule {
	return append(slices.Clip(rules), pinnedListenerRules()...)
}

// ruleFlowIndicator alerts on traffic between a host and an address on the
// operator's threat indicator list (P-C5). The event's SourceAddr is the
// host, so suppression holds one alert per host per window however many
// listed addresses it reaches.
func ruleFlowIndicator() Rule {
	return Rule{
		ID: alerts.RuleFlowIndicator,
		Match: func(evt *listener.EventRecord) bool {
			return evt.Kind == listener.FlowIndicatorKind
		},
		Build: func(evt *listener.EventRecord) *alerts.Alert {
			var hit listener.FlowIndicatorHit
			if err := json.Unmarshal([]byte(evt.PayloadJSON), &hit); err != nil {
				return nil
			}
			return &alerts.Alert{
				Type:     alerts.TypeSecurity,
				Severity: alerts.SeverityCritical,
				Title:    fmt.Sprintf("%s exchanged traffic with listed address %s", hit.Host, hit.Listed),
				Message: fmt.Sprintf(
					"%s is on the threat indicator list (entry %s). Exporter %s reported %d flows, %d bytes, between %s and %s.",
					hit.Listed,
					hit.Indicator,
					hit.Exporter,
					hit.Flows,
					hit.Bytes,
					hit.FirstSeen.UTC().Format(time.RFC3339),
					hit.LastSeen.UTC().Format(time.RFC3339),
				),
				Source:   hit.Host,
				Metadata: evt.PayloadJSON,
			}
		},
	}
}

// ruleVoIPQuality alerts on a window of an RTP stream the VoIP analyser
// scored at or below its alert MOS (P-A7). The event's SourceAddr is the
// sender, so suppression holds one alert per sending host per window.
func ruleVoIPQuality() Rule {
	return Rule{
		ID: alerts.RuleVoIPQuality,
		Match: func(evt *listener.EventRecord) bool {
			return evt.Kind == listener.VoIPQualityKind
		},
		Build: func(evt *listener.EventRecord) *alerts.Alert {
			var q listener.VoIPQuality
			if err := json.Unmarshal([]byte(evt.PayloadJSON), &q); err != nil {
				return nil
			}
			return &alerts.Alert{
				Type:     alerts.TypePerformance,
				Severity: alerts.SeverityWarning,
				Title:    fmt.Sprintf("Poor call quality from %s to %s: MOS %.2f", q.Src, q.Dst, q.MOS),
				Message: fmt.Sprintf(
					"%s stream %08x on %s scored MOS %.2f (R %.1f) between %s and %s: %.2f%% loss, %.1f ms mean jitter, %.1f ms peak.",
					q.Codec,
					q.SSRC,
					q.Interface,
					q.MOS,
					q.RFactor,
					q.Start.UTC().Format(time.RFC3339),
					q.End.UTC().Format(time.RFC3339),
					q.LossPct,
					q.JitterMs,
					q.MaxJitterMs,
				),
				Source:   evt.SourceAddr,
				Metadata: evt.PayloadJSON,
			}
		},
	}
}
