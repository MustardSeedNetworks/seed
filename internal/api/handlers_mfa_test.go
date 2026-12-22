// handlers_mfa_test.go — integration tests for the Wave 3 (#85) MFA
// endpoints: TOTP setup/verify/disable, MFA-gated login, and the
// per-account TOTP rate limiter.
//
// WebAuthn is exercised only at the unit level — full ceremonies need
// a real browser, so the API tests stop at "begin returns options"
// plus the in-memory session store invariants.

package api_test

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

// testUserPassword is the password used to seed the test
// user. It satisfies the Wave 2 password policy (>12 chars, mixed
// classes) so EnforcePasswordPolicy doesn't fire on disable tests.
const testUserPassword = "MFA-Test-Pass-1234!"

// mfaTestFixture wires up a test server with a temp SQLite database
// and a single "admin" user we can drive MFA flows through.
type mfaTestFixture struct {
	server  *api.Server
	handler http.Handler
	db      *database.DB
	token   string // access token for the admin user
	// now is the TOTP verifier's clock. nextCode steps it a period, because a
	// used code is refused for as long as it would verify.
	now time.Time
}

func newMFAFixture(t *testing.T) *mfaTestFixture {
	t.Helper()

	// MFA rate-limit store is package-global; reset between tests so a
	// previous test's failed verifications don't leak in.
	api.ResetMFAAttempts()
	t.Cleanup(api.ResetMFAAttempts)

	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	hash, err := fndpw.Hash(testUserPassword)
	require.NoError(t, err)
	_, err = db.CreateUser(context.Background(), "admin", hash, "admin")
	require.NoError(t, err)

	server := api.NewTestServer()
	t.Cleanup(server.Close)

	// Wire the DB and a UserStore so VerifyPasswordOnly and the MFA
	// helpers find the user we just created.
	api.SetTestPersistence(server, app.NewPersistence(db))
	server.AuthManager().SetUserStore(database.NewUserStoreAdapter(db))

	// Pre-issue an access token so the authenticated MFA endpoints
	// accept the request. The auth middleware reads the token from a
	// cookie or Authorization header.
	token := server.TestAccessToken(t, "admin")

	f := &mfaTestFixture{
		server: server,
		// Handler(), the chain production serves: a JWT-only handler omitted
		// CSRF, so this suite once passed all the way through the enrolment
		// routes answering 403 in production (#2725).
		handler: server.Handler(),
		db:      db,
		token:   token,
		now:     time.Now(),
	}
	server.SetTOTPClock(func() time.Time { return f.now })
	return f
}

// nextCode steps the verifier's clock to the next period and returns the
// code for it.
func (f *mfaTestFixture) nextCode(t *testing.T, secret string) string {
	t.Helper()
	f.now = f.now.Add(30 * time.Second)
	return codeAt(t, secret, f.now)
}

// post executes an authenticated POST against the test handler and
// returns the response. Pass an empty token to drive unauthenticated
// requests (login endpoints).
func (f *mfaTestFixture) post(
	t *testing.T, path string, body any, token string,
) *httptest.ResponseRecorder {
	t.Helper()
	return f.send(t, http.MethodPost, path, body, token, nil)
}

// postSteppedUp re-enters the password at the step-up route, as the UI does
// before a factor change, and sends the guarded POST with the token it got.
func (f *mfaTestFixture) postSteppedUp(
	t *testing.T, path string, body any, token string,
) *httptest.ResponseRecorder {
	t.Helper()
	return f.sendSteppedUp(t, http.MethodPost, path, body, token)
}

// sendSteppedUp is postSteppedUp for any method.
func (f *mfaTestFixture) sendSteppedUp(
	t *testing.T, method, path string, body any, token string,
) *httptest.ResponseRecorder {
	t.Helper()
	w := f.post(t, "/api/v1/auth/step-up", map[string]string{"password": testUserPassword}, token)
	require.Equal(t, http.StatusOK, w.Code, "step-up: %s", w.Body.String())
	var grant api.StepUpResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &grant))
	return f.send(t, method, path, body, token, http.Header{"X-Seed-Step-Up": {grant.Token}})
}

