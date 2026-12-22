package api

// profiles_contents_internal_test.go pins what the profile and settings
// answers hold for each role: no credential for anyone, and no receiver secret
// or webhook address for a viewer.

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

func profileAnswers(t *testing.T, s *Server, user string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for path, handler := range map[string]http.HandlerFunc{
		"/profiles": s.handleProfiles, "/profiles/active": s.handleActiveProfile,
		"/profiles/export": s.handleExportProfiles, "/profiles/default": s.handleProfile,
		"/settings": s.handleSettings,
	} {
		req := newAuthedRequest(http.MethodGet, APIVersionPrefix+path, nil, user)
		req.SetPathValue("profileId", "default")
		w := httptest.NewRecorder()
		handler(w, req)
		require.Equal(t, http.StatusOK, w.Code, path)
		out[path] = w.Body.String()
	}
	return out
}

func TestProfilesAndSettingsByRole(t *testing.T) {
	s, db := newProfilesTestServer(t)
	seedRoledUser(t, db, "viewer1", roles.Viewer)
	seedRoledUser(t, db, "operator1", roles.Operator)
	s.settingsManagement = app.NewSettingsManagement(s.config, s.configPath, nil)

	s.config.HealthChecks.LDAPEndpoints = []config.LDAPEndpoint{
		{Name: "dc", Host: "dc.example", BindPassword: "check-secret"},
	}
	s.config.Alerts = config.AlertsConfig{
		Webhook: config.AlertWebhookConfig{URL: "https://hooks.example/T0/url-secret", Secret: "enc:v1:sealed"},
		Email:   config.AlertEmailConfig{Host: "mail.example", Password: "enc:v1:sealed"},
		Trap:    config.AlertTrapConfig{Host: "nms.example", Community: "enc:v1:sealed"},
	}
	require.NoError(t, app.NewSettings(s.persistence, s.config).SaveToActiveProfile(t.Context()))

	for path, body := range profileAnswers(t, s, "viewer1") {
		require.NotContains(t, body, "check-secret", path)
		require.NotContains(t, body, "url-secret", path)
		require.NotContains(t, body, "enc:", path)
		require.Contains(t, body, "https://hooks.example", path)
	}
	for path, body := range profileAnswers(t, s, "operator1") {
		require.NotContains(t, body, "check-secret", path)
		require.Contains(t, body, "url-secret", path)
	}

	stored, err := db.Profiles().Get(t.Context(), "default")
	require.NoError(t, err)
	require.NotContains(t, stored.ConfigJSON, "check-secret")
	require.Contains(t, stored.ConfigJSON, "enc:v1:sealed", "switching to the profile still needs it")
}

func TestProfileWritesLeaveCredentialsOut(t *testing.T) {
	s, db := newProfilesTestServer(t)
	const doc = `{"healthChecks":{"sql_endpoints":[{"name":"s","password":"check-secret"}]},"snmp":{"communities":["check-secret"]}}`

	send := func(method, path, id, body string, handler http.HandlerFunc) {
		t.Helper()
		req := newAuthedRequest(method, APIVersionPrefix+path, []byte(body), "admin")
		req.SetPathValue("profileId", id)
		w := httptest.NewRecorder()
		handler(w, req)
		require.Less(t, w.Code, 300, w.Body.String())
		require.NotContains(t, w.Body.String(), "check-secret", path)
	}
	send(
		http.MethodPut,
		"/profiles/default",
		"default",
		`{"name":"Default","isDefault":true,"config":`+doc+`}`,
		s.handleProfile,
	)
	send(http.MethodPatch, "/profiles/default/settings", "default", `{"snmp":{"communities":["check-secret"]}}`,
		s.handleUpdateProfileSettings)
	send(
		http.MethodPost,
		"/profiles/import",
		"",
		`{"version":"1.0","profiles":[{"name":"New","config":`+doc+`},{"name":"Default","config":`+
			doc+`}],"overwrite":true}`,
		s.handleImportProfiles,
	)
	send(http.MethodPost, "/profiles", "", `{"name":"Made","config":`+doc+`}`, s.handleProfiles)

	refused := httptest.NewRecorder()
	s.handleProfiles(refused, newAuthedRequest(http.MethodPost, APIVersionPrefix+"/profiles",
		[]byte(`{"name":"List","config":["check-secret"]}`), "admin"))
	require.Equal(t, http.StatusBadRequest, refused.Code)

	all, err := db.Profiles().List(t.Context())
	require.NoError(t, err)
	require.Len(t, all, 3)
	for _, p := range all {
		require.NotContains(t, p.ConfigJSON, "check-secret", p.Name)
	}
}
