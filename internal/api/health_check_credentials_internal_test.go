package api

// health_check_credentials_internal_test.go follows a FHIR check's credentials
// from the save to the request that uses them, and pins that they are shown
// nowhere else.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/probe"
	"github.com/MustardSeedNetworks/seed/internal/probe/checkers"
)

type signInServer struct {
	*Server

	db *database.DB
	t  *testing.T
}

func newSignInServer(t *testing.T) signInServer {
	t.Helper()
	s, db := newHealthSettingsServer(t)
	return signInServer{Server: s, db: db, t: t}
}

func (s signInServer) put(body string) *httptest.ResponseRecorder {
	s.t.Helper()
	w := httptest.NewRecorder()
	s.handleHealthChecksSettings(w, httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body)))
	return w
}

// save puts one FHIR check, given as the fields after its name.
func (s signInServer) save(fields string) {
	s.t.Helper()
	w := s.put(`{"fhirEndpoints":[{"name":"ehr","enabled":true,` + fields + `}]}`)
	require.Equal(s.t, http.StatusOK, w.Code, w.Body.String())
}

func (s signInServer) isSet() bool {
	s.t.Helper()
	w := httptest.NewRecorder()
	s.handleHealthChecksSettings(w, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	require.Equal(s.t, http.StatusOK, w.Code)
	require.NotContains(s.t, w.Body.String(), "enc:")
	var got TestsSettingsResponse
	require.NoError(s.t, json.Unmarshal(w.Body.Bytes(), &got))
	require.Len(s.t, got.FHIREndpoints, 1)
	require.Nil(s.t, got.FHIREndpoints[0].Credentials)
	return got.FHIREndpoints[0].CredentialsSet
}

func (s signInServer) stored() *database.Probe {
	s.t.Helper()
	rows, err := s.db.Probes().ListProbes(s.t.Context(), "", probe.KindFHIR)
	require.NoError(s.t, err)
	require.Len(s.t, rows, 1)
	return rows[0]
}

// sent runs the stored check against a server and returns the Authorization
// header it gets.
func (s signInServer) sent() string {
	s.t.Helper()
	header := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"resourceType":"CapabilityStatement"}`))
	}))
	defer server.Close()
	row := s.stored()
	result := checkers.NewFHIRChecker(app.NewCheckSecretOpener(s.config)).Run(s.t.Context(), probe.Probe{
		Kind: row.Kind, Target: server.URL, Params: json.RawMessage(row.ParamsJSON),
	})
	require.NotContains(s.t, result.Error+string(result.Metadata), "enc:")
	return header
}

func TestFHIRCredentialsAreKeptReplacedAndCleared(t *testing.T) {
	s := newSignInServer(t)
	const at = `"baseUrl":"https://ehr.example/r4","authType":"basic"`

	s.save(at)
	require.False(t, s.isSet())
	require.Empty(t, s.sent())

	s.save(at + `,"credentials":{"username":"reader","password":"p1"}`)
	require.True(t, s.isSet())
	require.Equal(t, "Basic cmVhZGVyOnAx", s.sent())
	for _, plain := range []string{"reader", "p1"} {
		require.NotContains(t, s.stored().ParamsJSON, plain, "sealed in the database")
	}

	s.save(`"baseUrl":"HTTPS://EHR.example:443/r4/","authType":"basic","credentialsSet":true`)
	require.Equal(t, "Basic cmVhZGVyOnAx", s.sent(), "another spelling of the address keeps them")

	s.save(at + `,"credentials":{"username":"reader","password":"p2"}`)
	require.Equal(t, "Basic cmVhZGVyOnAy", s.sent())

	s.save(at + `,"clearCredentials":true`)
	require.False(t, s.isSet())
	require.Empty(t, s.sent())

	for name, moved := range map[string]string{
		"another host":           `"baseUrl":"https://other.example/r4","authType":"basic"`,
		"another path":           `"baseUrl":"https://ehr.example/r5","authType":"basic"`,
		"another authentication": `"baseUrl":"https://ehr.example/r4","authType":"bearer"`,
	} {
		s.save(at + `,"credentials":{"username":"reader","password":"p1"}`)
		s.save(moved)
		require.False(t, s.isSet(), name)
	}

	s.save(`"baseUrl":"https://ehr.example/r4","authType":"bearer","credentials":{"bearerToken":"t0k"}`)
	require.Equal(t, "Bearer t0k", s.sent())
}

func TestHealthCheckSaveRefusals(t *testing.T) {
	s := newSignInServer(t)
	s.save(`"baseUrl":"https://e","authType":"bearer","credentials":{"bearerToken":"kept"}`)
	sealed := struct {
		Token string `json:"bearer_token"`
	}{}
	require.NoError(t, json.Unmarshal([]byte(s.stored().ParamsJSON), &sealed))

	fhir := func(fields string) string {
		return `{"fhirEndpoints":[{"name":"ehr","baseUrl":"https://e",` + fields + `}]}`
	}
	for body, reason := range map[string]string{
		`{"sqlEndpoints":[{"name":"d","driver":"mysql","host":"h","port":1,"username":"never-shown"}]}`: "takes no username",
		`{"sqlEndpoints":[{"name":"d","driver":"mysql","host":"h","port":1,"database":"x"}]}`:           "takes no database",
		`{"ldapEndpoints":[{"bindPassword":"never-shown"}]}`:                                            "LDAP check only tests",
		`{"fileShareEndpoints":[{"testReadPerformance":true}]}`:                                         "takes no testReadPerformance",
		`{"ltiEndpoints":[{"consumerSecret":"never-shown"}]}`:                                           "takes no consumerSecret",
		`{"opcuaEndpoints":[{"securityMode":"None"}]}`:                                                  "takes no securityMode",
		fhir(`"authType":"oauth2"`):                                                                     "kind of authentication",
		fhir(`"authType":"none","credentials":{"bearerToken":"never-shown"}`):                           "does not sign in",
		fhir(`"authType":"basic","credentials":{"username":"u"}`):                                       "needs a user name and a password",
		fhir(`"authType":"bearer","credentials":{"username":"u","password":"never-shown"}`):             "needs a bearer token",
		fhir(`"authType":"bearer","credentials":{"bearerToken":"never-shown\n"}`):                       "cannot be sent",
		fhir(`"authType":"basic","credentials":{"username":"a:b","password":"never-shown"}`):            "cannot be sent",
		fhir(`"authType":"bearer","clearCredentials":true,"credentials":{"bearerToken":"x"}`):           "both sets and clears",
		fhir(`"authType":"bearer","credentials":{"bearerToken":"` + sealed.Token + `"}`):                "already encrypted",
	} {
		w := s.put(body)
		require.Equal(t, http.StatusBadRequest, w.Code, body)
		require.Contains(t, w.Body.String(), reason, body)
		require.NotContains(t, w.Body.String(), "never-shown", body)
		require.NotContains(t, w.Body.String(), "enc:", body)
	}
	require.Equal(t, "Bearer kept", s.sent(), "a refused save changes nothing")
	require.Equal(
		t,
		http.StatusOK,
		s.put(`{"sqlEndpoints":[{"name":"f","driver":"sqlite","host":"h","database":"/x.db"}]}`).Code,
	)
	require.Equal(t, http.StatusBadRequest, s.put(`{"sqlEndpoints":`).Code)
}

func TestAnUnreadableCheckCredentialIsNotSent(t *testing.T) {
	s := newSignInServer(t)
	s.save(`"baseUrl":"https://e","authType":"bearer","credentials":{"bearerToken":"t"}`)
	require.NoError(t, s.config.InitCredentialKeyring(t.TempDir()))
	require.Empty(t, s.sent())
}

const addressPassword = "uri-secret"

// dirtyAddress is an address as 0.304.0 let it be saved.
func dirtyAddress(rest string) string { return "://reader:" + addressPassword + "@" + rest }

func TestAddressesWithAPasswordAreRefused(t *testing.T) {
	s := newSignInServer(t)
	for list, endpoint := range map[string]string{
		"httpEndpoints":  `"url":"https` + dirtyAddress("h/x") + `"`,
		"rtspEndpoints":  `"url":"rtsp` + dirtyAddress("h/x") + `"`,
		"fhirEndpoints":  `"baseUrl":"https` + dirtyAddress("h/x") + `","authType":"none"`,
		"ltiEndpoints":   `"launchUrl":"https` + dirtyAddress("h/x") + `"`,
		"opcuaEndpoints": `"endpointUrl":"opc.tcp` + dirtyAddress("h:4840") + `"`,
	} {
		for _, name := range []string{"plain", "https" + dirtyAddress("h/x")} {
			w := s.put(`{"` + list + `":[{"name":"` + name + `",` + endpoint + `}]}`)
			require.Equal(t, http.StatusBadRequest, w.Code, list)
			require.Contains(t, w.Body.String(), "holds a user name or password", list)
			require.NotContains(t, w.Body.String(), addressPassword, list)
		}
	}
	w := s.put(`{"httpEndpoints":[{"name":"https` + dirtyAddress("h/x") + `","url":"https://h/x"}]}`)
	require.Equal(t, http.StatusBadRequest, w.Code, "a clean address with the old one as its name")
}

// What an older version left readable is gone after a start: passwords in check
// addresses, wherever they were copied, and credentials in the configuration file.
func TestReadableCheckSecretsAreDropped(t *testing.T) {
	s := newSignInServer(t)
	web := "https" + dirtyAddress("h/web")
	require.NoError(t, s.db.Probes().ReplaceProbesByKinds(t.Context(), database.DefaultClientID,
		[]string{probe.KindHTTP}, []*database.Probe{{
			Kind: probe.KindHTTP, DisplayName: web, Target: web, ParamsJSON: `{"name":"` + web + `","url":"` + web + `"}`,
		}}))
	s.config.HealthChecks.HTTPEndpoints = []config.HTTPEndpoint{{Name: web, URL: web}}
	require.NoError(t, app.NewSettings(s.persistence, s.config).SaveToActiveProfile(t.Context()))
	s.config.HealthChecks.FHIREndpoints = []config.FHIREndpoint{{Name: "ehr", BaseURL: "https://e", Password: addressPassword}}
	require.NoError(t, s.config.Save(s.configPath))

	require.NoError(t, app.DropCheckSecrets(t.Context(), s.persist, s.config, s.configPath))

	rows, err := s.db.Probes().ListProbes(t.Context(), "", probe.KindHTTP)
	require.NoError(t, err)
	profile, err := s.db.Profiles().Get(t.Context(), "default")
	require.NoError(t, err)
	file, err := os.ReadFile(s.configPath)
	require.NoError(t, err)
	for place, text := range map[string]string{
		"check": rows[0].Target + rows[0].DisplayName + rows[0].ParamsJSON, "profile": profile.ConfigJSON, "file": string(file),
	} {
		require.Contains(t, text, "https://h/web", place)
		require.NotContains(t, text, addressPassword, place)
	}
}

// Audit records stay as they were written, so the page that lists them hides
// the password, and one it cannot read does not take the page down.
func TestAuditTrailHidesAddressPasswords(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	require.NoError(t, db.RecordAuditLog(t.Context(), &database.AuditLogEntry{
		Action: "config.probes.updated", User: "admin",
		OldValueJSON: `{"httpEndpoints":[{"url":"https` + dirtyAddress("h/web") + `"}]}`,
		NewValueJSON: "https" + dirtyAddress("not-json"),
	}))
	w := serveAs(s, authedRequest(t, s, http.MethodGet, APIVersionPrefix+"/audit", "admin", ""))
	require.Equal(t, http.StatusOK, w.Code)
	var page AuditTrailResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Len(t, page.Entries, 1)
	require.Contains(t, w.Body.String(), "h/web")
	require.NotContains(t, w.Body.String(), addressPassword)
}
