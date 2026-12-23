// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

// startAndPurge is one start of Seed on db with its license in dir, and the
// retention engine's first pass over the real tables.
func startAndPurge(t *testing.T, db *database.DB, dir string) *Server {
	t.Helper()
	persist := app.NewPersistence(db)
	s := &Server{licenseDir: dir, persist: persist}
	s.initLicense()
	s.initRetentionEngine(app.NewEnginePersistence(persist).Rollups)
	s.retentionEngine.RunOnce(t.Context())
	return s
}

func addRollups(t *testing.T, db *database.DB) {
	t.Helper()
	old := time.Now().UTC().AddDate(0, 0, -20)
	for _, stmt := range []struct{ sql, bucket string }{
		{
			`INSERT INTO metrics_hourly (client_id, target_kind, target_id, interface_name, metric_type,
			hour_bucket, sample_count, avg_value, min_value, max_value)
			VALUES ('default', 'interface', 'a:1', 'a:1', 'if_in_octets', ?, 1, 1, 1, 1)`,
			old.Format("2006-01-02T15:00:00Z"),
		},
		{
			`INSERT INTO metrics_daily (client_id, target_kind, target_id, interface_name, metric_type,
			day_bucket, sample_count, avg_value, min_value, max_value)
			VALUES ('default', 'interface', 'a:1', 'a:1', 'if_in_octets', ?, 1, 1, 1, 1)`,
			old.Format(time.DateOnly),
		},
	} {
		if _, err := db.Exec(t.Context(), stmt.sql, stmt.bucket); err != nil {
			t.Fatal(err)
		}
	}
}

func wantRollups(t *testing.T, db *database.DB, when string, want int) {
	t.Helper()
	for _, table := range []string{"metrics_hourly", "metrics_daily"} {
		var n int
		if err := db.QueryRow(t.Context(), `SELECT COUNT(*) FROM `+table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != want {
			t.Fatalf("%s: %d rows in %s, want %d", when, n, table, want)
		}
	}
}

func licensed(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	mgr, err := license.NewManagerWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
	return dir
}

func historyStatus(t *testing.T, s *Server) LicenseStatusResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	s.handleLicenseStatus(rec, httptest.NewRequest(http.MethodGet, "/api/v1/license", nil))
	var resp LicenseStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return resp
}

// TestLostLicenseKeepsTheHistory pins seed#4497: the first pass of a start
// without the license used to delete every hourly and daily rollup.
func TestLostLicenseKeepsTheHistory(t *testing.T) {
	db, dir := newTestDB(t), licensed(t)
	addRollups(t, db)
	if resp := historyStatus(t, startAndPurge(t, db, dir)); resp.HistoryTier != "" || !resp.HistoryUntil.IsZero() {
		t.Fatalf("a licensed start reports %+v", resp)
	}
	wantRollups(t, db, "licensed", 1)

	saved := t.TempDir()
	if err := os.Rename(licensetest.Path(dir), licensetest.Path(saved)); err != nil {
		t.Fatal(err)
	}
	var until time.Time
	for range 2 {
		s := startAndPurge(t, db, dir)
		wantRollups(t, db, "license gone", 1)
		if s.effectiveTier() != license.TierFree {
			t.Fatalf("runs as %s without a license", s.effectiveTier())
		}
		resp := historyStatus(t, s)
		if left := time.Until(resp.HistoryUntil); resp.HistoryTier != "Pro" ||
			left > app.HistoryHoldPeriod || left < app.HistoryHoldPeriod-time.Hour {
			t.Fatalf("reports %s history until %s", resp.HistoryTier, resp.HistoryUntil)
		}
		if !until.IsZero() && !resp.HistoryUntil.Equal(until) {
			t.Fatalf("a restart moved the date from %s to %s", until, resp.HistoryUntil)
		}
		until = resp.HistoryUntil
	}

	if err := os.Rename(licensetest.Path(saved), licensetest.Path(dir)); err != nil {
		t.Fatal(err)
	}
	if resp := historyStatus(t, startAndPurge(t, db, dir)); resp.HistoryTier != "" {
		t.Fatalf("the license is back, and it still reports %+v", resp)
	}
	wantRollups(t, db, "license back", 1)
}

