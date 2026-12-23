package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
)

// addGina creates an account single sign-on created.
func addGina(t *testing.T, f *mfaTestFixture) int64 {
	t.Helper()
	gina, err := f.db.CreateOIDCUser(t.Context(), "gina", "operator", sso.Identity{
		Issuer: "https://idp.example.test/", Subject: "gina",
	})
	require.NoError(t, err)
	return gina.ID
}

// giveGinaFactors adds gina with a passkey and TOTP from before such accounts
// lost them, and returns the authenticator holding the passkey.
func giveGinaFactors(t *testing.T, f *mfaTestFixture) *softAuthenticator {
	t.Helper()
	authenticator := enrolPasskey(t, f)
	admin, err := f.db.GetUser(t.Context(), "admin")
	require.NoError(t, err)
	stored, err := f.db.ListWebAuthnCredentials(t.Context(), admin.ID)
	require.NoError(t, err)
	require.Len(t, stored, 1)
	require.NoError(t, f.db.DeleteWebAuthnCredential(t.Context(), admin.ID, stored[0].CredentialID))

	id := addGina(t, f)
	_, err = f.db.AddWebAuthnCredential(t.Context(), id, mfa.WebAuthnCredential{
		CredentialID: stored[0].CredentialID, Name: "Laptop", Record: stored[0].Record,
	})
	require.NoError(t, err)
	require.NoError(t, f.db.EnrolTOTP(t.Context(), "gina", "JBSWY3DPEHPK3PXP"))
	authenticator.handle = api.PasskeyUserHandle(id)
	return authenticator
}

func assertGinaHasNoFactors(t *testing.T, f *mfaTestFixture) {
	t.Helper()
	gina, err := f.db.GetUser(t.Context(), "gina")
	require.NoError(t, err)
	passkeys, err := f.db.ListWebAuthnCredentials(t.Context(), gina.ID)
	require.NoError(t, err)
	assert.Empty(t, passkeys)
	_, enabled, err := f.db.GetTOTP(t.Context(), "gina")
	require.NoError(t, err)
	assert.False(t, enabled)
}

// TestSSOAccountCannotEnrolAFactor: every enrolment route refuses the account
// before it asks for a step-up, so nothing it enrols can outlive the provider.
func TestSSOAccountCannotEnrolAFactor(t *testing.T) {
	f := newPasskeyFixture(t)
	addGina(t, f)
	token := f.server.TestAccessToken(t, "gina")

	for _, path := range []string{
		"/api/v1/auth/totp/setup",
		"/api/v1/auth/totp/verify",
		"/api/v1/auth/webauthn/register/begin",
		"/api/v1/auth/webauthn/register/finish",
	} {
		w := f.post(t, path, struct{}{}, token)
		require.Equal(t, http.StatusConflict, w.Code, "%s: %s", path, w.Body)
		body := errorBody(t, w)
		assert.Equal(t, apierr.Conflict, body.Code)
		assert.Contains(t, body.Message, "identity provider")
	}
	assertGinaHasNoFactors(t, f)
}

// TestLinkedLocalAccountKeepsItsFactors: an account with its own password can
// enrol and use a passkey although an identity provider is linked to it.
func TestLinkedLocalAccountKeepsItsFactors(t *testing.T) {
	f := newPasskeyFixture(t)
	require.NoError(t, f.db.LinkIdentity(t.Context(), "admin", "https://idp.example.test/", "kris"))
	authenticator := enrolPasskey(t, f)

	challenge, cookie := beginPasskeyLogin(t, f)
	body := authenticator.assert(t, challenge, authenticator.handle)
	w := f.postCeremony(t, "/api/v1/auth/webauthn/login/finish", body, "", cookie)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// TestSSOAccountsPasskeyIsRefusedAndRemoved: a passkey such an account still
// has neither signs it in nor resets a password. Using it removes both of the
// account's factors, with an auth log entry for each.
func TestSSOAccountsPasskeyIsRefusedAndRemoved(t *testing.T) {
	for _, tc := range []struct{ name, begin, finish, cookie string }{
		{
			"sign-in", "/api/v1/auth/webauthn/login/begin", "/api/v1/auth/webauthn/login/finish",
			"seed_passkey_login",
		},
		{
			"password reset", "/api/v1/recovery/passkey/begin", "/api/v1/recovery/passkey/finish",
			"seed_passkey_recovery",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newPasskeyFixture(t)
			authenticator := giveGinaFactors(t, f)

			w := f.post(t, tc.begin, nil, "")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			cookie := ceremonyCookie(t, w, tc.cookie, tc.finish)
			var request api.WebAuthnRequestOptionsResponse
			decodeStrict(t, w, &request)
			assertion := authenticator.assert(t, request.PublicKey.Challenge, authenticator.handle)

			records := api.CaptureLogs(t, func() {
				w = f.postCeremony(t, tc.finish, assertion, "", cookie)
			})
			require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
			assert.Contains(t, errorBody(t, w).Message, "single sign-on")
			for _, c := range w.Result().Cookies() {
				assert.NotEqual(t, "seed_access", c.Name, "no session")
				assert.NotEqual(t, "seed_recovery_grant", c.Name, "no password reset")
			}
			assertGinaHasNoFactors(t, f)
			assert.Equal(t, []string{"totp", "passkey"}, factorEvents(records, "auth.factor.removed"))
		})
	}
}
