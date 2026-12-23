package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

const aliceFactorsPath = "/api/v1/users/alice/factors"

// newFactorsFixture is an MFA fixture with alice, an operator with TOTP on
// and two passkeys, and returns her user ID.
func newFactorsFixture(t *testing.T) (*mfaTestFixture, int64) {
	t.Helper()
	f := newPasskeyFixture(t)
	hash, err := fndpw.Hash(testUserPassword)
	require.NoError(t, err)
	alice, err := f.db.CreateUser(t.Context(), "alice", hash, roles.Operator)
	require.NoError(t, err)
	require.NoError(t, f.server.MFAStore().EnrolTOTP(t.Context(), "alice", "JBSWY3DPEHPK3PXP"))
	_, err = f.db.Exec(t.Context(), `INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, created_at)
		VALUES ('tok-alice', 'alice', 'ci', 'hash-alice', 'p', '2026-12-22T00:00:00Z')`)
	require.NoError(t, err)
	for _, id := range []string{"key-a", "key-b"} {
		_, err = f.db.AddWebAuthnCredential(t.Context(), alice.ID,
			mfa.WebAuthnCredential{CredentialID: []byte(id), Name: id, Record: []byte("{}")})
		require.NoError(t, err)
	}
	return f, alice.ID
}

func (f *mfaTestFixture) factorsOf(t *testing.T, username string, id int64) (bool, int) {
	t.Helper()
	_, enabled, err := f.server.MFAStore().GetTOTP(t.Context(), username)
	require.NoError(t, err)
	creds, err := f.db.ListWebAuthnCredentials(t.Context(), id)
	require.NoError(t, err)
	return enabled, len(creds)
}

func (f *mfaTestFixture) tokenInForce(t *testing.T, id string) bool {
	t.Helper()
	var inForce bool
	require.NoError(t, f.db.QueryRow(t.Context(),
		`SELECT revoked_at IS NULL FROM api_tokens WHERE id = ?`, id).Scan(&inForce))
	return inForce
}

// TestAdminResetsAUsersFactors: a user who lost their second factor gets back
// in with the password; their sessions end and the reset is audited.
func TestAdminResetsAUsersFactors(t *testing.T) {
	f, aliceID := newFactorsFixture(t)
	before := f.server.TestAccessToken(t, "alice")

	var w *httptest.ResponseRecorder
	records := api.CaptureLogs(t, func() {
		w = f.sendSteppedUp(t, http.MethodDelete, aliceFactorsPath, nil, f.token)
	})
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.Equal(t, []string{"totp", "passkey"}, factorEvents(records, "auth.factor.removed"))

	enabled, passkeys := f.factorsOf(t, "alice", aliceID)
	assert.False(t, enabled)
	assert.Zero(t, passkeys)
	_, err := f.server.AuthenticateSession(before)
	require.Error(t, err, "alice's session outlived the reset")
	_, err = f.server.AuthenticateSession(f.token)
	require.NoError(t, err, "the administrator was signed out")

	w = f.post(t, "/api/v1/auth/login", map[string]string{"username": "alice", "password": testUserPassword}, "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.NotContains(t, w.Body.String(), "mfaRequired")

	var actor, removed string
	require.NoError(t, f.db.QueryRow(t.Context(), `SELECT user, old_value_json FROM audit_log
		WHERE action = 'auth.mfa.updated' AND resource_type = 'user' AND resource_id = 'alice'`).
		Scan(&actor, &removed))
	assert.Equal(t, "admin", actor)
	assert.False(t, f.tokenInForce(t, "tok-alice"), "her API token outlived the reset")
	require.NoError(t, f.db.QueryRow(t.Context(), `SELECT user FROM audit_log
		WHERE action = 'auth.token.revoked' AND resource_type = 'token' AND resource_id = 'tok-alice'`).Scan(&actor))
	assert.Equal(t, "admin", actor)
	assert.JSONEq(t, `{"totpEnabled":true,"webauthnEnabled":true,"webauthnCredentialCount":2}`, removed)
}

// TestFactorsResetIsGuarded: each refusal leaves alice's factors alone.
func TestFactorsResetIsGuarded(t *testing.T) {
	f, aliceID := newFactorsFixture(t)
	hash, err := fndpw.Hash(testUserPassword)
	require.NoError(t, err)
	_, err = f.db.CreateUser(t.Context(), "oper", hash, roles.Operator)
	require.NoError(t, err)

	w := f.send(t, http.MethodDelete, aliceFactorsPath, nil, f.token, nil)
	assert.Equal(t, http.StatusForbidden, w.Code, "no step-up: %s", w.Body.String())
	assert.Equal(t, "X-Seed-Step-Up", errorBody(t, w).Field)
	w = f.sendSteppedUp(t, http.MethodDelete, aliceFactorsPath, nil, f.server.TestAccessToken(t, "oper"))
	assert.Equal(t, http.StatusForbidden, w.Code, "an operator: %s", w.Body.String())
	w = f.sendSteppedUp(t, http.MethodDelete, "/api/v1/users/admin/factors", nil, f.token)
	assert.Equal(t, http.StatusConflict, w.Code, "their own: %s", w.Body.String())
	w = f.sendSteppedUp(t, http.MethodDelete, "/api/v1/users/ghost/factors", nil, f.token)
	assert.Equal(t, http.StatusNotFound, w.Code, "an unknown user: %s", w.Body.String())

	enabled, passkeys := f.factorsOf(t, "alice", aliceID)
	assert.True(t, enabled)
	assert.Equal(t, 2, passkeys)
	assert.True(t, f.tokenInForce(t, "tok-alice"))
}
