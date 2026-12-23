// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	fnd "github.com/MustardSeedNetworks/roots/pkg/license"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

func postLicense(t *testing.T, handler http.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/license/x", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

func auditedServer(t *testing.T, db *database.DB, dir string) *Server {
	t.Helper()
	persistence := app.NewPersistence(db)
	return &Server{
		licenseDir: dir,
		persist:    persistence,
		auditLog:   app.NewAuditLog(func() *app.Persistence { return persistence }),
	}
}

// auditedRefusals is what the audit log says about the refused changes.
func auditedRefusals(t *testing.T, db *database.DB) string {
	t.Helper()
	var after string
	if err := db.QueryRow(
		t.Context(),
		`SELECT COALESCE(GROUP_CONCAT(new_value_json), '') FROM audit_log WHERE action = ?`,
		auditLicenseRefused,
	).Scan(&after); err != nil {
		t.Fatal(err)
	}
	return after
}

// A trial started in Settings is on disk and named by the status, and the
// running Seed keeps its edition until the restart.
func TestLicenseTrialFromSettings(t *testing.T) {
	db, dir := newTestDB(t), t.TempDir()
	s := auditedServer(t, db, dir)
	s.initLicense()

	rec := postLicense(t, s.handleLicenseTrial, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("trial: %d %s", rec.Code, rec.Body)
	}
	if got := licenseStatusJSON(t, s); got.Tier != license.TierFree.String() || got.RestartFor != trialEdition {
		t.Errorf("before the restart: %+v", got)
	}
	if got := startOn(t, db, dir); got.Tier != trialEdition || got.RestartFor != "" {
		t.Errorf("after the restart: %+v", got)
	}
	var audits int
	if err := db.QueryRow(
		t.Context(),
		`SELECT COUNT(*) FROM audit_log WHERE action = 'license.trial_started'`,
	).Scan(&audits); err != nil || audits != 1 {
		t.Errorf("audits = %d, %v", audits, err)
	}

	if again := postLicense(t, s.handleLicenseTrial, ""); again.Code != http.StatusConflict {
		t.Errorf("a second trial: %d %s", again.Code, again.Body)
	}
}

// refusedLicense is one refused change to what dir holds: it says why with
// status and message, leaves the file alone and asks for no restart.
func refusedLicense(t *testing.T, s *Server, handler http.HandlerFunc, body string, status int, message string) {
	t.Helper()
	before, _ := os.ReadFile(licensetest.Path(s.licenseDir))
	rec := postLicense(t, handler, body)
	if rec.Code != status || !strings.Contains(rec.Body.String(), message) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if after, _ := os.ReadFile(licensetest.Path(s.licenseDir)); string(after) != string(before) {
		t.Error("the refused request changed the file")
	}
	if s.licenseSaved.edition() != "" {
		t.Error("a refusal asks for a restart")
	}
}

func TestLicenseKeyRefusedFromSettings(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"", "MSN1.abc"} {
		body, err := json.Marshal(LicenseActivateRequest{LicenseKey: key})
		if err != nil {
			t.Fatal(err)
		}
		s := &Server{licenseDir: t.TempDir()}
		refusedLicense(t, s, s.handleLicenseActivate, string(body), http.StatusBadRequest, "not a complete license key")
		refusedLicense(t, s, s.handleLicenseActivate, string(body), http.StatusBadRequest, `"field":"licenseKey"`)
	}
}

func TestLicenseTrialRefusedFromSettings(t *testing.T) {
	t.Parallel()
	t.Run("spent", func(t *testing.T) {
		t.Parallel()
		fp, err := fnd.GenerateFingerprint()
		if err != nil {
			t.Fatal(err)
		}
		s := &Server{licenseDir: t.TempDir()}
		licensetest.WriteState(t, s.licenseDir, license.ActivationState{
			DeviceHash: fp.Hash(), Tier: int(license.TierPro), IsTrialMode: true,
			TrialStartedAt: time.Now().AddDate(0, 0, -license.TrialDays-1),
		})
		refusedLicense(t, s, s.handleLicenseTrial, "", http.StatusConflict, "already been used")
	})
	t.Run("a file that cannot be read", func(t *testing.T) {
		t.Parallel()
		s := &Server{licenseDir: t.TempDir()}
		if err := os.Mkdir(licensetest.Path(s.licenseDir), 0o700); err != nil {
			t.Fatal(err)
		}
		refusedLicense(t, s, s.handleLicenseTrial, "", http.StatusConflict, "does not replace it")
	})
	t.Run("a file that cannot be used", func(t *testing.T) {
		t.Parallel()
		s := &Server{licenseDir: t.TempDir()}
		if err := os.WriteFile(licensetest.Path(s.licenseDir), []byte("garbage"), 0o600); err != nil {
			t.Fatal(err)
		}
		refusedLicense(t, s, s.handleLicenseTrial, "", http.StatusConflict, "does not replace it")
	})
}
