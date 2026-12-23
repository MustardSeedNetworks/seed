// SPDX-License-Identifier: BUSL-1.1

package app_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const day = 24 * time.Hour

func holdStart() time.Time { return time.Date(2026, 12, 22, 8, 44, 11, 0, time.UTC) }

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
	clock := holdStart()
	now := func() time.Time { return clock }
	history := app.NewLicenseHistory(persist, now)
	for _, step := range steps {
		clock = holdStart().Add(step.at)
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
			until = holdStart().Add(step.until)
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

// updatedDB is a database an older release made: nothing in it says it is new.
func updatedDB(t testing.TB) *database.DB {
	t.Helper()
	db := dbtest.Open(t)
	if err := db.Settings().Delete(t.Context(), database.SettingKeyNewDatabase); err != nil {
		t.Fatal(err)
	}
	return db
}

// newDB is a database created when the steps begin.
func newDB(t testing.TB) *database.DB {
	t.Helper()
	db := dbtest.Open(t)
	markNewAt(t, db, holdStart())
	return db
}

func markNewAt(t testing.TB, db *database.DB, at time.Time) {
	t.Helper()
	if _, err := db.Exec(t.Context(), `UPDATE settings SET updated_at = ? WHERE key = ?`,
		at.Format(time.RFC3339), database.SettingKeyNewDatabase); err != nil {
		t.Fatal(err)
	}
}

func TestLicenseHistoryHold(t *testing.T) {
	t.Parallel()
	const free, starter, pro = license.TierFree, license.TierStarter, license.TierPro
	for name, steps := range map[string][]holdStep{
		"no last edition, and no license": {
			{name: "start", granted: free, start: true, want: pro, until: 30 * day},
			{name: "restart", at: day, granted: free, start: true, want: pro, until: 30 * day},
			{name: "over", at: 30 * day, granted: free, want: pro, until: 31 * day},
			{name: "confirmed", at: 31 * day, granted: free, want: free},
			{name: "after", at: 32 * day, granted: free, start: true, want: free},
		},
		"no last edition, and the license comes back": {
			{name: "start", granted: free, start: true, want: pro, until: 30 * day},
			{name: "back", at: day, granted: pro, start: true, want: pro},
			{name: "lost", at: 2 * day, granted: free, start: true, want: pro, until: 32 * day, report: true},
		},
		"no last edition, and Starter lost later": {
			{name: "start", granted: starter, start: true, want: pro, until: 30 * day},
			{name: "lost", at: 5 * day, granted: free, start: true, want: pro, until: 35 * day, report: true},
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
			{name: "set right", at: day, granted: free, want: pro, until: 395 * day},
		},
		"a clock that jumps back and is set right": {
			{name: "pro", at: 100 * day, granted: pro, start: true, want: pro},
			{name: "starter", at: 100 * day, granted: starter, want: pro, until: 130 * day},
			{name: "jumped back", granted: starter, want: pro, until: 130 * day},
			{name: "a further drop", granted: free, start: true, want: pro, until: 130 * day, report: true},
			{name: "set right", at: 101 * day, granted: free, want: pro, until: 131 * day},
			{name: "over", at: 131 * day, granted: free, want: pro, until: 132 * day},
			{name: "jumped back again", granted: free, want: pro, until: 131 * day},
			{name: "right again", at: 132 * day, granted: free, want: pro, until: 133 * day},
		},
		"an unknown license ends no hold": {
			{name: "pro", granted: pro, start: true, want: pro},
			{name: "unreadable", at: day, granted: free, unknown: true, start: true, want: pro, report: true},
			{name: "a year later", at: 365 * day, granted: free, unknown: true, want: pro},
			{name: "known to be gone", at: 366 * day, granted: free, want: pro, until: 396 * day},
		},
		"an unknown license and no last edition": {
			{name: "start", granted: free, unknown: true, start: true, want: pro},
			{name: "a year later", at: 365 * day, granted: free, unknown: true, want: pro},
			{name: "known to be gone", at: 366 * day, granted: free, want: pro, until: 396 * day},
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
			runHoldSteps(t, app.NewPersistence(updatedDB(t)), steps)
		})
	}
}

