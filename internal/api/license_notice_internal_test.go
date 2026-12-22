// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

// startOn is one start of Seed on db with its license in dir.
func startOn(t *testing.T, db *database.DB, dir string) LicenseStatusResponse {
	t.Helper()
	s := &Server{licenseDir: dir, persist: app.NewPersistence(db)}
	s.initLicense()

	rec := httptest.NewRecorder()
	s.handleLicenseStatus(rec, httptest.NewRequest(http.MethodGet, "/api/v1/license", nil))
	var resp LicenseStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return resp
}

func downgradeAudits(t *testing.T, db *database.DB) int {
	t.Helper()
	var n int
	if err := db.QueryRow(t.Context(),
		`SELECT COUNT(*) FROM audit_log WHERE action = 'license.downgraded'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestStartOnALowerEditionIsReported pins seed#4408: a run that starts below the
// last one's edition says so in the API and the audit log, and names the fix.
func TestStartOnALowerEditionIsReported(t *testing.T) {
	db, dir := newTestDB(t), t.TempDir()

	if resp := startOn(t, db, dir); resp.Reason != "" || resp.PreviousTier != "" {
		t.Fatalf("a host that never had a license reports %+v", resp)
	}
	mgr, err := license.NewManagerWithDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if res := mgr.StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
	if resp := startOn(t, db, dir); !resp.Activated || resp.Reason != "" || resp.PreviousTier != "" {
		t.Fatalf("licensed start reports %+v", resp)
	}
	if n := downgradeAudits(t, db); n != 0 {
		t.Fatalf("%d downgrade audits before any downgrade", n)
	}

	if rmErr := os.Remove(licensetest.Path(dir)); rmErr != nil {
		t.Fatal(rmErr)
	}
	resp := startOn(t, db, dir)
	if resp.Reason != license.ReasonMissing || resp.PreviousTier != license.TierPro.String() {
		t.Fatalf("start without the license reports %+v", resp)
	}
	if resp.Fix == nil || resp.Fix.File != licensetest.Path(dir) ||
		!strings.Contains(resp.Fix.Command, "seed license activate") {
		t.Errorf("fix = %+v", resp.Fix)
	}
	if n := downgradeAudits(t, db); n != 1 {
		t.Errorf("%d downgrade audits, want 1", n)
	}

	if again := startOn(t, db, dir); again.PreviousTier != "" || again.Reason != "" {
		t.Errorf("a second Free start still reports %+v", again)
	}
}

// TestUnusableLicenseIsReportedOnEveryStart: unlike the edition change, a file
// that is there and cannot be used is reported for as long as it is there.
func TestUnusableLicenseIsReportedOnEveryStart(t *testing.T) {
	db, dir := newTestDB(t), t.TempDir()
	if err := os.WriteFile(licensetest.Path(dir), []byte("damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		resp := startOn(t, db, dir)
		if resp.Reason != "malformed" || resp.Fix == nil || resp.Fix.File != licensetest.Path(dir) {
			t.Fatalf("reports %+v", resp)
		}
	}
}
