package api

// health_check_credentials_internal_test.go follows a FHIR check's credentials
// from the save to the request that uses them, and pins that they are shown
// nowhere else.

import (
	"encoding/base64"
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
	basic := func(password string) string {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte("fhir-reader-name:"+password))
	}

	s.save(at)
	require.False(t, s.isSet())
	require.Empty(t, s.sent())

	s.save(at + `,"credentials":{"username":"fhir-reader-name","password":"fhir-first-password"}`)
	require.True(t, s.isSet())
	require.Equal(t, basic("fhir-first-password"), s.sent())
	// Ciphertext is random text, so a short value can turn up in it by chance.
	for _, plain := range []string{"fhir-reader-name", "fhir-first-password"} {
		require.NotContains(t, s.stored().ParamsJSON, plain, "sealed in the database")
	}

	s.save(`"baseUrl":"HTTPS://EHR.example:443/r4/","authType":"basic","credentialsSet":true`)
	require.Equal(t, basic("fhir-first-password"), s.sent(), "another spelling of the address keeps them")

	s.save(at + `,"credentials":{"username":"fhir-reader-name","password":"fhir-second-password"}`)
	require.Equal(t, basic("fhir-second-password"), s.sent())

	s.save(at + `,"clearCredentials":true`)
	require.False(t, s.isSet())
	require.Empty(t, s.sent())

	for name, moved := range map[string]string{
		"another host":           `"baseUrl":"https://other.example/r4","authType":"basic"`,
		"another path":           `"baseUrl":"https://ehr.example/r5","authType":"basic"`,
		"another authentication": `"baseUrl":"https://ehr.example/r4","authType":"bearer"`,
	} {
		s.save(at + `,"credentials":{"username":"fhir-reader-name","password":"fhir-first-password"}`)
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

const (
	addressUser     = "address-reader"
	addressPassword = "address-password"
)

// dirtyAddress is an address as 0.304.0 let it be saved.
func dirtyAddress(rest string) string {
	return "://" + addressUser + ":" + addressPassword + "@" + rest
}

func TestAddressesWithAPasswordAreRefused(t *testing.T) {
	s := newSignInServer(t)
	put := func(list, field, address, name string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(
			map[string]any{list: []any{map[string]any{"name": name, field: address, "enabled": true}}},
		)
		require.NoError(t, err)
		return s.put(string(body))
	}
	for list, target := range map[string][2]string{
		"httpEndpoints": {"url", "https"}, "rtspEndpoints": {"url", "rtsp"}, "fhirEndpoints": {"baseUrl", "https"},
		"ltiEndpoints": {"launchUrl", "https"}, "opcuaEndpoints": {"endpointUrl", "opc.tcp"},
	} {
		field, scheme := target[0], target[1]
		for _, password := range []string{
			"sekret", "sekret sekret", "sekret/sekret", "sekret?sekret", "sekret#sekret", "sekret@sekret", "sekret%sekret",
			`sekret"sekret`, "sekret'sekret", "sekrét-ß",
		} {
			for _, address := range []string{scheme + "://user:" + password + "@h/x", "user:" + password + "@h/x"} {
				for _, w := range []*httptest.ResponseRecorder{
					put(list, field, address, "plain"), put(list, field, address, address),
				} {
					require.Equal(t, http.StatusBadRequest, w.Code, address)
					require.Regexp(t, "holds a user name|told apart from one with a password", w.Body.String())
					require.NotContains(t, w.Body.String(), "sekr", address)
				}
			}
			w := put(list, field, scheme+"://h/x", "old "+scheme+"://user:"+password+"@h/x")
			require.Equal(t, http.StatusBadRequest, w.Code, "a clean address with the old one in its name")
		}
		w := put(list, field, scheme+"://user:sekret", "plain")
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "cannot be read")
		require.NotContains(t, w.Body.String(), "sekret")
		require.Equal(t, http.StatusOK, put(list, field, scheme+"://", "").Code, "an address not entered yet")
		require.Equal(t, http.StatusOK, put(list, field, scheme+"://h/@scope/name", "plain").Code)
		require.Equal(t, http.StatusOK, put(list, field, scheme+"://h:8443/x?mail=a@b.co", "plain").Code)
		w = put(list, field, scheme+"://h:8443/x@y", "plain")
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "told apart from one with a password")
	}
}

