package api_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/api"
)

const passkeysPath = "/api/v1/auth/webauthn/credentials"

func listPasskeys(t *testing.T, f *mfaTestFixture, token string) []api.PasskeyEntry {
	t.Helper()
	w := f.send(t, http.MethodGet, passkeysPath, nil, token, nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var entries []api.PasskeyEntry
	decodeStrict(t, w, &entries)
	return entries
}

func errorBody(t *testing.T, w *httptest.ResponseRecorder) apierr.Body {
	t.Helper()
	var body apierr.Body
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body), w.Body.String())
	return body
}

// enrolledID enrols one passkey for admin and returns its listed ID.
func enrolledID(t *testing.T, f *mfaTestFixture) string {
	t.Helper()
	authenticator := enrolPasskey(t, f)
	entries := listPasskeys(t, f, f.token)
	require.Len(t, entries, 1)
	assert.Equal(t, base64.RawURLEncoding.EncodeToString(authenticator.id), entries[0].ID)
	assert.Equal(t, "Laptop", entries[0].Name)
	assert.False(t, entries[0].CreatedAt.IsZero())
	assert.Nil(t, entries[0].LastUsedAt)
	return entries[0].ID
}

func TestPasskeyListRenameRemove(t *testing.T) {
	f := newPasskeyFixture(t)
	assert.Empty(t, listPasskeys(t, f, f.token))
	id := enrolledID(t, f)

	w := f.post(t, passkeysPath+"/"+id+"/rename", api.PasskeyRenameRequest{Name: "Work phone"}, f.token)
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.Equal(t, "Work phone", listPasskeys(t, f, f.token)[0].Name)

	w = f.sendSteppedUp(t, http.MethodDelete, passkeysPath+"/"+id, nil, f.token)
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	assert.Empty(t, listPasskeys(t, f, f.token), "the last passkey may go: the password stays a way in")

	w = f.sendSteppedUp(t, http.MethodDelete, passkeysPath+"/"+id, nil, f.token)
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
}

func TestPasskeyRemoveNeedsAStepUp(t *testing.T) {
	f := newPasskeyFixture(t)
	id := enrolledID(t, f)
	w := f.send(t, http.MethodDelete, passkeysPath+"/"+id, nil, f.token, nil)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Equal(t, "X-Seed-Step-Up", errorBody(t, w).Field)
	assert.Len(t, listPasskeys(t, f, f.token), 1)
}

func TestPasskeyRegisterBeginNeedsAStepUp(t *testing.T) {
	f := newPasskeyFixture(t)
	w := f.post(t, "/api/v1/auth/webauthn/register/begin", struct{}{}, f.token)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Equal(t, "X-Seed-Step-Up", errorBody(t, w).Field)
}

func TestTOTPSetupNeedsAStepUp(t *testing.T) {
	f := newMFAFixture(t)
	w := f.post(t, "/api/v1/auth/totp/setup", nil, f.token)
	require.Equal(t, http.StatusForbidden, w.Code, w.Body.String())
	assert.Equal(t, "X-Seed-Step-Up", errorBody(t, w).Field)
}

// TestPasskeyRoutesAreScopedToTheCaller: another account's passkey ID is not
// found, never forbidden, so one account cannot probe another's.
func TestPasskeyRoutesAreScopedToTheCaller(t *testing.T) {
	f := newPasskeyFixture(t)
	id := enrolledID(t, f)
	hash, err := fndpw.Hash(testUserPassword)
	require.NoError(t, err)
	_, err = f.db.CreateUser(t.Context(), "viewer1", hash, "viewer")
	require.NoError(t, err)
	other := f.server.TestAccessToken(t, "viewer1")

	assert.Empty(t, listPasskeys(t, f, other))
	w := f.post(t, passkeysPath+"/"+id+"/rename", api.PasskeyRenameRequest{Name: "Mine now"}, other)
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	w = f.sendSteppedUp(t, http.MethodDelete, passkeysPath+"/"+id, nil, other)
	assert.Equal(t, http.StatusNotFound, w.Code, w.Body.String())
	assert.Equal(t, "Laptop", listPasskeys(t, f, f.token)[0].Name)
}

func TestPasskeyNameRule(t *testing.T) {
	f := newPasskeyFixture(t)
	id := enrolledID(t, f)
	long := ""
	for range 65 {
		long += "é"
	}
	for _, name := range []string{"", " Laptop", "Laptop ", long} {
		w := f.post(t, passkeysPath+"/"+id+"/rename", api.PasskeyRenameRequest{Name: name}, f.token)
		require.Equal(t, http.StatusBadRequest, w.Code, "%q: %s", name, w.Body.String())
		assert.Equal(t, "name", errorBody(t, w).Field)
	}
	w := f.post(t, passkeysPath+"/"+id[:len(id)-1]+"!/rename", api.PasskeyRenameRequest{Name: "Ok"}, f.token)
	assert.Equal(t, http.StatusNotFound, w.Code, "an ID that is not base64url names no passkey")
}

// TestPasskeyFinishRefusesABadNameAndKeepsTheCeremony: the credential the
// browser made can still be saved once the name passes.
func TestPasskeyFinishRefusesABadNameAndKeepsTheCeremony(t *testing.T) {
	f := newPasskeyFixture(t)
	w := f.postSteppedUp(t, "/api/v1/auth/webauthn/register/begin", struct{}{}, f.token)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	cookie := ceremonyCookie(t, w, "seed_passkey_register", "/api/v1/auth/webauthn/register/finish")
	var creation api.WebAuthnCreationOptionsResponse
	decodeStrict(t, w, &creation)
	handle, err := base64.RawURLEncoding.DecodeString(creation.PublicKey.User.ID)
	require.NoError(t, err)
	credential := newSoftAuthenticator(t, passkeyRPID, passkeyOrigin).register(t, creation.PublicKey.Challenge, handle)

	w = f.postCeremony(t, "/api/v1/auth/webauthn/register/finish", finishBody(t, " ", credential), f.token, cookie)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	assert.Equal(t, "name", errorBody(t, w).Field)

	w = f.postCeremony(t, "/api/v1/auth/webauthn/register/finish", finishBody(t, "Desk key", credential), f.token, cookie)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, "Desk key", listPasskeys(t, f, f.token)[0].Name)
}