// TestLicenseHistoryNewDatabase: a new install has no history of an earlier
// edition, so it starts on its own. That holds for the first known license only.
func TestLicenseHistoryNewDatabase(t *testing.T) {
	t.Parallel()
	const free, starter, pro = license.TierFree, license.TierStarter, license.TierPro
	for name, steps := range map[string][]holdStep{
		"Free": {
			{name: "start", granted: free, start: true, want: free},
			{name: "a pass", granted: free, want: free},
			{name: "restart", at: day, granted: free, start: true, want: free},
		},
		"Free, then a trial that ends": {
			{name: "start", granted: free, start: true, want: free},
			{name: "trial", at: day, granted: pro, want: pro},
			{name: "ended", at: 15 * day, granted: free, start: true, want: pro, until: 45 * day, report: true},
			{name: "over", at: 45 * day, granted: free, want: pro, until: 46 * day},
			{name: "confirmed", at: 46 * day, granted: free, want: free},
		},
		"Starter, then lost": {
			{name: "start", granted: starter, start: true, want: starter},
			{name: "lost", at: day, granted: free, start: true, want: starter, until: 31 * day, report: true},
		},
		"a license that cannot be read": {
			{name: "start", granted: free, unknown: true, start: true, want: pro},
			{name: "a year later", at: 365 * day, granted: free, unknown: true, want: pro},
			{name: "known to be gone", at: 366 * day, granted: free, start: true, want: pro, until: 396 * day},
		},
		"a license that cannot be read, then can": {
			{name: "start", granted: free, unknown: true, start: true, want: pro},
			{name: "read", at: day, granted: pro, want: pro},
			{name: "lost", at: 2 * day, granted: free, want: pro, until: 32 * day},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runHoldSteps(t, app.NewPersistence(newDB(t)), steps)
		})
	}
}

// TestLicenseHistoryStaleMark: an older release leaves the mark alone and records
// history beside it, so a mark says nothing after a day, or by a clock before it.
func TestLicenseHistoryStaleMark(t *testing.T) {
	t.Parallel()
	const free, pro = license.TierFree, license.TierPro
	for name, tc := range map[string]struct {
		marked time.Duration // from the first step
		step   holdStep
	}{
		"a day old":             {-day, holdStep{granted: free, want: free}},
		"older than a day":      {-day - time.Second, holdStep{granted: free, want: pro, until: 30 * day}},
		"dated after the clock": {time.Second, holdStep{granted: free, want: pro, until: 30 * day}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := dbtest.Open(t)
			markNewAt(t, db, holdStart().Add(tc.marked))
			tc.step.name, tc.step.start = "start", true
			again := tc.step
			again.name = "restart"
			runHoldSteps(t, app.NewPersistence(db), []holdStep{tc.step, again})
		})
	}
}

// TestLicenseHistoryMarkIsOneKey: a setting whose key only looks like the mark's
// does not make a database new.
func TestLicenseHistoryMarkIsOneKey(t *testing.T) {
	t.Parallel()
	db := updatedDB(t)
	key := database.SettingKeyNewDatabase
	for _, other := range []string{key + ".at", key + "er", key[:len(key)-1], "x" + key} {
		if err := db.Settings().Set(t.Context(), other, "true"); err != nil {
			t.Fatal(err)
		}
		markAt := `UPDATE settings SET updated_at = ? WHERE key = ?`
		if _, err := db.Exec(t.Context(), markAt, holdStart().Format(time.RFC3339), other); err != nil {
			t.Fatal(err)
		}
	}
	runHoldSteps(t, app.NewPersistence(db), []holdStep{
		{name: "start", granted: license.TierFree, start: true, want: license.TierPro, until: 30 * day},
	})
}

