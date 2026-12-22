// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

const restorePath = "/api/v1/config/restore"

// restoreServer is a server whose one backup maps a sign-on group to
// administrator, and whose live configuration no longer does.
func restoreServer(t *testing.T) (*Server, *database.DB, string) {
	t.Helper()
	s, db := stepUpServer(t)
	s.config.Auth.SSO.Providers = []config.SSOProviderConfig{{
		ID: "corp", Enabled: true, Issuer: grantIssuer, ClientID: "seed", ClientSecret: auditSecret,
		RedirectURL: "https://seed.example.test/api/v1/sso/callback",
		RoleMap:     []config.SSORoleMapping{{Group: "everyone", Role: roles.Admin}},
	}}
	if err := s.config.Save(s.configPath); err != nil {
		t.Fatalf("save: %v", err)
	}
	backup, err := s.configBackups.Create()
	if err != nil {
		t.Fatalf("create backup: %v", err)
	}
	s.config.Auth.SSO.Providers = nil
	if err = s.config.Save(s.configPath); err != nil {
		t.Fatalf("save: %v", err)
	}
	return s, db, backup.Name
}

func mapsAGroup(s *Server) bool {
	s.config.RLock()
	defer s.config.RUnlock()
	return slices.ContainsFunc(s.config.Auth.SSO.Providers, func(p config.SSOProviderConfig) bool {
		return len(p.RoleMap) > 0
	})
}

// TestConfigRestoreNeedsAnAdministratorAtTheKeyboard: a backup holds the
// sign-on role map, so restoring one takes what saving that map takes.
func TestConfigRestoreNeedsAnAdministratorAtTheKeyboard(t *testing.T) {
	s, db, backup := restoreServer(t)
	ss := newBrowsers(s)
	body := jsonBody(t, RestoreRequest{BackupName: backup})
	request := func(user string) *http.Request { return ss.request(t, http.MethodPost, restorePath, user, body) }

	if w := serveRouted(s, withStepUp(t, s, request("oper"))); w.Code != http.StatusForbidden {
		t.Errorf("operator: %d %s, want 403", w.Code, w.Body)
	}
	if w := serveRouted(s, request("admin")); !isStepUpRefusal(t, w) {
		t.Errorf("administrator without a step-up: %d %s, want the step-up refusal", w.Code, w.Body)
	}
	if mapsAGroup(s) {
		t.Fatal("a refused restore changed the sign-on role map")
	}

	if w := serveRouted(s, withStepUp(t, s, request("admin"))); w.Code != http.StatusOK {
		t.Fatalf("administrator with a step-up: %d %s, want 200", w.Code, w.Body)
	}
	if !mapsAGroup(s) {
		t.Error("the restore did not bring the role map back")
	}

	entries, err := db.GetAuditLogs(t.Context(), database.AuditLogOptions{Limit: 10})
	if err != nil {
		t.Fatalf("GetAuditLogs: %v", err)
	}
	i := slices.IndexFunc(entries, func(e *database.AuditLogEntry) bool { return e.Action == "config.restored" })
	if i < 0 {
		t.Fatalf("no config.restored record in %d entries", len(entries))
	}
	e := entries[i]
	if e.User != "admin" || e.ResourceID != backup {
		t.Errorf("record = %s on %s, want admin on %s", e.User, e.ResourceID, backup)
	}
	if !strings.Contains(e.NewValueJSON, `"changedSections":["auth"]`) ||
		!strings.Contains(e.NewValueJSON, "everyone") || strings.Contains(e.OldValueJSON, "everyone") {
		t.Errorf("record does not say what changed: before %s, after %s", e.OldValueJSON, e.NewValueJSON)
	}
	if strings.Contains(e.OldValueJSON+e.NewValueJSON, auditSecret) {
		t.Error("the client secret reached the audit log")
	}
}
