package api

// health_check_credentials.go checks what a save of the health checks says
// about signing in. HTTP, FHIR and LTI checks can; the others only test whether
// the server answers, so a setting that suggests otherwise is refused with that
// reason.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"unicode"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/health/probemap"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/probe/checkers"
)

// CheckCredentials is what a check signs in with: a user name and password for
// "basic", a bearer token for "bearer".
type CheckCredentials struct {
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"`
	BearerToken string `json:"bearerToken,omitempty"`
}

const (
	authNone     = "none"
	authBasic    = "basic"
	authBearer   = "bearer"
	sqliteDriver = "sqlite"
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
	for i, e := range req.ModbusEndpoints {
		if _, known := checkers.ModbusFunctionCode(e.RegisterType); !known {
			loc := i18n.FromRequest(r)
			return apierr.New(apierr.InvalidInput,
				loc.TWithData("errors.healthChecks.registerType", map[string]any{"number": i + 1}),
				loc.T("errors.healthChecks.registerTypeHint")).WithField("modbusEndpoints.registerType")
		}
	}
	signIns := make([]namedSignIn, 0, len(req.HTTPEndpoints)+len(req.FHIREndpoints)+len(req.LTIEndpoints))
	for i, e := range req.HTTPEndpoints {
		signIns = append(signIns, namedSignIn{e.CheckSignIn, "HTTP", "httpEndpoints", i + 1})
	}
	for i, e := range req.FHIREndpoints {
		signIns = append(signIns, namedSignIn{e.CheckSignIn, "FHIR", "fhirEndpoints", i + 1})
	}
	for i, e := range req.LTIEndpoints {
		signIns = append(signIns, namedSignIn{e.CheckSignIn, "LTI", "ltiEndpoints", i + 1})
	}
	loc := i18n.FromRequest(r)
	for _, e := range signIns {
		if key, hint := e.refusal(); key != "" {
			return apierr.New(apierr.InvalidInput,
				loc.TWithData(key, map[string]any{"check": e.check, "number": e.number}),
				loc.T(hint)).WithField(e.list)
		}
	}
	return nil
}

// addressUserError refuses an address with a user name or password in it: every
// role sees the address. One that cannot be read may hold them as well. The
// message names the check by its place in the list, because an unnamed one is
// named after its address.
func addressUserError(r *http.Request, req *TestsSettingsResponse) *apierr.Error {
	loc := i18n.FromRequest(r)
	refuse := func(list, check, hint string, at int, address, name string) *apierr.Error {
		message := "errors.healthChecks.addressUser"
		switch {
		case config.UserIn(address) == config.MayHaveUser:
			message, hint = "errors.healthChecks.addressUnclear", "errors.healthChecks.addressUnclearHint"
		case config.UserIn(address) == config.HasUser || config.CleanText(name) != name:
		case !readableAddress(list, address):
			message, hint = "errors.healthChecks.addressInvalid", "errors.healthChecks.addressInvalidHint"
		default:
			return nil
		}
		return apierr.New(apierr.InvalidInput,
			loc.TWithData(message, map[string]any{"check": check, "number": at + 1}),
			loc.T(hint)).WithField(list)
	}
	const (
		remove = "errors.healthChecks.addressUserHint"
		enter  = "errors.healthChecks.addressUserSignInHint"
	)
	var refused *apierr.Error
	for i, e := range req.HTTPEndpoints {
		refused = cmp.Or(refused, refuse("httpEndpoints", "HTTP", enter, i, e.URL, e.Name))
	}
	for i, e := range req.RTSPEndpoints {
		refused = cmp.Or(refused, refuse("rtspEndpoints", "RTSP", remove, i, e.URL, e.Name))
	}
	for i, e := range req.FHIREndpoints {
		refused = cmp.Or(refused, refuse("fhirEndpoints", "FHIR", enter, i, e.BaseURL, e.Name))
	}
	for i, e := range req.LTIEndpoints {
		refused = cmp.Or(refused, refuse("ltiEndpoints", "LTI", enter, i, e.LaunchURL, e.Name))
	}
	for i, e := range req.OPCUAEndpoints {
		refused = cmp.Or(refused, refuse("opcuaEndpoints", "OPC UA", remove, i, e.EndpointURL, e.Name))
	}
	return refused
}

// readableAddress reports whether a check can use address. One that is not
// filled in yet can: the web app saves a check while it is being entered.
func readableAddress(list, address string) bool {
	if list == "rtspEndpoints" && !strings.Contains(address, "://") {
		return true // a host, with or without a port
	}
	_, err := url.Parse(address)
	return err == nil
}

// namedSignIn is one check's sign-in and where it stands in the save.
type namedSignIn struct {
	CheckSignIn

	check, list string
	number      int
}

// refusal names the message and the hint for a sign-in that cannot be stored.
// Neither holds a credential.
func (e namedSignIn) refusal() (string, string) {
	if !slices.Contains([]string{"", authNone, authBasic, authBearer}, e.AuthType) {
		return "errors.healthChecks.signInAuthType", "errors.healthChecks.signInAuthTypeHint"
	}
	c := e.Credentials
	if c == nil {
		return "", ""
	}
	if e.ClearCredentials {
		return "errors.healthChecks.signInSetAndClear", "errors.healthChecks.signInSetAndClearHint"
	}
	switch e.AuthType {
	case authBasic:
		if c.Username == "" || c.Password == "" || c.BearerToken != "" {
			return "errors.healthChecks.signInBasic", "errors.healthChecks.signInBasicHint"
		}
	case authBearer:
		if c.BearerToken == "" || c.Username != "" || c.Password != "" {
			return "errors.healthChecks.signInBearer", "errors.healthChecks.signInBearerHint"
		}
	default:
		return "errors.healthChecks.signInNoSignIn", "errors.healthChecks.signInNoSignInHint"
	}
	// RFC 7617 ends the user name at the first colon, and none of the three may
	// hold a control character.
	if strings.Contains(c.Username, ":") ||
		strings.ContainsFunc(c.Username+c.Password+c.BearerToken, unicode.IsControl) {
		return "errors.healthChecks.signInCharacters", "errors.healthChecks.signInCharactersHint"
	}
	return "", ""
}

// shownSignIn is a stored sign-in as the settings show it.
func shownSignIn(stored config.CheckSignIn) CheckSignIn {
	return CheckSignIn{
		AuthType:       cmp.Or(stored.AuthType, authNone),
		CredentialsSet: probemap.SetCredentials(stored),
	}
}

// savedSignIn is a sign-in as a save stores it.
func savedSignIn(sent CheckSignIn) config.CheckSignIn {
	saved := config.CheckSignIn{AuthType: sent.AuthType, ClearCredentials: sent.ClearCredentials}
	if c := sent.Credentials; c != nil {
		saved.Username, saved.Password, saved.BearerToken = c.Username, c.Password, c.BearerToken
	}
	return saved
}