func (f *mfaTestFixture) send(
	t *testing.T, method, path string, body any, token string, header http.Header,
) *httptest.ResponseRecorder {
	t.Helper()
	var bodyReader *bytes.Reader
	if body != nil {
		b, err := json.Marshal(body)
		require.NoError(t, err)
		bodyReader = bytes.NewReader(b)
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	for name, values := range header {
		req.Header[name] = values
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
		// A session-bearing POST now crosses the CSRF middleware, exactly as the
		// browser's does; the pre-session login routes pass an empty token and
		// are exempt there.
		req.Header.Set("X-Csrf-Token", f.csrfToken(t, token))
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	return w
}

// csrfToken mints a CSRF token for the given bearer the way the UI does, with a
// GET through the same handler, so the token is keyed to that session.
func (f *mfaTestFixture) csrfToken(t *testing.T, token string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code, "mint CSRF token")

	var body struct {
		Token string `json:"token"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.NotEmpty(t, body.Token)
	return body.Token
}

// codeNow computes the current TOTP code for the given base32 secret.
func codeNow(t *testing.T, secret string) string {
	t.Helper()
	return codeAt(t, secret, time.Now())
}

// codeAt computes the TOTP code for secret at a given time, with the
// parameters the enrolment issues.
func codeAt(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	code, err := totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{
		Period:    30,
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
	require.NoError(t, err)
	return code
}

// assertReauthRejected checks a wrong factor on an authenticated MFA route:
// invalid input whose field names the factor, never 401 (#2731).
func assertReauthRejected(t *testing.T, w *httptest.ResponseRecorder, field string) {
	t.Helper()
	require.Equal(t, http.StatusBadRequest, w.Code, "body: %s", w.Body.String())
	var body apierr.Body
	require.NoError(t, json.NewDecoder(w.Body).Decode(&body))
	assert.Equal(t, apierr.InvalidInput, body.Code)
	assert.Equal(t, field, body.Field)
	assert.NotEmpty(t, body.Message)
	assert.NotEmpty(t, body.Hint)
}

// TestTOTPEnrollmentFlow covers setup → verify → login-with-totp.
func TestTOTPEnrollmentFlow(t *testing.T) {
	f := newMFAFixture(t)

	// 1. setup
	w := f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusOK, w.Code, "setup body: %s", w.Body.String())
	var setupResp struct {
		Secret          string `json:"secret"`
		ProvisioningURI string `json:"provisioningUri"`
		QRCodePNGBase64 string `json:"qrCodePngBase64"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&setupResp))
	assert.NotEmpty(t, setupResp.Secret)
	assert.NotEmpty(t, setupResp.ProvisioningURI)
	assert.NotEmpty(t, setupResp.QRCodePNGBase64)

	// 2. verify with a correct code
	code := f.nextCode(t, setupResp.Secret)
	w = f.post(t, "/api/v1/auth/totp/verify",
		map[string]string{"code": code}, f.token)
	require.Equal(t, http.StatusOK, w.Code, "verify body: %s", w.Body.String())

	// 3. confirm totp_enabled is set in the database
	secret, enabled, err := f.db.GetTOTP(context.Background(), "admin")
	require.NoError(t, err)
	assert.True(t, enabled)
	assert.Equal(t, setupResp.Secret, secret)

	// 4. password login now returns mfa_required = true
	w = f.post(t, "/api/v1/auth/login",
		map[string]string{"username": "admin", "password": testUserPassword}, "")
	require.Equal(t, http.StatusOK, w.Code)
	var loginResp api.LoginResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&loginResp))
	assert.True(t, loginResp.MFARequired)
	assert.NotEmpty(t, loginResp.MFAToken)
	assert.Empty(t, loginResp.Token, "no access token until second factor")

	// 5. POST the code to /login/totp and expect a real token
	w = f.post(t, "/api/v1/auth/login/totp", map[string]string{
		"mfaToken": loginResp.MFAToken,
		"code":     f.nextCode(t, setupResp.Secret),
	}, "")
	require.Equal(t, http.StatusOK, w.Code, "login/totp body: %s", w.Body.String())
	var final api.LoginResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&final))
	assert.NotEmpty(t, final.Token)
	assert.False(t, final.MFARequired)
}

