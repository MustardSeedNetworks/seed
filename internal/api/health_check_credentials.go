package api

// health_check_credentials.go checks what a save of the health checks says
// about signing in. FHIR checks do; the others only test whether the server
// answers, so a setting that suggests otherwise is refused with that reason.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
)

// FHIRCredentials is how a FHIR check signs in: a user name and password for
// "basic", a bearer token for "bearer".
type FHIRCredentials struct {
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"`
	BearerToken string `json:"bearerToken,omitempty"`
}

const (
	fhirAuthNone   = "none"
	fhirAuthBasic  = "basic"
	fhirAuthBearer = "bearer"
	sqliteDriver   = "sqlite"
)

type unusedSettings struct {
	list, check string
	settings    []string
}

// unusedCheckSettings names the settings older versions stored for checks that
// have no use for them.
func unusedCheckSettings() []unusedSettings {
	return []unusedSettings{
		{"sqlEndpoints", "SQL", []string{"username", "password", "sslMode", "testQuery"}},
		{"fileShareEndpoints", "SMB/NFS", []string{
			"share", "path", "username", "password", "domain",
			"testReadPerformance", "testWritePerformance", "testFileSizeMb",
		}},
		{"ldapEndpoints", "LDAP", []string{"startTls", "baseDn", "bindDn", "bindPassword", "searchFilter"}},
		{"ltiEndpoints", "LTI", []string{
			"consumerKey", "consumerSecret", "ltiVersion", "clientId", "deploymentId", "platformUrl",
		}},
		{"opcuaEndpoints", "OPC UA", []string{
			"securityMode", "securityPolicy", "username", "password", "certPath", "keyPath",
		}},
	}
}

// refuseUnusedSettings answers a save that sends a setting its check does not
// use, and reports whether it did. It leaves the body for the strict decode,
// which would only say that the field is unknown.
func refuseUnusedSettings(w http.ResponseWriter, r *http.Request) bool {
	limited := http.MaxBytesReader(w, r.Body, MaxBodySizeJSON)
	body, _ := io.ReadAll(limited)
	// A body that ends in an error gives the decoder the same error.
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), limited))

	var lists map[string]json.RawMessage
	if json.Unmarshal(body, &lists) != nil {
		return false
	}
	for _, unused := range unusedCheckSettings() {
		var endpoints []map[string]json.RawMessage
		if json.Unmarshal(lists[unused.list], &endpoints) != nil {
			continue
		}
		for _, endpoint := range endpoints {
			for _, setting := range unused.settings {
				if _, sent := endpoint[setting]; sent {
					writeErr(w, r, unusedSettingError(r, unused.check, unused.list, setting))
					return true
				}
			}
		}
	}
	return false
}

func unusedSettingError(r *http.Request, check, list, setting string) *apierr.Error {
	loc := i18n.FromRequest(r)
	return apierr.New(apierr.InvalidInput,
		loc.TWithData("errors.healthChecks.unusedSetting", map[string]any{"check": check, "setting": setting}),
		loc.T("errors.healthChecks.unusedSettingHint")).WithField(list + "." + setting)
}

// checkSignInError returns why the endpoints of a save cannot be stored, or nil.
func checkSignInError(r *http.Request, req *TestsSettingsResponse) *apierr.Error {
	if refused := addressUserError(r, req); refused != nil {
		return refused
	}
	for _, e := range req.SQLEndpoints {
		if e.Database != "" && !strings.EqualFold(e.Driver, sqliteDriver) {
			return unusedSettingError(r, "SQL", "sqlEndpoints", "database")
		}
	}
	for _, e := range req.FHIREndpoints {
		if key := fhirSignInError(e); key != "" {
			loc := i18n.FromRequest(r)
			return apierr.New(apierr.InvalidInput,
				loc.TWithData(key, map[string]any{"name": e.Name}),
				loc.T(key+"Hint")).WithField("fhirEndpoints")
		}
	}
	return nil
}

// addressUserError refuses an address with a user name or password in it: every
// role sees the address. The message names the check by its place in the list,
// because an unnamed one is named after its address.
func addressUserError(r *http.Request, req *TestsSettingsResponse) *apierr.Error {
	loc := i18n.FromRequest(r)
	refuse := func(list, check, hint string, at int, texts ...string) *apierr.Error {
		if !slices.ContainsFunc(texts, func(text string) bool { return config.CleanAddress(text) != text }) {
			return nil
		}
		return apierr.New(apierr.InvalidInput,
			loc.TWithData("errors.healthChecks.addressUser", map[string]any{"check": check, "number": at + 1}),
			loc.T(hint)).WithField(list)
	}
	const (
		remove   = "errors.healthChecks.addressUserHint"
		fhirHint = "errors.healthChecks.addressUserFhirHint"
	)
	var refused *apierr.Error
	for i, e := range req.HTTPEndpoints {
		refused = cmp.Or(refused, refuse("httpEndpoints", "HTTP", remove, i, e.URL, e.Name))
	}
	for i, e := range req.RTSPEndpoints {
		refused = cmp.Or(refused, refuse("rtspEndpoints", "RTSP", remove, i, e.URL, e.Name))
	}
	for i, e := range req.FHIREndpoints {
		refused = cmp.Or(refused, refuse("fhirEndpoints", "FHIR", fhirHint, i, e.BaseURL, e.Name))
	}
	for i, e := range req.LTIEndpoints {
		refused = cmp.Or(refused, refuse("ltiEndpoints", "LTI", remove, i, e.LaunchURL, e.Name))
	}
	for i, e := range req.OPCUAEndpoints {
		refused = cmp.Or(refused, refuse("opcuaEndpoints", "OPC UA", remove, i, e.EndpointURL, e.Name))
	}
	return refused
}

// fhirSignInError names the message for an endpoint that cannot be stored. No
// message holds a credential.
func fhirSignInError(e FHIREndpointResponse) string {
	if !slices.Contains([]string{"", fhirAuthNone, fhirAuthBasic, fhirAuthBearer}, e.AuthType) {
		return "errors.healthChecks.fhirAuthType"
	}
	c := e.Credentials
	if c == nil {
		return ""
	}
	if e.ClearCredentials {
		return "errors.healthChecks.fhirSetAndClear"
	}
	switch e.AuthType {
	case fhirAuthBasic:
		if c.Username == "" || c.Password == "" || c.BearerToken != "" {
			return "errors.healthChecks.fhirBasic"
		}
	case fhirAuthBearer:
		if c.BearerToken == "" || c.Username != "" || c.Password != "" {
			return "errors.healthChecks.fhirBearer"
		}
	default:
		return "errors.healthChecks.fhirNoSignIn"
	}
	// RFC 7617 ends the user name at the first colon, and none of the three may
	// hold a control character.
	if strings.Contains(c.Username, ":") ||
		strings.ContainsFunc(c.Username+c.Password+c.BearerToken, unicode.IsControl) {
		return "errors.healthChecks.fhirCharacters"
	}
	return ""
}

// fhirEndpointConfig is the endpoint as a save stores it.
func fhirEndpointConfig(e FHIREndpointResponse) config.FHIREndpoint {
	stored := config.FHIREndpoint{
		Name: e.Name, BaseURL: e.BaseURL, AuthType: e.AuthType, Enabled: e.Enabled,
		ClearCredentials: e.ClearCredentials,
	}
	if stored.AuthType == "" {
		stored.AuthType = fhirAuthNone
	}
	if c := e.Credentials; c != nil {
		stored.Username, stored.Password, stored.BearerToken = c.Username, c.Password, c.BearerToken
	}
	return stored
}
