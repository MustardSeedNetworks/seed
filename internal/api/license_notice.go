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
func (s *Server) reportLicense(ctx context.Context, store license.Store) {
	log := logging.GetLogger()
	tier := license.EffectiveTier(s.licenseMgr)
	start := licenseStart{store: store, problem: store.Diagnose(s.licenseMgr), lowerThan: tier}

	last, err := app.RecordLicenseTier(ctx, s.persist, tier)
	if err != nil {
		log.WarnContext(ctx, "could not compare this run's edition with the last run's", "error", err)
	}
	if last > tier {
		start.lowerThan = last
		if start.problem == nil && !s.licenseMgr.IsActivated() {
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
	if last <= tier {
		if start.problem != nil {
			log.ErrorContext(ctx, "the stored license is not in use", attrs...)
		}
		return
	}
	log.ErrorContext(ctx, "Seed started on a lower edition than the last run",
		append(attrs, "last_edition", last.String())...)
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