// TestTOTPVerify_WrongCode returns 403 INVALID_MFA_CODE and does NOT flip
// totp_enabled. Not 401: the session is valid, and the client signs the user
// out on a 401 (#2731).
func TestTOTPVerify_WrongCode(t *testing.T) {
	f := newMFAFixture(t)

	w := f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusOK, w.Code)

	w = f.post(t, "/api/v1/auth/totp/verify",
		map[string]string{"code": "000000"}, f.token)
	assertReauthRejected(t, w, "code")

	_, enabled, err := f.db.GetTOTP(context.Background(), "admin")
	require.NoError(t, err)
	assert.False(t, enabled, "wrong code must not enable TOTP")
}

// TestLoginTOTP_BadMFAToken rejects an unparseable MFA token without
// touching the user record.
func TestLoginTOTP_BadMFAToken(t *testing.T) {
	f := newMFAFixture(t)

	w := f.post(t, "/api/v1/auth/login/totp", map[string]string{
		"mfaToken": "not-a-real-jwt",
		"code":     "123456",
	}, "")
	assert.Equal(t, http.StatusUnauthorized, w.Code)
}

// TestTOTPRateLimit is a smoke check that the per-account limiter
// trips after five rapid failures within the 60s window.
func TestTOTPRateLimit(t *testing.T) {
	f := newMFAFixture(t)

	w := f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusOK, w.Code)

	// Five failed verifications use up the budget…
	for range 5 {
		_ = f.post(t, "/api/v1/auth/totp/verify",
			map[string]string{"code": "000000"}, f.token)
	}
	// …the sixth must be rate-limited (HTTP 429).
	w = f.post(t, "/api/v1/auth/totp/verify",
		map[string]string{"code": "000000"}, f.token)
	assert.Equal(t, http.StatusTooManyRequests, w.Code)
}

// TestTOTPDisableRequiresBothFactors ensures a stale session can't
// silently remove the MFA enrolment with a password alone.
func TestTOTPDisableRequiresBothFactors(t *testing.T) {
	f := newMFAFixture(t)

	// enrol first
	w := f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusOK, w.Code)
	var setup struct {
		Secret string `json:"secret"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&setup))

	w = f.post(t, "/api/v1/auth/totp/verify",
		map[string]string{"code": f.nextCode(t, setup.Secret)}, f.token)
	require.Equal(t, http.StatusOK, w.Code)

	// Each wrong factor is named, and leaves TOTP enabled.
	w = f.post(t, "/api/v1/auth/totp/disable", map[string]string{
		"password": "WRONG",
		"code":     f.nextCode(t, setup.Secret),
	}, f.token)
	assertReauthRejected(t, w, "password")
	_, enabled, _ := f.db.GetTOTP(context.Background(), "admin")
	assert.True(t, enabled)

	w = f.post(t, "/api/v1/auth/totp/disable", map[string]string{
		"password": testUserPassword,
		"code":     "000000",
	}, f.token)
	assertReauthRejected(t, w, "code")
	_, enabled, _ = f.db.GetTOTP(context.Background(), "admin")
	assert.True(t, enabled)

	// Correct password + correct code → disabled
	w = f.post(t, "/api/v1/auth/totp/disable", map[string]string{
		"password": testUserPassword,
		"code":     f.nextCode(t, setup.Secret),
	}, f.token)
	assert.Equal(t, http.StatusOK, w.Code)
	_, enabled, _ = f.db.GetTOTP(context.Background(), "admin")
	assert.False(t, enabled)
}

// TestMFAStatus reflects current enrolment.
func TestMFAStatus(t *testing.T) {
	f := newMFAFixture(t)

	// no enrolment yet
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/mfa/status", nil)
	req.Header.Set("Authorization", "Bearer "+f.token)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	var status struct {
		TOTPEnabled       bool `json:"totpEnabled"`
		WebAuthnEnabled   bool `json:"webauthnEnabled"`
		WebAuthnCredCount int  `json:"webauthnCredentialCount"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&status))
	assert.False(t, status.TOTPEnabled)
	assert.False(t, status.WebAuthnEnabled)
	assert.Equal(t, 0, status.WebAuthnCredCount)

	// enroll TOTP
	w = f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusOK, w.Code)
	var setup struct {
		Secret string `json:"secret"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&setup))
	w = f.post(t, "/api/v1/auth/totp/verify",
		map[string]string{"code": f.nextCode(t, setup.Secret)}, f.token)
	require.Equal(t, http.StatusOK, w.Code)

	req = httptest.NewRequest(http.MethodGet, "/api/v1/auth/mfa/status", nil)
	req.Header.Set("Authorization", "Bearer "+f.token)
	w = httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	require.NoError(t, json.NewDecoder(w.Body).Decode(&status))
	assert.True(t, status.TOTPEnabled)
}

// TestSecretIsBase32 confirms the secret pquerna returns decodes
// cleanly under RFC 4648 base32 (no-padding) — i.e. it's what
// authenticator apps expect.
func TestSecretIsBase32(t *testing.T) {
	f := newMFAFixture(t)
	w := f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusOK, w.Code)
	var resp struct {
		Secret string `json:"secret"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	_, err := base32.StdEncoding.WithPadding(base32.NoPadding).
		DecodeString(resp.Secret)
	assert.NoError(t, err)
}

