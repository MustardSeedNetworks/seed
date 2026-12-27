package api_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	api "github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
)

const alicePath = "/api/v1/users/alice"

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

func (f *mfaTestFixture) aliceFactors(t *testing.T, id int64) (bool, int) {
	t.Helper()
	_, enabled, err := f.server.MFAStore().GetTOTP(t.Context(), "alice")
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
		w = f.sendSteppedUp(t, http.MethodPatch, alicePath, api.UpdateUserRequest{ResetFactors: true}, f.token)
	})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, []string{"totp", "passkey"}, factorEvents(records, "auth.factor.removed"))

	enabled, passkeys := f.aliceFactors(t, aliceID)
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

// TestAdminResetEndsSessionsAndTokens: whichever part an administrator resets,
// alice's sessions and API tokens go, each token with an audit record. The
// administrator's own stay.
func TestAdminResetEndsSessionsAndTokens(t *testing.T) {
	for name, reset := range map[string]api.UpdateUserRequest{
		"password": {Password: recoveredPassword},
		"factors":  {ResetFactors: true},
		"both":     {Password: recoveredPassword, ResetFactors: true},
	} {
		t.Run(name, func(t *testing.T) {
			f, aliceID := newFactorsFixture(t)
			own, _, err := tokens.New("admin", "ci", roles.Admin)
			require.NoError(t, err)
			require.NoError(t, database.NewAPITokenRepository(f.db).Insert(t.Context(), own))
			before := f.server.TestAccessToken(t, "alice")

			w := f.sendSteppedUp(t, http.MethodPatch, alicePath, reset, f.token)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())

			_, err = f.server.AuthenticateSession(before)
			require.Error(t, err, "alice's session outlived the reset")
			assert.False(t, f.tokenInForce(t, "tok-alice"), "alice's API token outlived the reset")
			assert.True(t, f.tokenInForce(t, own.ID), "the administrator's own token was revoked")
			enabled, passkeys := f.aliceFactors(t, aliceID)
			assert.Equal(t, !reset.ResetFactors, enabled)
			assert.Equal(t, reset.ResetFactors, passkeys == 0)

			var revoked int
			require.NoError(t, f.db.QueryRow(t.Context(), `SELECT COUNT(*) FROM audit_log
				WHERE action = ? AND user = 'admin'`, api.AuditPATRevoked).Scan(&revoked))
			assert.Equal(t, 1, revoked)
		})
	}
}

