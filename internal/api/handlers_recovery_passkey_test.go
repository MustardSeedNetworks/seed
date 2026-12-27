package api_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
)

const recoveredPassword = "violet-harbor-lantern-cascade-41"

// proveRecoveryPasskey runs begin and finish with authenticator and returns
// the grant and the cookie binding it to this browser.
func proveRecoveryPasskey(t *testing.T, f *mfaTestFixture, authenticator *softAuthenticator) (string, *http.Cookie) {
	t.Helper()
	w := f.post(t, "/api/v1/recovery/passkey/begin", nil, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	cookie := ceremonyCookie(t, w, "seed_passkey_recovery", "/api/v1/recovery/passkey/finish")
	var request api.WebAuthnRequestOptionsResponse
	decodeStrict(t, w, &request)

	body := authenticator.assert(t, request.PublicKey.Challenge, authenticator.handle)
	w = f.postCeremony(t, "/api/v1/recovery/passkey/finish", body, "", cookie)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	grantCookie := ceremonyCookie(t, w, "seed_recovery_grant", "/api/v1/recovery/passkey/complete")
	var grant recovery.PasskeyGrant
	decodeStrict(t, w, &grant)
	require.NotEmpty(t, grant.Grant)
	return grant.Grant, grantCookie
}

func completeRecovery(
	t *testing.T, f *mfaTestFixture, grant, password string, cookie *http.Cookie,
) *http.Response {
	t.Helper()
	body, err := json.Marshal(recovery.PasskeyCompleteRequest{Grant: grant, Password: password})
	require.NoError(t, err)
	return f.postCeremony(t, "/api/v1/recovery/passkey/complete", body, "", cookie).Result()
}

func loginStatus(t *testing.T, f *mfaTestFixture, password string) int {
	t.Helper()
	return f.post(t, "/api/v1/auth/login", map[string]string{"username": "admin", "password": password}, "").Code
}

func TestPasskeyRecoveryResetsPasswordAndEndsSessions(t *testing.T) {
	f := newPasskeyFixture(t)
	authenticator := enrolPasskey(t, f)
	repo := database.NewAPITokenRepository(f.db)
	token, _, err := tokens.New("admin", "ci", roles.Admin)
	require.NoError(t, err)
	require.NoError(t, repo.Insert(t.Context(), token))
	grant, cookie := proveRecoveryPasskey(t, f, authenticator)

	resp := completeRecovery(t, f, grant, recoveredPassword, cookie)
	require.Equal(t, http.StatusNoContent, resp.StatusCode)
	_, err = repo.FindActiveByHash(t.Context(), token.TokenHash)
	require.Error(t, err, "the account's API tokens are revoked")
	for _, c := range resp.Cookies() {
		if c.Name == "seed_recovery_grant" {
			assert.Negative(t, c.MaxAge, "the grant cookie is cleared")
		}
	}

	_, err = f.server.AuthenticateSession(f.token)
	require.Error(t, err, "the session from before the reset is over")
	assert.Equal(t, http.StatusUnauthorized, loginStatus(t, f, testUserPassword))
	assert.Equal(t, http.StatusOK, loginStatus(t, f, recoveredPassword))

	user, err := f.db.GetUser(t.Context(), "admin")
	require.NoError(t, err)
	stored, err := f.db.ListWebAuthnCredentials(t.Context(), user.ID)
	require.NoError(t, err)
	assert.Len(t, stored, 1, "the proved passkey is kept")

	// The grant is single use.
	resp = completeRecovery(t, f, grant, "another-quiet-meadow-sundial-77", cookie)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}

func TestPasskeyRecoveryGrantIsBoundToTheBrowser(t *testing.T) {
	f := newPasskeyFixture(t)
	grant, cookie := proveRecoveryPasskey(t, f, enrolPasskey(t, f))

	cases := []struct {
		name   string
		cookie *http.Cookie
	}{
		{"no cookie", nil},
		{"another browser", &http.Cookie{Name: "seed_recovery_grant", Value: "someone-else"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := completeRecovery(t, f, grant, recoveredPassword, tc.cookie)
			assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		})
	}
	resp := completeRecovery(t, f, grant, recoveredPassword, cookie)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode, "the proving browser still holds the grant")
}

func TestPasskeyRecoveryRejectedPasswordKeepsTheGrant(t *testing.T) {
	f := newPasskeyFixture(t)
	grant, cookie := proveRecoveryPasskey(t, f, enrolPasskey(t, f))

	body, err := json.Marshal(recovery.PasskeyCompleteRequest{Grant: grant, Password: "short"})
	require.NoError(t, err)
	w := f.postCeremony(t, "/api/v1/recovery/passkey/complete", body, "", cookie)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), `"field":"password"`)
	assert.Equal(t, http.StatusOK, loginStatus(t, f, testUserPassword), "the old password still works")

	resp := completeRecovery(t, f, grant, recoveredPassword, cookie)
	assert.Equal(t, http.StatusNoContent, resp.StatusCode)
}

