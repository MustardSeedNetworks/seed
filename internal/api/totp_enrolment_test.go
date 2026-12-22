package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

// stageTOTP begins enrolment from token's session and returns the staged
// secret.
func (f *mfaTestFixture) stageTOTP(t *testing.T, token string) string {
	t.Helper()
	w := f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var setup api.TOTPSetupResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &setup))
	return setup.Secret
}

func (f *mfaTestFixture) storedTOTP(t *testing.T) (string, bool) {
	t.Helper()
	secret, enabled, err := f.db.GetTOTP(context.Background(), "admin")
	require.NoError(t, err)
	return secret, enabled
}

func assertNoEnrolment(t *testing.T, w *http.Response) {
	t.Helper()
	assert.Equal(t, http.StatusUnprocessableEntity, w.StatusCode)
}

// TestTOTPSetupCannotSwitchTOTPOff: setup used to overwrite the enrolled
// secret with TOTP off, so a stolen session could drop the second factor by
// starting setup. Without a step-up it is refused; with one, an enrolled
// account is told to remove TOTP first, and the secret in use stays.
func TestTOTPSetupCannotSwitchTOTPOff(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.enrolTOTP(t)

	w := f.post(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Equal(t, "X-Seed-Step-Up", errorBody(t, w).Field)

	w = f.postSteppedUp(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusConflict, w.Code, w.Body.String())

	stored, enabled := f.storedTOTP(t)
	assert.True(t, enabled)
	assert.Equal(t, secret, stored)
}

// TestTOTPAbandonedSetupStoresNothing: a staged secret is never written until
// a code confirms it.
func TestTOTPAbandonedSetupStoresNothing(t *testing.T) {
	f := newMFAFixture(t)
	f.stageTOTP(t, f.token)

	stored, enabled := f.storedTOTP(t)
	assert.False(t, enabled)
	assert.Empty(t, stored)
}

// TestTOTPConfirmIsBoundToTheSession: another session of the same account
// cannot confirm the enrolment, and its attempt leaves the enrolment for the
// session that began it.
func TestTOTPConfirmIsBoundToTheSession(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.stageTOTP(t, f.token)
	other := f.server.TestAccessToken(t, "admin")

	w := f.post(t, "/api/v1/auth/totp/verify", map[string]string{"code": f.nextCode(t, secret)}, other)
	assertNoEnrolment(t, w.Result())
	assert.Equal(t, apierr.Precondition, errorBody(t, w).Code)
	_, enabled := f.storedTOTP(t)
	assert.False(t, enabled)

	w = f.post(t, "/api/v1/auth/totp/verify", map[string]string{"code": f.nextCode(t, secret)}, f.token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	stored, enabled := f.storedTOTP(t)
	assert.True(t, enabled)
	assert.Equal(t, secret, stored)
}

// TestTOTPEnrolmentExpires: a staged secret waits ten minutes for its first
// code, as roots pkg/totp's does.
func TestTOTPEnrolmentExpires(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.stageTOTP(t, f.token)

	f.now = f.now.Add(10*time.Minute + time.Second)
	w := f.post(t, "/api/v1/auth/totp/verify", map[string]string{"code": codeAt(t, secret, f.now)}, f.token)
	assertNoEnrolment(t, w.Result())
	_, enabled := f.storedTOTP(t)
	assert.False(t, enabled)
}

// TestTOTPEnrolmentEndsWithTheSession: whatever ends the account's sessions
// also drops the staged secret, rather than leaving it in memory.
func TestTOTPEnrolmentEndsWithTheSession(t *testing.T) {
	tests := []struct {
		name string
		end  func(t *testing.T, f *mfaTestFixture)
	}{
		{"logout", func(t *testing.T, f *mfaTestFixture) {
			t.Helper()
			w := f.post(t, "/api/v1/auth/logout", nil, f.token)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		}},
		{"password change", func(t *testing.T, f *mfaTestFixture) {
			t.Helper()
			require.NoError(t, f.db.UpdateUserPassword(t.Context(), "admin", "$argon2id$new"))
		}},
		{"file recovery", func(t *testing.T, f *mfaTestFixture) {
			t.Helper()
			require.NoError(t, f.db.ClaimAdmin(t.Context(), "admin", "$argon2id$new"))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newMFAFixture(t)
			secret := f.stageTOTP(t, f.token)
			staged := f.server.StagedTOTPSecret(t, f.token)
			require.Equal(t, secret, staged(), "precondition: an enrolment is staged")
			tt.end(t, f)
			assert.Empty(t, staged(), "the staged secret is still held")
		})
	}
}

// TestSecondSessionCannotReplaceAnEnrolmentMadeMeanwhile: a setup staged
// before another session enrolled cannot swap the secret afterwards.
func TestSecondSessionCannotReplaceAnEnrolmentMadeMeanwhile(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.stageTOTP(t, f.token)
	require.NoError(t, f.db.EnrolTOTP(t.Context(), "admin", "JBSWY3DPEHPK3PXP"))

	w := f.post(t, "/api/v1/auth/totp/verify", map[string]string{"code": f.nextCode(t, secret)}, f.token)
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	stored, enabled := f.storedTOTP(t)
	assert.True(t, enabled)
	assert.Equal(t, "JBSWY3DPEHPK3PXP", stored)
}

// TestTOTPDisableNeedsAStepUp: a stolen session cannot remove TOTP without
// the password, even before the handler's own password and code check.
func TestTOTPDisableNeedsAStepUp(t *testing.T) {
	f := newMFAFixture(t)
	secret := f.enrolTOTP(t)

	w := f.post(t, "/api/v1/auth/totp/disable", map[string]string{
		"password": testUserPassword,
		"code":     f.nextCode(t, secret),
	}, f.token)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Equal(t, "X-Seed-Step-Up", errorBody(t, w).Field)
	_, enabled := f.storedTOTP(t)
	assert.True(t, enabled)
}

// factorEvents returns the factor named by each record of event.
func factorEvents(records []map[string]any, event string) []string {
	var factors []string
	for _, r := range records {
		if r["event"] == event {
			factor, _ := r["factor"].(string)
			factors = append(factors, factor)
		}
	}
	return factors
}

// TestFactorChangesAreLogged: enrolling and removing either factor is an
// authlog record (F-100), with the account that changed.
func TestFactorChangesAreLogged(t *testing.T) {
	f := newPasskeyFixture(t)
	records := api.CaptureLogs(t, func() {
		secret := f.enrolTOTP(t)
		w := f.postSteppedUp(t, "/api/v1/auth/totp/disable", map[string]string{
			"password": testUserPassword,
			"code":     f.nextCode(t, secret),
		}, f.token)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())

		id := enrolledID(t, f)
		w = f.sendSteppedUp(t, http.MethodDelete, passkeysPath+"/"+id, nil, f.token)
		require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	})

	assert.Equal(t, []string{"totp", "passkey"}, factorEvents(records, "auth.factor.enrolled"))
	assert.Equal(t, []string{"totp", "passkey"}, factorEvents(records, "auth.factor.removed"))
	for _, r := range records {
		if r["event"] == "auth.factor.enrolled" || r["event"] == "auth.factor.removed" {
			assert.Equal(t, "admin", r["username"], r)
		}
	}
}