// TestLicenseHistoryRestored: a restored backup is as new, or as old, as the
// database it was made from.
func TestLicenseHistoryRestored(t *testing.T) {
	t.Parallel()
	const free, pro = license.TierFree, license.TierPro
	restore := func(t *testing.T, db *database.DB) *database.DB {
		t.Helper()
		path := filepath.Join(t.TempDir(), "restored.db")
		if _, err := db.Exec(t.Context(), `VACUUM INTO ?`, path); err != nil {
			t.Fatal(err)
		}
		restored, err := database.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = restored.Close() })
		return restored
	}
	for name, tc := range map[string]struct {
		db     func(testing.TB) *database.DB
		before []holdStep
		after  holdStep
	}{
		"new, never started": {
			db: newDB, after: holdStep{granted: free, want: free},
		},
		"new, started as Free": {
			db: newDB, before: []holdStep{{granted: free, start: true, want: free}},
			after: holdStep{granted: free, want: free},
		},
		"during a trial": {
			db: newDB, before: []holdStep{{granted: pro, start: true, want: pro}},
			after: holdStep{granted: free, want: pro, until: 30 * day, report: true},
		},
		"from a release that stored no edition": {
			db: updatedDB, after: holdStep{granted: free, want: pro, until: 30 * day},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			db := tc.db(t)
			runHoldSteps(t, app.NewPersistence(db), tc.before)
			tc.after.start = true
			runHoldSteps(t, app.NewPersistence(restore(t, db)), []holdStep{tc.after})
		})
	}
}

// TestLicenseHistoryClockBehind: a computer without a battery clock starts in the
// past, and sees the drop there. Seed was off for 40 days, so a hold dated by the
// newest record would be over too.
func TestLicenseHistoryClockBehind(t *testing.T) {
	const free, pro = license.TierFree, license.TierPro
	const boot = -26 * 365 * day
	newest := holdStart().Add(-40 * day)
	exec := func(t *testing.T, db *database.DB, sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	for name, record := range map[string]func(t *testing.T, db *database.DB){
		"behind the newest audit entry": func(t *testing.T, db *database.DB) {
			exec(t, db, `INSERT INTO audit_log (action, timestamp) VALUES ('test', ?)`, newest.Format(time.RFC3339))
		},
		"behind the newest sample": func(t *testing.T, db *database.DB) {
			exec(t, db, `INSERT INTO metric_series (id, client_id, target_kind, target_id, metric_type, unit)
				VALUES (1, 'default', 'interface', 'a:1', 'if_in_octets', 'B')`)
			exec(t, db, `INSERT INTO metric_samples (series_id, ts, value) VALUES (1, ?, 1)`, newest.Unix())
		},
		"behind the build": func(t *testing.T, _ *database.DB) {
			v, at := version.Version, version.BuildTime
			version.Version, version.BuildTime = "v1.0.0", newest.Format(time.RFC3339)
			t.Cleanup(func() { version.Version, version.BuildTime = v, at })
		},
	} {
		t.Run(name, func(t *testing.T) {
			db := updatedDB(t)
			record(t, db)
			runHoldSteps(t, app.NewPersistence(db), []holdStep{
				{name: "boot", at: boot, granted: free, start: true, want: pro, until: -10 * day},
				{name: "an hour on", at: boot + time.Hour, granted: free, want: pro, until: -10 * day},
				{name: "clock set", granted: free, want: pro, until: 30 * day},
				{name: "boot again", at: boot, granted: free, start: true, want: pro, until: 30 * day},
				{name: "last day", at: 30*day - time.Minute, granted: free, want: pro, until: 30 * day},
				{name: "over", at: 30 * day, granted: free, want: pro, until: 31 * day},
				{name: "confirmed", at: 31 * day, granted: free, want: free},
			})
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

// TestLicenseHistoryRefusesAnUnknownEdition: a stored number that is no edition
// says nothing about what was held.
func TestLicenseHistoryRefusesAnUnknownEdition(t *testing.T) {
	t.Parallel()
	for _, stored := range []string{"-1", "3", "pro"} {
		db, err := database.Open(dbtest.Path(t))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		if err = db.Settings().Set(t.Context(), "license.last_tier", stored); err != nil {
			t.Fatal(err)
		}
		hold, err := app.NewLicenseHistory(app.NewPersistence(db), time.Now).Check(t.Context(), license.TierFree, true)
		if err == nil || hold.Edition != license.TierPro {
			t.Fatalf("Check with %q stored = %+v, %v; want Pro and an error", stored, hold, err)
		}
	}
}