func TestPasskeyRecoveryRefusesAPasskeyNoAccountHolds(t *testing.T) {
	f := newPasskeyFixture(t)
	enrolPasskey(t, f)
	stranger := newSoftAuthenticator(t)
	stranger.handle = []byte("no-such-account")

	w := f.post(t, "/api/v1/recovery/passkey/begin", nil, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	cookie := ceremonyCookie(t, w, "seed_passkey_recovery", "/api/v1/recovery/passkey/finish")
	var request api.WebAuthnRequestOptionsResponse
	decodeStrict(t, w, &request)

	body := stranger.assert(t, request.PublicKey.Challenge, stranger.handle)
	w = f.postCeremony(t, "/api/v1/recovery/passkey/finish", body, "", cookie)
	assert.Equal(t, http.StatusUnauthorized, w.Code, w.Body.String())
	for _, c := range w.Result().Cookies() {
		assert.NotEqual(t, "seed_recovery_grant", c.Name, "no grant for an unknown passkey")
	}
}

// A sign-in ceremony cannot finish as a recovery, nor a recovery as a
// sign-in: each purpose has its own cookie and store binding.
func TestPasskeyRecoveryAndLoginCeremoniesDoNotCross(t *testing.T) {
	f := newPasskeyFixture(t)
	authenticator := enrolPasskey(t, f)

	challenge, loginCookie := beginPasskeyLogin(t, f)
	body := authenticator.assert(t, challenge, authenticator.handle)
	recoveryCookie := *loginCookie
	recoveryCookie.Name = "seed_passkey_recovery"
	w := f.postCeremony(t, "/api/v1/recovery/passkey/finish", body, "", &recoveryCookie)
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())

	w = f.post(t, "/api/v1/recovery/passkey/begin", nil, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	cookie := ceremonyCookie(t, w, "seed_passkey_recovery", "/api/v1/recovery/passkey/finish")
	var request api.WebAuthnRequestOptionsResponse
	decodeStrict(t, w, &request)
	body = authenticator.assert(t, request.PublicKey.Challenge, authenticator.handle)
	asLogin := *cookie
	asLogin.Name = "seed_passkey_login"
	w = f.postCeremony(t, "/api/v1/auth/webauthn/login/finish", body, "", &asLogin)
	assert.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
}

func TestPasskeyRecoveryNeedsARelyingParty(t *testing.T) {
	f := newMFAFixture(t)
	w := f.post(t, "/api/v1/recovery/passkey/begin", nil, "")
	assert.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
}

// Every step takes the login rate limiter: an address that spent its sign-in
// budget cannot start, finish or spend a recovery either.
func TestPasskeyRecoveryTakesTheLoginLimiter(t *testing.T) {
	f := newPasskeyFixture(t)
	grant, cookie := proveRecoveryPasskey(t, f, enrolPasskey(t, f))
	for range 5 {
		loginStatus(t, f, "not the password")
	}

	for _, step := range []string{"begin", "finish"} {
		w := f.post(t, "/api/v1/recovery/passkey/"+step, struct{}{}, "")
		assert.Equal(t, http.StatusTooManyRequests, w.Code, "%s: %s", step, w.Body.String())
	}
	resp := completeRecovery(t, f, grant, recoveredPassword, cookie)
	assert.Equal(t, http.StatusTooManyRequests, resp.StatusCode)
}

// A refused finish is charged to the sign-in budget, so passkeys cannot be
// tried without limit.
func TestPasskeyRecoveryChargesRefusedProofs(t *testing.T) {
	f := newPasskeyFixture(t)
	enrolPasskey(t, f)
	stranger := newSoftAuthenticator(t)
	stranger.handle = []byte("no-such-account")

	for range 5 {
		w := f.post(t, "/api/v1/recovery/passkey/begin", nil, "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		cookie := ceremonyCookie(t, w, "seed_passkey_recovery", "/api/v1/recovery/passkey/finish")
		var request api.WebAuthnRequestOptionsResponse
		decodeStrict(t, w, &request)
		body := stranger.assert(t, request.PublicKey.Challenge, stranger.handle)
		w = f.postCeremony(t, "/api/v1/recovery/passkey/finish", body, "", cookie)
		require.Equal(t, http.StatusUnauthorized, w.Code, w.Body.String())
	}
	w := f.post(t, "/api/v1/recovery/passkey/begin", nil, "")
	assert.Equal(t, http.StatusTooManyRequests, w.Code, w.Body.String())
}

// A password changed some other way voids a grant earned before it, so a
// stale proof cannot overwrite the newer password.
func TestPasskeyRecoveryGrantDiesWithAnotherPasswordChange(t *testing.T) {
	f := newPasskeyFixture(t)
	grant, cookie := proveRecoveryPasskey(t, f, enrolPasskey(t, f))

	w := f.post(t, "/api/v1/auth/password", api.PasswordChangeRequest{
		CurrentPassword: testUserPassword,
		NewPassword:     "amber-quartz-meadow-falcon-88",
	}, f.token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	resp := completeRecovery(t, f, grant, recoveredPassword, cookie)
	assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
}