func decodeStrict(t *testing.T, w *httptest.ResponseRecorder, v any) {
	t.Helper()
	dec := json.NewDecoder(w.Body)
	dec.DisallowUnknownFields()
	require.NoError(t, dec.Decode(v))
}

// enrolTOTP enrols the fixture's admin in TOTP and returns the secret.
func (f *mfaTestFixture) enrolTOTP(t *testing.T) string {
	t.Helper()
	w := f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusOK, w.Code, "setup body: %s", w.Body.String())
	var setup struct {
		Secret string `json:"secret"`
	}
	require.NoError(t, json.NewDecoder(w.Body).Decode(&setup))
	w = f.post(t, "/api/v1/auth/totp/verify", map[string]string{"code": f.nextCode(t, setup.Secret)}, f.token)
	require.Equal(t, http.StatusOK, w.Code, "verify body: %s", w.Body.String())
	return setup.Secret
}

// passwordStep signs the admin in with the password and returns the pending
// second-factor token.
func (f *mfaTestFixture) passwordStep(t *testing.T) string {
	t.Helper()
	w := f.post(t, "/api/v1/auth/login", map[string]string{"username": "admin", "password": testUserPassword}, "")
	require.Equal(t, http.StatusOK, w.Code, "login body: %s", w.Body.String())
	var resp api.LoginResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&resp))
	require.True(t, resp.MFARequired)
	return resp.MFAToken
}

func (f *mfaTestFixture) totpStep(t *testing.T, mfaToken, code string) *httptest.ResponseRecorder {
	t.Helper()
	return f.post(t, "/api/v1/auth/login/totp", map[string]string{"mfaToken": mfaToken, "code": code}, "")
}

// TestLoginTOTPRefusesAUsedCode: a code that opened one session cannot open a
// second, even within its period; the refusal leaves the pending token for a
// fresh code.
func TestLoginTOTPRefusesAUsedCode(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.enrolTOTP(t)

	code := f.nextCode(t, secret)
	w := f.totpStep(t, f.passwordStep(t), code)
	require.Equal(t, http.StatusOK, w.Code, "first use: %s", w.Body.String())

	pending := f.passwordStep(t)
	w = f.totpStep(t, pending, code)
	assert.Equal(t, http.StatusUnauthorized, w.Code, "replayed code: %s", w.Body.String())

	w = f.totpStep(t, pending, f.nextCode(t, secret))
	assert.Equal(t, http.StatusOK, w.Code, "fresh code after a replay: %s", w.Body.String())
}

// TestLoginTOTPWrongCodeLeavesThePendingTokenUsable: a mistyped code is a
// retry, not a restart, but the pending token opens one session only.
func TestLoginTOTPWrongCodeLeavesThePendingTokenUsable(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.enrolTOTP(t)
	pending := f.passwordStep(t)

	// The code of an hour ago is outside any skew window.
	w := f.totpStep(t, pending, codeAt(t, secret, f.now.Add(-time.Hour)))
	require.Equal(t, http.StatusUnauthorized, w.Code, "wrong code: %s", w.Body.String())

	w = f.totpStep(t, pending, f.nextCode(t, secret))
	require.Equal(t, http.StatusOK, w.Code, "right code after a wrong one: %s", w.Body.String())
	var login api.LoginResponse
	require.NoError(t, json.NewDecoder(w.Body).Decode(&login))
	_, err := f.server.AuthenticateSession(login.Token)
	require.NoError(t, err, "the session the second factor opened")

	w = f.totpStep(t, pending, f.nextCode(t, secret))
	assert.Equal(t, http.StatusUnauthorized, w.Code, "a spent pending token: %s", w.Body.String())
}