// What an older version left readable is gone after a start: passwords in check
// addresses, wherever they were copied, and credentials in the configuration
// file. A row or a profile that cannot be read stops none of it.
func TestReadableCheckSecretsAreDropped(t *testing.T) {
	s := newSignInServer(t)
	kinds := []string{probe.KindHTTP, probe.KindTCP, probe.KindFHIR}
	broken := "https" + dirtyAddress("h/broken")
	rows := []*database.Probe{
		{Kind: probe.KindHTTP, DisplayName: broken, Target: broken, ParamsJSON: `{"url":"` + broken},
		{Kind: probe.KindTCP, DisplayName: "ssh", Target: "h", ParamsJSON: `{"port":`},
	}
	var checks []config.HTTPEndpoint
	for _, address := range []string{
		"https" + dirtyAddress("h/web"),
		"https://" + addressUser + ":" + addressPassword + "/x@h/web",
		addressUser + ":" + addressPassword + "@h/web",
	} {
		params, err := json.Marshal(map[string]string{"name": address, "url": address})
		require.NoError(t, err)
		rows = append(rows, &database.Probe{
			Kind: probe.KindHTTP, DisplayName: address, Target: address, ParamsJSON: string(params),
		})
		checks = append(checks, config.HTTPEndpoint{Name: address, URL: address})
	}
	require.NoError(t, s.db.Probes().ReplaceProbesByKinds(t.Context(), database.DefaultClientID, kinds, rows))
	s.config.HealthChecks.HTTPEndpoints = checks
	require.NoError(t, app.NewSettings(s.persistence, s.config).SaveToActiveProfile(t.Context()))
	require.NoError(
		t,
		s.db.Profiles().Create(t.Context(), &database.Profile{ID: "a-broken", Name: "a", ConfigJSON: `{`}),
	)
	s.config.HealthChecks.FHIREndpoints = []config.FHIREndpoint{
		{Name: "ehr", BaseURL: "https://e", Password: addressPassword},
	}
	require.NoError(t, s.config.Save(s.configPath))

	require.NoError(t, app.DropCheckSecrets(t.Context(), s.persist, s.config, s.configPath))

	stored, err := s.db.Probes().ListProbes(t.Context(), "", "")
	require.NoError(t, err)
	require.Len(t, stored, len(rows))
	places := map[string]string{}
	for _, row := range stored {
		places["checks"] += row.Target + row.DisplayName + row.ParamsJSON
	}
	profile, err := s.db.Profiles().Get(t.Context(), "default")
	require.NoError(t, err)
	file, err := os.ReadFile(s.configPath)
	require.NoError(t, err)
	places["profile"], places["file"] = profile.ConfigJSON, string(file)
	for place, text := range places {
		require.Contains(t, text, "https://h/web", place)
		require.NotContains(t, text, addressPassword, place)
		require.NotContains(t, text, addressUser, place)
	}

	// The page still opens, and saving what it shows replaces the broken row.
	shown := httptest.NewRecorder()
	s.handleHealthChecksSettings(shown, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
	require.Equal(t, http.StatusOK, shown.Code)
	require.Contains(t, shown.Body.String(), "https://h/broken")
	require.Equal(t, http.StatusOK, s.put(shown.Body.String()).Code)
	stored, err = s.db.Probes().ListProbes(t.Context(), "", "")
	require.NoError(t, err)
	require.Len(t, stored, len(rows)-1)
}

// The audit trail masks credentials in recorded values, and a value it cannot
// read does not take the page down.
func TestAuditTrailMasksRecordedValues(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	passwords := []string{
		"sekret",
		"sekret sekret",
		"sekret/sekret",
		"sekret?sekret",
		"sekret#sekret",
		"sekret@sekret/sekret",
		`sekret"sekret`,
		"sekrét",
	}
	for _, password := range passwords {
		var endpoints []any
		for _, address := range []string{"https://user:" + password + "@h/web", "user:" + password + "@h/web"} {
			endpoints = append(endpoints, map[string]any{"name": address, "url": address, "expectedStatus": 200})
		}
		before, err := json.Marshal(map[string]any{"httpEndpoints": endpoints})
		require.NoError(t, err)
		require.NoError(t, db.RecordAuditLog(t.Context(), &database.AuditLogEntry{
			Action: "config.probes.updated", User: "admin", OldValueJSON: string(before),
			NewValueJSON: "https://user:" + password + "@not-json",
		}))
	}
	w := serveAs(s, authedRequest(t, s, http.MethodGet, APIVersionPrefix+"/audit", "admin", ""))
	require.Equal(t, http.StatusOK, w.Code)
	var page AuditTrailResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
	require.Len(t, page.Entries, len(passwords))
	require.Contains(t, w.Body.String(), "h/web")
	require.Contains(t, w.Body.String(), `"expectedStatus":200`)
	require.NotContains(t, w.Body.String(), "sekr")
}

// HTTP and LTI checks sign in like FHIR ones.
func TestHTTPAndLTIChecksSignIn(t *testing.T) {
	s := newSignInServer(t)
	for list, address := range map[string]string{"httpEndpoints": "url", "ltiEndpoints": "launchUrl"} {
		put := func(fields string) {
			t.Helper()
			w := s.put(`{"` + list + `":[{"name":"c","` + address + `":"https://h/x",` + fields + `"enabled":true}]}`)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		}
		shown := func() CheckSignIn {
			t.Helper()
			w := httptest.NewRecorder()
			s.handleHealthChecksSettings(w, httptest.NewRequest(http.MethodGet, "/", http.NoBody))
			var got TestsSettingsResponse
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &got))
			require.NotContains(t, w.Body.String(), "enc:")
			if list == "httpEndpoints" {
				return got.HTTPEndpoints[0].CheckSignIn
			}
			return got.LTIEndpoints[0].CheckSignIn
		}
		set := CheckSignIn{AuthType: "basic", CredentialsSet: true}

		put(`"authType":"basic","credentials":{"username":"u","password":"p"},`)
		require.Equal(t, set, shown(), list)
		put(`"authType":"basic",`)
		require.Equal(t, set, shown(), list)
		put(`"authType":"none",`)
		require.Equal(t, CheckSignIn{AuthType: "none"}, shown(), list)

		w := s.put(
			`{"` + list + `":[{"name":"c","` + address + `":"https://h/x","authType":"bearer","credentials":{"username":"u"}}]}`,
		)
		require.Equal(t, http.StatusBadRequest, w.Code)
		require.Contains(t, w.Body.String(), "check number 1 needs a bearer token")
	}
}

func TestUnknownModbusRegisterTypeIsRefused(t *testing.T) {
	s := newSignInServer(t)
	put := func(registerType string) *httptest.ResponseRecorder {
		return s.put(`{"modbusEndpoints":[{"name":"plc","host":"h","port":502,"registerType":"` + registerType + `"}]}`)
	}
	for _, known := range []string{"", "holding", "input", "coil", "discrete"} {
		require.Equal(t, http.StatusOK, put(known).Code, known)
	}
	w := put("analog")
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "Modbus check number 1")
	require.Contains(t, w.Body.String(), "modbusEndpoints.registerType")
}