// TestHistoryGoesAfterTheHold: the lower edition's limits do apply in the end,
// but not on the first pass that finds the 30 days over.
func TestHistoryGoesAfterTheHold(t *testing.T) {
	db, dir := newTestDB(t), licensed(t)
	addRollups(t, db)
	startAndPurge(t, db, dir)
	if err := os.Remove(licensetest.Path(dir)); err != nil {
		t.Fatal(err)
	}
	s := startAndPurge(t, db, dir)

	clock := time.Now()
	s.licenseHistory = app.NewLicenseHistory(s.persist, func() time.Time { return clock })
	clock = clock.Add(app.HistoryHoldPeriod + time.Hour)
	s.retentionEngine.RunOnce(t.Context())
	wantRollups(t, db, "first pass after 30 days", 1)

	clock = clock.Add(24 * time.Hour)
	s.retentionEngine.RunOnce(t.Context())
	wantRollups(t, db, "a day later", 0)
}

// TestUnreadableLicenseKeepsTheHistory: a file Seed cannot use says nothing
// about the edition, whatever the clock says.
func TestUnreadableLicenseKeepsTheHistory(t *testing.T) {
	db, dir := newTestDB(t), licensed(t)
	addRollups(t, db)
	startAndPurge(t, db, dir)
	if err := os.WriteFile(licensetest.Path(dir), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := startAndPurge(t, db, dir)
	s.licenseHistory = app.NewLicenseHistory(s.persist, func() time.Time { return time.Now().AddDate(1, 0, 0) })
	for range 2 {
		s.retentionEngine.RunOnce(t.Context())
	}
	wantRollups(t, db, "damaged license", 1)
	if resp := historyStatus(t, s); resp.HistoryTier != "Pro" || !resp.HistoryUntil.IsZero() {
		t.Fatalf("reports %+v", resp)
	}
}

// TestNoStoredEditionKeepsTheHistory: a database from a release that stored no
// edition, started without its license, was purged on the first pass. Nothing
// says the edition was lower than the last run's, so no page warns of it.
func TestNoStoredEditionKeepsTheHistory(t *testing.T) {
	db, dir := newTestDB(t), t.TempDir()
	if err := db.Settings().Delete(t.Context(), database.SettingKeyNewDatabase); err != nil {
		t.Fatal(err)
	}
	addRollups(t, db)
	for range 2 {
		s := startAndPurge(t, db, dir)
		s.retentionEngine.RunOnce(t.Context())
		wantRollups(t, db, "no license, no stored edition", 1)
		resp := historyStatus(t, s)
		if resp.HistoryTier != "Pro" || resp.HistoryUntil.IsZero() || resp.PreviousTier != "" || resp.Reason != "" {
			t.Fatalf("reports %+v", resp)
		}
	}
}

// TestNewInstallNamesNoOtherEdition: a Free install that never had a license has
// no Pro history to keep, and says nothing about any (seed#4542). A trial that
// ends does leave some.
func TestNewInstallNamesNoOtherEdition(t *testing.T) {
	db := newTestDB(t)
	for range 2 {
		if resp := historyStatus(t, startAndPurge(t, db, t.TempDir())); resp.HistoryTier != "" ||
			!resp.HistoryUntil.IsZero() || resp.PreviousTier != "" || resp.Reason != "" {
			t.Fatalf("a new Free install reports %+v", resp)
		}
	}

	startAndPurge(t, db, licensed(t))
	addRollups(t, db)
	resp := historyStatus(t, startAndPurge(t, db, t.TempDir()))
	if resp.HistoryTier != "Pro" || resp.HistoryUntil.IsZero() {
		t.Fatalf("after a trial it reports %+v", resp)
	}
	wantRollups(t, db, "after a trial", 1)
}

// TestEveryStartChecksTheLicenseFirst: the start itself checks, before anything is
// recorded or purged, also when licensing does not come up. A database that was
// left counting as new would take its history for a Free install's.
func TestEveryStartChecksTheLicenseFirst(t *testing.T) {
	for name, dir := range map[string]string{
		"no license":          t.TempDir(),
		"no licensing at all": "not/absolute",
	} {
		t.Run(name, func(t *testing.T) {
			db := newTestDB(t)
			s := &Server{licenseDir: dir, persist: app.NewPersistence(db)}
			s.initLicense()
			mark, err := db.Settings().GetValue(t.Context(), database.SettingKeyNewDatabase)
			if err != nil || mark != "" {
				t.Fatalf("after the start the database is marked new: %q, %v", mark, err)
			}
			if s.licenseMgr != nil {
				return
			}
			addRollups(t, db)
			startAndPurge(t, db, t.TempDir())
			wantRollups(t, db, "recorded without licensing", 1)
		})
	}
}
