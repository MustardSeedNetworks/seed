package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/polling"
)

// credentialCase is one stored credential and the request that stores it.
type credentialCase struct {
	field string
	of    string
	path  string
	body  string // with a %s for the credential
	clear string // the body that removes it; empty deletes a device credential
	with  string // the credential that comes and goes with it
}

func credentialCases() []credentialCase {
	const (
		settings = "/api/v1/settings"
		probes   = "/api/v1/telemetry/probes/settings"
		devices  = "/api/v1/device-credentials"
	)
	check := func(field, with, credentials string) credentialCase {
		authType, _, _ := strings.Cut(credentials, " ")
		return credentialCase{
			field: field, with: with, of: "ehr", path: probes,
			body: `{"fhirEndpoints":[{"name":"ehr","enabled":true,"baseUrl":"https://ehr.example.test/r4",` +
				`"authType":"` + authType + `","credentials":` + strings.TrimPrefix(credentials, authType+" ") + `}]}`,
			clear: `{"fhirEndpoints":[{"name":"ehr","enabled":true,"baseUrl":"https://ehr.example.test/r4",` +
				`"authType":"` + authType + `","clearCredentials":true}]}`,
		}
	}
	return []credentialCase{
		{
			field: "webhookSecret", path: settings,
			body:  `{"alerts":{"webhook":{"url":"https://hooks.example.test/a","secret":"%s"}}}`,
			clear: `{"alerts":{"webhook":{"url":""}}}`,
		},
		{
			field: "emailPassword", path: settings,
			body: `{"alerts":{"email":{"host":"mail.example.test","username":"seed","password":"%s",` +
				`"from":"seed@example.test","to":["ops@example.test"]}}}`,
			clear: `{"alerts":{"email":{"host":""}}}`,
		},
		{
			field: "trapCommunity", path: settings,
			body:  `{"alerts":{"trap":{"host":"nms.example.test","community":"%s"}}}`,
			clear: `{"alerts":{"trap":{"host":""}}}`,
		},
		{
			field: "nvdApiKey", path: "/api/v1/security/vulnerabilities/settings",
			body:  `{"enabled":true,"cveDatabase":"nvd","nvdApiKey":"%s","severityThreshold":"high"}`,
			clear: `{"enabled":true,"cveDatabase":"nvd","clearNvdApiKey":true,"severityThreshold":"high"}`,
		},
		{
			field: "merakiApiKey", path: "/api/v1/integrations/meraki",
			body: `{"choice":"on","apiKey":"%s"}`, clear: `{"choice":"off","clearApiKey":true}`,
		},
		{
			field: "paloAltoApiKey", path: "/api/v1/integrations/paloalto",
			body:  `{"choice":"on","endpoint":"https://fw.example.test","apiKey":"%s"}`,
			clear: `{"choice":"off","endpoint":"https://fw.example.test","clearApiKey":true}`,
		},
		{
			field: "lifecycleClientSecret", path: "/api/v1/lifecycle/feed",
			body:  `{"choice":"on","clientId":"seed-eox","clientSecret":"%s"}`,
			clear: `{"choice":"off","clearClientSecret":true}`,
		},
		{
			field: "ssoClientSecret",
			of:    "corp",
			path:  "/api/v1/sso/settings",
			body: `{"providers":[{"id":"corp","displayName":"Corp","enabled":true,"issuer":"https://idp.example.test/",` +
				`"clientId":"original-client-id","clientSecret":"%s",` +
				`"redirectUrl":"https://seed.example.test/api/v1/sso/callback","scopes":["openid"],` +
				`"roleMap":[{"group":"netops","role":"operator"}]}]}`,
			clear: `{"providers":[]}`,
		},
		check("checkUsername", "checkPassword", `basic {"username":"%s","password":"other"}`),
		check("checkPassword", "checkUsername", `basic {"username":"other","password":"%s"}`),
		check("checkToken", "", `bearer {"bearerToken":"%s"}`),
		{field: "snmpCommunity", path: devices, body: `{"name":"core","community":"%s"}`},
		{
			field: "snmpAuthSecret", path: devices,
			body: `{"name":"core","snmpV3User":"u","snmpV3AuthProto":"SHA","snmpV3AuthSecret":"%s"}`,
		},
		{
			field: "snmpPrivSecret", with: "snmpAuthSecret", path: devices,
			body: `{"name":"core","snmpV3User":"u","snmpV3AuthProto":"SHA","snmpV3AuthSecret":"other-secret",` +
				`"snmpV3PrivProto":"AES","snmpV3PrivSecret":"%s"}`,
		},
		{field: "sshPassword", path: devices, body: `{"name":"core","sshUser":"u","sshPassword":"%s"}`},
		{field: "winrmPassword", path: devices, body: `{"name":"core","winrmUser":"u","winrmPassword":"%s"}`},
	}
}

