// SPDX-License-Identifier: BUSL-1.1

package app_test

import (
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

const day = 24 * time.Hour

type holdStep struct {
	name    string
	at      time.Duration // the clock, from the first step
	granted license.Tier
	unknown bool
	start   bool // a new process on the same database
	want    license.Tier
	until   time.Duration // zero for no end
	report  bool
}

func runHoldSteps(t *testing.T, persist *app.Persistence, steps []holdStep) {
	t.Helper()
	first := time.Date(2026, 12, 22, 8, 44, 11, 0, time.UTC)
	clock := first
	now := func() time.Time { return clock }
	history := app.NewLicenseHistory(persist, now)
	for _, step := range steps {
		clock = first.Add(step.at)
		var hold app.HistoryHold
		var report bool
		var err error
		if step.start {
			history = app.NewLicenseHistory(persist, now)
			hold, report, err = history.CheckAtStart(t.Context(), step.granted, !step.unknown)
		} else {
			hold, err = history.Check(t.Context(), step.granted, !step.unknown)
		}
		if err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		var until time.Time
		if step.until != 0 {
			until = first.Add(step.until)
		}
		if hold.Edition != step.want || !hold.Until.Equal(until) || report != step.report {
			t.Fatalf("%s: keeps %s until %s, report %t; want %s until %s, report %t", step.name,
				hold.Edition, hold.Until, report, step.want, until, step.report)
		}
		if history.Current() != hold {
			t.Fatalf("%s: Current() = %+v, want %+v", step.name, history.Current(), hold)
		}
	}
}

func TestLicenseHistoryHold(t *testing.T) {
	t.Parallel()
	const free, starter, pro = license.TierFree, license.TierStarter, license.TierPro
	for name, steps := range map[string][]holdStep{
		"a new Free install holds nothing": {
			{name: "start", granted: free, start: true, want: free},
			{name: "pass", at: time.Hour, granted: free, want: free},
		},
		"the drop is dated once, over restarts": {
			{name: "pro", granted: pro, start: true, want: pro},
			{name: "lost", at: day, granted: free, start: true, want: pro, until: 31 * day, report: true},
			{name: "restart", at: 5 * day, granted: free, start: true, want: pro, until: 31 * day},
			{name: "last day", at: 31*day - time.Minute, granted: free, want: pro, until: 31 * day},
			{name: "over", at: 31 * day, granted: free, want: pro, until: 32 * day},
			{name: "over, restart", at: 31*day + time.Hour, granted: free, start: true, want: pro, until: 32 * day},
			{name: "confirmed", at: 32 * day, granted: free, want: free},
			{name: "after", at: 33 * day, granted: free, start: true, want: free},
		},
		"going back up clears it": {
			{name: "pro", granted: pro, start: true, want: pro},
			{name: "lost", at: day, granted: free, want: pro, until: 31 * day},
			{name: "back", at: 20 * day, granted: pro, want: pro},
			{name: "lost again", at: 40 * day, granted: free, start: true, want: pro, until: 70 * day, report: true},
		},
		"a clock that jumps ahead and is set right": {
			{name: "pro", granted: pro, start: true, want: pro},
			{name: "lost", granted: free, want: pro, until: 30 * day},
			{name: "a year ahead", at: 365 * day, granted: free, want: pro, until: 366 * day},
			{name: "set right", at: time.Hour, granted: free, want: pro, until: 30 * day},
			{name: "ahead again", at: 400 * day, granted: free, want: pro, until: 401 * day},
		},
		"a drop dated by a wrong clock": {
			{name: "pro", granted: pro, start: true, want: pro},
			{name: "a year ahead", at: 365 * day, granted: free, want: pro, until: 395 * day},
			{name: "set right", at: day, granted: free, want: pro, until: 31 * day},
		},
		"an unknown license ends no hold": {
			{name: "pro", granted: pro, start: true, want: pro},
			{name: "unreadable", at: day, granted: free, unknown: true, start: true, want: pro, report: true},
			{name: "a year later", at: 365 * day, granted: free, unknown: true, want: pro},
			{name: "known to be gone", at: 366 * day, granted: free, want: pro, until: 396 * day},
		},
		"an unknown license and no last edition": {
			{name: "start", granted: free, unknown: true, start: true, want: pro},
		},
		"a further drop has its own 30 days": {
			{name: "pro", granted: pro, start: true, want: pro},
			{name: "starter", granted: starter, want: pro, until: 30 * day},
			{name: "free", at: 29 * day, granted: free, want: pro, until: 59 * day},
			{name: "starter again", at: 30 * day, granted: starter, want: pro, until: 59 * day},
		},
		"a trial that ended while Seed ran is told at the next start": {
			{name: "trial", granted: pro, start: true, want: pro},
			{name: "ended", at: day, granted: free, want: pro, until: 31 * day},
			{name: "start", at: 2 * day, granted: free, start: true, want: pro, until: 31 * day, report: true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db, err := database.Open(dbtest.Path(t))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })

			runHoldSteps(t, app.NewPersistence(db), steps)
		})
	}
}

// TestLicenseHistoryFailsKeeping: a database that cannot say what was held must
// not lead to a purge.
func TestLicenseHistoryFailsKeeping(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatal(err)
	}
	history := app.NewLicenseHistory(app.NewPersistence(db), time.Now)
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	hold, err := history.Check(t.Context(), license.TierFree, true)
	if err == nil || hold.Edition != license.TierPro {
		t.Fatalf("Check on a closed database = %+v, %v; want Pro and an error", hold, err)
	}
}
