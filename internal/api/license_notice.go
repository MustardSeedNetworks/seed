// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"cmp"
	"context"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// licenseStart is what a start found wrong with the license (seed#4408). It is
// kept for the run: the edition is fixed at start, so a file moved since then
// has not changed what Seed runs as.
type licenseStart struct {
	store   license.Store
	problem *license.Problem
	// lowerThan is the last run's edition when this run started below it.
	lowerThan license.Tier
}

// currentProblem is the start's problem, or one that came up since, such as a
// license that expired while Seed ran.
func (l *licenseStart) currentProblem(mgr *license.Manager) *license.Problem {
	if mgr == nil {
		return l.problem
	}
	return cmp.Or(l.problem, l.store.Diagnose(mgr))
}

// licenseStore is where the license manager's state lives.
func (s *Server) licenseStore() (license.Store, error) {
	if s.licenseDir != "" {
		return license.StoreAt(s.licenseDir), nil
	}
	return license.DefaultStore()
}

// reportLicense makes a license that grants nothing, or a start on a lower
// edition than the last run, loud: Seed otherwise runs as Free with nothing but
// skipped engines to show for it.
func (s *Server) reportLicense(ctx context.Context, store license.Store, problem *license.Problem) {
	log := logging.GetLogger()
	tier := license.EffectiveTier(s.licenseMgr)
	start := licenseStart{store: store, problem: problem, lowerThan: tier}

	hold, lower, err := s.licenseHistory.CheckAtStart(ctx, tier, license.Known(s.licenseMgr))
	if err != nil {
		log.WarnContext(ctx, "could not compare this run's edition with the last run's", "error", err)
	}
	last := hold.Edition
	if lower {
		start.lowerThan = last
		if start.problem == nil && s.licenseMgr != nil && !s.licenseMgr.IsActivated() {
			start.problem = store.Missing()
		}
	}
	s.licenseStart = start

	attrs := []any{"edition", tier.String()}
	if p := start.problem; p != nil {
		attrs = append(attrs, "reason", p.Reason, "file", p.File, "next_step", p.NextStep())
		if p.Cause != nil {
			attrs = append(attrs, "error", p.Cause)
		}
	}
	if !lower {
		if start.problem != nil {
			log.ErrorContext(ctx, "the stored license is not in use", attrs...)
		}
		return
	}
	attrs = append(attrs, "last_edition", last.String())
	if !hold.Until.IsZero() {
		attrs = append(attrs, "history_kept_until", hold.Until)
	}
	log.ErrorContext(ctx, "Seed started on a lower edition than the last run", attrs...)
	after := map[string]string{"edition": tier.String()}
	if p := start.problem; p != nil {
		after["reason"], after["file"] = p.Reason, p.File
	}
	if auditErr := app.NewAuditLog(s.persistence)(ctx, app.AuditRecord{
		Action:       "license.downgraded",
		User:         "system",
		ResourceType: "license",
		ResourceID:   "edition",
		Before:       map[string]string{"edition": last.String()},
		After:        after,
	}); auditErr != nil {
		log.WarnContext(ctx, "audit write failed", "action", "license.downgraded", "error", auditErr)
	}
}

// historyTier is the edition by whose limits history is purged now.
func (s *Server) historyTier(ctx context.Context) license.Tier {
	before := s.licenseHistory.Current()
	granted := s.effectiveTier()
	hold, err := s.licenseHistory.Check(ctx, granted, license.Known(s.licenseMgr))
	log := logging.GetLogger()
	switch {
	case err != nil:
		log.WarnContext(ctx, "could not tell which edition's history to keep; keeping all of it", "error", err)
	case hold.Until.IsZero() && !before.Until.IsZero() && hold.Edition < before.Edition:
		log.WarnContext(ctx, "the history of the earlier edition is no longer kept",
			"edition", hold.Edition.String(), "last_edition", before.Edition.String())
	case !hold.Until.IsZero() && !hold.Until.Equal(before.Until):
		log.WarnContext(ctx, "history is kept by the earlier edition's limits",
			"last_edition", hold.Edition.String(), "until", hold.Until)
	}
	return hold.Edition
}

// historyTierProvider is historyTier for the retention engine.
type historyTierProvider struct{ s *Server }

// HistoryTier implements retention.TierProvider.
func (p historyTierProvider) HistoryTier(ctx context.Context) license.Tier {
	return p.s.historyTier(ctx)
}
