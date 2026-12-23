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