// TestFactorsResetIsGuarded: each refusal leaves alice's factors alone.
func TestFactorsResetIsGuarded(t *testing.T) {
	f, aliceID := newFactorsFixture(t)
	hash, err := fndpw.Hash(testUserPassword)
	require.NoError(t, err)
	_, err = f.db.CreateUser(t.Context(), "oper", hash, roles.Operator)
	require.NoError(t, err)

	reset := api.UpdateUserRequest{ResetFactors: true, Password: recoveredPassword}
	w := f.send(t, http.MethodPatch, alicePath, reset, f.token, nil)
	assert.Equal(t, http.StatusForbidden, w.Code, "no step-up: %s", w.Body.String())
	assert.Equal(t, "X-Seed-Step-Up", errorBody(t, w).Field)
	w = f.sendSteppedUp(t, http.MethodPatch, alicePath, reset, f.server.TestAccessToken(t, "oper"))
	assert.Equal(t, http.StatusForbidden, w.Code, "an operator: %s", w.Body.String())
	w = f.sendSteppedUp(t, http.MethodPatch, "/api/v1/users/ghost", reset, f.token)
	assert.Equal(t, http.StatusNotFound, w.Code, "an unknown user: %s", w.Body.String())
	weak := api.UpdateUserRequest{ResetFactors: true, Password: "short"}
	w = f.sendSteppedUp(t, http.MethodPatch, alicePath, weak, f.token)
	assert.Equal(t, http.StatusBadRequest, w.Code, "a refused password: %s", w.Body.String())

	assertAliceUnchanged := func() {
		enabled, passkeys := f.aliceFactors(t, aliceID)
		assert.True(t, enabled)
		assert.Equal(t, 2, passkeys)
		assert.True(t, f.tokenInForce(t, "tok-alice"))
	}
	assertAliceUnchanged()

	// An API token has no browser session, so not even an administrator's own
	// can use a confirmation given in one.
	token, plaintext, err := tokens.New("admin", "ci", roles.Admin)
	require.NoError(t, err)
	require.NoError(t, database.NewAPITokenRepository(f.db).Insert(t.Context(), token))
	w = f.post(t, "/api/v1/auth/step-up", map[string]string{"password": testUserPassword}, f.token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var grant api.StepUpResponse
	decodeStrict(t, w, &grant)
	w = f.send(t, http.MethodPatch, alicePath, reset, "", http.Header{
		"Authorization": {"Bearer " + plaintext}, "X-Seed-Step-Up": {grant.Token},
	})
	assert.Equal(t, http.StatusForbidden, w.Code, "an API token: %s", w.Body.String())
	assertAliceUnchanged()
}

// TestRefusedAccountChangeChangesNothing: a change with a part no store could
// accept is refused before anything is written and before the confirmation is
// spent, so the administrator can correct it and go on.
func TestRefusedAccountChangeChangesNothing(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		change     api.UpdateUserRequest
		wantStatus int
	}{
		{
			"a new password with an unknown role", alicePath,
			api.UpdateUserRequest{Password: recoveredPassword, ResetFactors: true, Role: "superuser"},
			http.StatusBadRequest,
		},
		{
			"a password the policy refuses", alicePath,
			api.UpdateUserRequest{Password: "short", ResetFactors: true, Role: roles.Viewer},
			http.StatusBadRequest,
		},
		{
			"their own factors", "/api/v1/users/admin",
			api.UpdateUserRequest{ResetFactors: true, Role: roles.Admin},
			http.StatusConflict,
		},
		{
			"their own account deactivated", "/api/v1/users/admin",
			api.UpdateUserRequest{Role: roles.Viewer, IsActive: new(false)},
			http.StatusConflict,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, aliceID := newFactorsFixture(t)
			before, err := f.db.GetUser(t.Context(), "alice")
			require.NoError(t, err)
			w := f.post(t, "/api/v1/auth/step-up", map[string]string{"password": testUserPassword}, f.token)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var grant api.StepUpResponse
			decodeStrict(t, w, &grant)
			confirmed := http.Header{"X-Seed-Step-Up": {grant.Token}}

			w = f.send(t, http.MethodPatch, tc.path, tc.change, f.token, confirmed)
			require.Equal(t, tc.wantStatus, w.Code, w.Body.String())
			after, err := f.db.GetUser(t.Context(), "alice")
			require.NoError(t, err)
			assert.Equal(t, before, after)
			enabled, passkeys := f.aliceFactors(t, aliceID)
			assert.True(t, enabled)
			assert.Equal(t, 2, passkeys)
			assert.True(t, f.tokenInForce(t, "tok-alice"))
			admin, err := f.db.GetUser(t.Context(), "admin")
			require.NoError(t, err)
			assert.Equal(t, roles.Admin, admin.Role)

			w = f.send(t, http.MethodPatch, alicePath, api.UpdateUserRequest{ResetFactors: true}, f.token, confirmed)
			assert.Equal(t, http.StatusOK, w.Code, "the refusal spent the confirmation: %s", w.Body.String())
		})
	}
}

// TestAdminResetOfASSOAccount: an account that signs in only through single
// sign-on has no password to set, and asking for one with a factor reset changes
// nothing. Leftover factors can still be removed, the stored secret unreadable or
// not.
func TestAdminResetOfASSOAccount(t *testing.T) {
	f := newPasskeyFixture(t)
	giveGinaFactors(t, f)
	gina, err := f.db.GetUser(t.Context(), "gina")
	require.NoError(t, err)

	both := api.UpdateUserRequest{Password: recoveredPassword, ResetFactors: true}
	w := f.sendSteppedUp(t, http.MethodPatch, "/api/v1/users/gina", both, f.token)
	assert.Equal(t, http.StatusConflict, w.Code, w.Body.String())
	passkeys, err := f.db.ListWebAuthnCredentials(t.Context(), gina.ID)
	require.NoError(t, err)
	assert.Len(t, passkeys, 1, "a refused reset removed a passkey")

	w = f.sendSteppedUp(t, http.MethodPatch, "/api/v1/users/gina", api.UpdateUserRequest{ResetFactors: true}, f.token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assertGinaHasNoFactors(t, f)
	unchanged, err := f.db.GetUser(t.Context(), "gina")
	require.NoError(t, err)
	assert.Equal(t, gina.PasswordHash, unchanged.PasswordHash)
}