// newestAuditEntry returns what the newest entry says of credentials, and all of
// its text.
func newestAuditEntry(t *testing.T, db *database.DB) (string, []config.CredentialChange, string) {
	t.Helper()
	var action, before, after string
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT action, old_value_json, new_value_json FROM audit_log ORDER BY id DESC LIMIT 1`).
		Scan(&action, &before, &after))
	var said struct {
		CredentialChanges []config.CredentialChange `json:"credentialChanges"`
	}
	if after != "" {
		require.NoError(t, json.Unmarshal([]byte(after), &said), after)
	}
	return action, said.CredentialChanges, before + after
}

// credentialSender sends the requests of one case to a server of its own.
type credentialSender struct {
	credentialCase

	s            *Server
	db           *database.DB
	method, path string
}

func newCredentialSender(t *testing.T, tc credentialCase) *credentialSender {
	t.Helper()
	s, db := ssoGateServerWithDB(t)
	c := &credentialSender{credentialCase: tc, s: s, db: db, method: http.MethodPut, path: tc.path}
	if c.device() {
		c.method = http.MethodPost
	}
	return c
}

func (c *credentialSender) device() bool { return c.clear == "" }

// send sends body and requires what the newest entry then says: the action if this
// is a device credential, and change, or nothing if it is empty.
func (c *credentialSender) send(t *testing.T, body, action, change string) {
	t.Helper()
	w := serveAs(c.s, withStepUp(t, c.s, authedRequest(t, c.s, c.method, c.path, "admin", body)))
	require.Less(t, w.Code, http.StatusBadRequest, w.Body)
	if c.method == http.MethodPost {
		var saved polling.Credentials
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &saved))
		c.method, c.path = http.MethodPut, c.path+"/"+saved.ID
	}
	gotAction, changes, text := newestAuditEntry(t, c.db)
	for _, secret := range []string{firstSecret, secondSecret, "enc:"} {
		require.NotContains(t, text, secret)
	}
	if c.device() {
		require.Equal(t, action, gotAction)
	}
	changes = slices.DeleteFunc(changes, func(got config.CredentialChange) bool {
		return got.Field == c.with && got.Change != config.CredentialChanged
	})
	if change == "" {
		require.Empty(t, changes)
		return
	}
	require.Equal(t, []config.CredentialChange{{Field: c.field, Of: c.of, Change: change}}, changes)
}

const firstSecret, secondSecret = "first-sentinel", "second-sentinel"

// TestChangedCredentialsAreAudited stores, keeps, replaces and removes each
// credential. The entry names the one that changed, and only that one, and holds
// neither value.
func TestChangedCredentialsAreAudited(t *testing.T) {
	for _, tc := range credentialCases() {
		t.Run(tc.field, func(t *testing.T) {
			c := newCredentialSender(t, tc)
			c.send(t, fmt.Sprintf(tc.body, firstSecret), auditDeviceSignInCreated, config.CredentialAdded)
			c.send(t, fmt.Sprintf(tc.body, firstSecret), auditDeviceSignInUpdated, "")
			c.send(t, fmt.Sprintf(tc.body, secondSecret), auditDeviceSignInUpdated, config.CredentialChanged)
			if c.device() {
				c.method = http.MethodDelete
			}
			c.send(t, tc.clear, auditDeviceSignInDeleted, config.CredentialRemoved)
		})
	}
}

// A save that leaves a check's credentials out keeps them, also when it gives the
// check another name.
func TestKeptCredentialsAreNoChange(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	const at = `"enabled":true,"baseUrl":"https://ehr.example.test/r4","authType":"bearer"`
	for i, body := range []string{
		`{"fhirEndpoints":[{"name":"ehr",` + at + `,"credentials":{"bearerToken":"` + firstSecret + `"}}]}`,
		`{"fhirEndpoints":[{"name":"ehr",` + at + `}]}`,
		`{"fhirEndpoints":[{"name":"records",` + at + `}]}`,
	} {
		w := serveAs(s, authedRequest(t, s, http.MethodPut, "/api/v1/telemetry/probes/settings", "admin", body))
		require.Equal(t, http.StatusOK, w.Code, w.Body)
		_, changes, _ := newestAuditEntry(t, db)
		require.Len(t, changes, max(0, 1-i), "save %d", i)
	}
}

func TestRestoredCredentialsAreAudited(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	before := s.configSnapshot()
	s.config.Lock()
	s.config.Integrations.Meraki.APIKey = firstSecret
	s.config.Auth.DefaultPasswordHash += "x"
	s.config.Unlock()
	s.recordRestore(authedRequest(t, s, http.MethodPost, "/api/v1/config/restore", "admin", ""), "a.json", before, true)

	action, changes, text := newestAuditEntry(t, db)
	require.Equal(t, string(auditConfigRestored), action)
	require.NotContains(t, text, firstSecret)
	require.Contains(t, changes, config.CredentialChange{Field: "merakiApiKey", Change: config.CredentialAdded})
	require.True(t, slices.ContainsFunc(changes, func(c config.CredentialChange) bool {
		return c.Field == "defaultPassword"
	}), changes)
}

// TestEveryStoredCredentialHasACase fails for a stored credential that
// TestChangedCredentialsAreAudited does not change, or that the audit log page has
// no name for. That the lists it reads are
// complete is for TestStoredCredentialsMissesNone in internal/config.
func TestEveryStoredCredentialHasACase(t *testing.T) {
	cfg := &config.Config{}
	fillTexts(t, reflect.ValueOf(&cfg.Security).Elem(), "x")
	fillTexts(t, reflect.ValueOf(&cfg.Alerts).Elem(), "x")
	fillTexts(t, reflect.ValueOf(&cfg.Auth).Elem(), "x")
	fillTexts(t, reflect.ValueOf(&cfg.Integrations).Elem(), "x")
	fillTexts(t, reflect.ValueOf(&cfg.Lifecycle).Elem(), "x")
	fillTexts(t, reflect.ValueOf(&cfg.HealthChecks).Elem(), "x")
	stored := append(cfg.StoredCredentials(), deviceCredentialSecrets(&polling.Credentials{
		SNMPCommunityCT: "x", SNMPv3AuthCT: "x", SNMPv3PrivCT: "x", SSHPasswordCT: "x", WinRMPasswordCT: "x",
	})...)
	names := map[string]map[string]string{}
	for _, language := range []string{"en", "es"} {
		text, err := os.ReadFile("../i18n/locales/" + language + "/settings.json")
		require.NoError(t, err)
		var settings struct {
			AuditLog struct {
				CredentialName map[string]string `json:"credentialName"`
			} `json:"auditLog"`
		}
		require.NoError(t, json.Unmarshal(text, &settings))
		names[language] = settings.AuditLog.CredentialName
	}
	cases := credentialCases()
	for _, credential := range stored {
		for language := range names {
			require.NotEmpty(t, names[language][credential.Field], "name %s in %s", credential.Field, language)
		}
		// Only a restore changes it: TestRestoredCredentialsAreAudited.
		if credential.Field == "defaultPassword" {
			continue
		}
		require.True(t, slices.ContainsFunc(cases, func(tc credentialCase) bool {
			return tc.field == credential.Field
		}), "add a case for %s", credential.Field)
	}
}

// A credential that the caller's client does not have is not changed, and the
// audit log does not say that it was.
func TestAbsentDeviceCredentialIsNotAudited(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	ctx := t.Context()
	require.NoError(t, db.Clients().Create(ctx, &database.Client{ID: "other", Name: "Other", Slug: "other"}))
	const theirID, unknownID = "cred-0123456789ab", "cred-ba9876543210"
	require.NoError(t, db.DeviceCredentials().Upsert(ctx, &polling.Credentials{
		ID: theirID, ClientID: "other", Name: "theirs", SNMPCommunityCT: "enc:v1:theirs",
	}))
	before, err := db.DeviceCredentials().Get(ctx, theirID, "other")
	require.NoError(t, err)

	for _, id := range []string{theirID, unknownID} {
		path := "/api/v1/device-credentials/" + id
		w := serveAs(s, authedRequest(t, s, http.MethodPut, path, "admin", `{"name":"core","community":"x"}`))
		require.Equal(t, http.StatusNotFound, w.Code, w.Body)
		w = serveAs(s, withStepUp(t, s, authedRequest(t, s, http.MethodDelete, path, "admin", "")))
		require.Equal(t, http.StatusNoContent, w.Code, w.Body)
	}

	after, err := db.DeviceCredentials().Get(ctx, theirID, "other")
	require.NoError(t, err)
	require.Equal(t, before, after)
	var entries int
	require.NoError(t, db.QueryRow(ctx,
		`SELECT count(*) FROM audit_log WHERE resource_type = 'device_credential'`).Scan(&entries))
	require.Zero(t, entries)
}
