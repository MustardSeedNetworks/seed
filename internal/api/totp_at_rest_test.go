package api_test

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// TestTOTPSecretIsSealedAtRest: the users table holds ciphertext, and sign-in
// still verifies codes against it.
func TestTOTPSecretIsSealedAtRest(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.enrolTOTP(t)

	stored, enabled, err := f.db.GetTOTP(t.Context(), "admin")
	require.NoError(t, err)
	assert.True(t, enabled)
	assert.True(t, config.IsEncrypted(stored), "stored in plaintext")
	assert.NotContains(t, stored, secret)

	w := f.totpStep(t, f.passwordStep(t), f.nextCode(t, secret))
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// TestUnreadableTOTPSecretNeverSkipsTheSecondFactor: with the wrong credential
// key the password alone must not open a session.
func TestUnreadableTOTPSecretNeverSkipsTheSecondFactor(t *testing.T) {
	f := newMFAFixture(t)
	f.enrolTOTP(t)
	f.server.UseTestKeyring(t) // a different key

	w := f.post(t, "/api/v1/auth/login", map[string]string{"username": "admin", "password": testUserPassword}, "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "ask an administrator")
	assert.Empty(t, w.Result().Cookies(), "a session was opened")
}

// TestUnsealedTOTPSecretNeedsRecovery: a secret that is not sealed is as good
// as unreadable. The password alone opens nothing, and the only administrator
// gets back in through recovery on the machine, which clears the factor.
func TestUnsealedTOTPSecretNeedsRecovery(t *testing.T) {
	f := newMFAFixture(t)
	require.NoError(t, f.db.EnrolTOTP(t.Context(), "admin", "JBSWY3DPEHPK3PXP"))

	w := f.post(t, "/api/v1/auth/login", map[string]string{"username": "admin", "password": testUserPassword}, "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Contains(t, w.Body.String(), "ask an administrator")
	assert.Empty(t, w.Result().Cookies(), "a session was opened")

	user, err := f.db.GetUser(t.Context(), "admin")
	require.NoError(t, err)
	require.NoError(t, f.db.ClaimAdmin(t.Context(), "admin", user.PasswordHash))
	w = f.post(t, "/api/v1/auth/login", map[string]string{"username": "admin", "password": testUserPassword}, "")
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

// erasedTOTP is the fixture's administrator as a start leaves an account whose
// secret was not sealed: two-factor sign-in on, and no secret.
func erasedTOTP(t *testing.T) *mfaTestFixture {
	t.Helper()
	f := newMFAFixture(t)
	require.NoError(t, f.db.EnrolTOTP(t.Context(), "admin", "JBSWY3DPEHPK3PXP"))
	names, err := f.db.ClearTOTPSecrets(t.Context(), config.IsEncrypted)
	require.NoError(t, err)
	require.Equal(t, []string{"admin"}, names)
	f.token = f.server.TestAccessToken(t, "admin") // signed in with a passkey, say
	return f
}

// TestErasedTOTPIsRefusedAndSetUpAgain: the password alone opens nothing. Someone
// already in sets the app up again with the password, and signs in with it.
func TestErasedTOTPIsRefusedAndSetUpAgain(t *testing.T) {
	f := erasedTOTP(t)
	w := f.post(t, "/api/v1/auth/login", map[string]string{"username": "admin", "password": testUserPassword}, "")
	assert.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	assert.Empty(t, w.Result().Cookies())
	w = f.send(t, http.MethodGet, "/api/v1/auth/mfa/status", nil, f.token, nil)
	assert.Contains(t, w.Body.String(), `"totpNeedsSetup":true`)

	w = f.send(t, http.MethodPost, "/api/v1/auth/totp/setup", struct{}{}, f.token, nil)
	assert.Equal(t, http.StatusForbidden, w.Code, "no step-up: %s", w.Body.String())
	secret := f.enrolTOTP(t)
	w = f.totpStep(t, f.passwordStep(t), f.nextCode(t, secret))
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = f.send(t, http.MethodGet, "/api/v1/auth/mfa/status", nil, f.token, nil)
	assert.NotContains(t, w.Body.String(), "totpNeedsSetup")
}

// TestErasedTOTPIsTurnedOffWithThePassword: there is no secret a code could prove.
func TestErasedTOTPIsTurnedOffWithThePassword(t *testing.T) {
	f := erasedTOTP(t)
	body := map[string]string{"code": "000000"}
	w := f.send(t, http.MethodPost, "/api/v1/auth/totp/disable", body, f.token, nil)
	assert.Equal(t, http.StatusForbidden, w.Code, "no step-up: %s", w.Body.String())
	w = f.sendSteppedUp(t, http.MethodPost, "/api/v1/auth/totp/disable", body, f.token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	w = f.post(t, "/api/v1/auth/login", map[string]string{"username": "admin", "password": testUserPassword}, "")
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
}
