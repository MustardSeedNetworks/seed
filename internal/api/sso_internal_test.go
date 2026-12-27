// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	fndpw "github.com/MustardSeedNetworks/roots/pkg/password"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// ssoServer is ssoGateServer with its provider pointed at an in-process
// identity provider and a group-to-role map.
func ssoServer(t *testing.T) (*Server, *testIDP) {
	t.Helper()
	s := ssoGateServer(t)
	idp := newTestIDP(t)
	keyring, err := s.config.CredentialKeyring()
	require.NoError(t, err)
	secret, err := keyring.EncryptValue(testIDPSecret)
	require.NoError(t, err)
	s.config.Auth.SSO.Providers = []config.SSOProviderConfig{{
		ID: "corp", DisplayName: "Corp", Enabled: true, Issuer: idp.issuer(),
		ClientID: testIDPClientID, ClientSecret: secret,
		RedirectURL: "https://seed.example.test/api/v1/sso/callback",
		RoleMap: []config.SSORoleMapping{
			{Group: "seed-admins", Role: roles.Admin},
			{Group: "seed-ops", Role: roles.Operator},
			{Group: "seed-view", Role: roles.Viewer},
		},
	}}
	s.ssoHTTPClient = idp.srv.Client()
	s.initSSOProviders()
	return s, idp
}

type ssoBrowser struct {
	client *http.Client
	base   string
}

func newSSOBrowser(t *testing.T, s *Server) *ssoBrowser {
	t.Helper()
	daemon := httptest.NewTLSServer(s.Handler())
	t.Cleanup(daemon.Close)
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	client := daemon.Client()
	client.Jar = jar
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &ssoBrowser{client: client, base: daemon.URL}
}

func (b *ssoBrowser) get(t *testing.T, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, b.base+path, http.NoBody)
	require.NoError(t, err)
	resp, err := b.client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	return resp
}

func (b *ssoBrowser) signedIn(t *testing.T) bool {
	t.Helper()
	u, err := url.Parse(b.base)
	require.NoError(t, err)
	return slices.ContainsFunc(b.client.Jar.Cookies(u), func(c *http.Cookie) bool {
		return c.Name == CookieAccess
	})
}

// login starts a ceremony and returns the URL Seed sent the browser to.
func (b *ssoBrowser) login(t *testing.T) *url.URL {
	t.Helper()
	resp := b.get(t, "/api/v1/sso/login?provider=corp")
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	authURL, err := url.Parse(resp.Header.Get("Location"))
	require.NoError(t, err)
	return authURL
}

// signIn runs the whole handshake for subject and returns the callback's
// redirect target.
func (b *ssoBrowser) signIn(t *testing.T, idp *testIDP, subject string, groups []string) string {
	t.Helper()
	authURL := b.login(t)
	code := idp.issueCode(t, authURL, subject, groups)
	resp := b.get(
		t,
		"/api/v1/sso/callback?"+url.Values{"code": {code}, "state": {authURL.Query().Get("state")}}.Encode(),
	)
	require.Equal(t, http.StatusSeeOther, resp.StatusCode)
	return resp.Header.Get("Location")
}

func TestSSOSignIn(t *testing.T) {
	for _, tc := range []struct {
		name     string
		groups   []string
		wantIn   bool
		wantRole string
	}{
		{name: "mapped group signs in with its role", groups: []string{"seed-ops", "staff"}, wantIn: true, wantRole: roles.Operator},
		{name: "mapped admin group signs in as admin", groups: []string{"seed-admins"}, wantIn: true, wantRole: roles.Admin},
		{name: "no mapped group is refused and creates nothing", groups: []string{"staff"}},
		{name: "no groups at all is refused", groups: nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, idp := ssoServer(t)
			b := newSSOBrowser(t, s)
			target := b.signIn(t, idp, "alice", tc.groups)
			require.Equal(t, tc.wantIn, b.signedIn(t))

			user, err := s.identityUsers.Get(t.Context(), sso.Username(idp.issuer(), "alice"))
			if !tc.wantIn {
				require.Contains(t, target, "sso_error=")
				require.Error(t, err, "a refused sign-in must not create an account")
				return
			}
			require.Equal(t, "/", target)
			require.NoError(t, err)
			require.Equal(t, tc.wantRole, user.Role)
			require.Equal(t, sso.AuthProviderOIDC, user.AuthProvider)
		})
	}
}

func TestSSOSignInFollowsGroupChanges(t *testing.T) {
	s, idp := ssoServer(t)
	require.Equal(t, "/", newSSOBrowser(t, s).signIn(t, idp, "bob", []string{"seed-ops"}))
	mapped := newSSOBrowser(t, s)
	require.Equal(t, "/", mapped.signIn(t, idp, "bob", []string{"seed-view"}))
	require.Equal(t, http.StatusOK, mapped.get(t, "/api/v1/users/me").StatusCode)
	user, err := s.identityUsers.Get(t.Context(), sso.Username(idp.issuer(), "bob"))
	require.NoError(t, err)
	require.Equal(t, roles.Viewer, user.Role, "the role is re-evaluated at every sign-in")

	b := newSSOBrowser(t, s)
	require.Contains(t, b.signIn(t, idp, "bob", nil), "sso_error=")
	require.False(t, b.signedIn(t))
	require.Equal(t, http.StatusUnauthorized, mapped.get(t, "/api/v1/users/me").StatusCode,
		"losing the group ends the session it opened")
}

// TestLocalSignInWithTheProviderDown pins that an unreachable identity provider
// costs only single sign-on: its button reports the failure and a local account
// still signs in with its password.
func TestLocalSignInWithTheProviderDown(t *testing.T) {
	s, idp := ssoServer(t)
	hash, err := fndpw.Hash(stepUpPassword)
	require.NoError(t, err)
	require.NoError(t, s.identityUsers.UpdatePassword(t.Context(), "viewer", hash, false))
	idp.srv.Close()

	b := newSSOBrowser(t, s)
	refused := b.get(t, "/api/v1/sso/login?provider=corp")
	require.Equal(t, http.StatusSeeOther, refused.StatusCode)
	require.Contains(t, refused.Header.Get("Location"), "sso_error=")
	require.False(t, b.signedIn(t))

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, b.base+"/api/v1/auth/login",
		strings.NewReader(`{"username":"viewer","password":"`+stepUpPassword+`"}`))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	resp, err := b.client.Do(req)
	require.NoError(t, err)
	_ = resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, http.StatusOK, b.get(t, "/api/v1/users/me").StatusCode)
}

func TestSSOLinkedLocalAccountKeepsItsRole(t *testing.T) {
	s, idp := ssoServer(t)
	link := withStepUp(t, s, authedRequest(t, s, http.MethodPut, "/api/v1/users/admin/sso-identity", "admin",
		`{"issuer":"`+idp.issuer()+`","subject":"kris"}`))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, link)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())

	b := newSSOBrowser(t, s)
	require.Equal(t, "/", b.signIn(t, idp, "kris", []string{"seed-view"}))
	admin, err := s.identityUsers.Get(t.Context(), "admin")
	require.NoError(t, err)
	require.Equal(t, roles.Admin, admin.Role, "a linked account keeps its own role")
}

func TestSSOCallbackRefusals(t *testing.T) {
	t.Run("state from another ceremony", func(t *testing.T) {
		s, idp := ssoServer(t)
		b := newSSOBrowser(t, s)
		authURL := b.login(t)
		code := idp.issueCode(t, authURL, "carol", []string{"seed-ops"})
		resp := b.get(t, "/api/v1/sso/callback?"+url.Values{"code": {code}, "state": {"forged"}}.Encode())
		require.Contains(t, resp.Header.Get("Location"), "sso_error=")
		require.False(t, b.signedIn(t))
	})
	t.Run("callback without the handshake cookie", func(t *testing.T) {
		s, idp := ssoServer(t)
		authURL := newSSOBrowser(t, s).login(t)
		code := idp.issueCode(t, authURL, "carol", []string{"seed-ops"})
		other := newSSOBrowser(t, s)
		resp := other.get(t, "/api/v1/sso/callback?"+
			url.Values{"code": {code}, "state": {authURL.Query().Get("state")}}.Encode())
		require.Contains(t, resp.Header.Get("Location"), "sso_error=")
		require.False(t, other.signedIn(t))
	})
	t.Run("code replayed after a successful sign-in", func(t *testing.T) {
		s, idp := ssoServer(t)
		b := newSSOBrowser(t, s)
		authURL := b.login(t)
		code := idp.issueCode(t, authURL, "dave", []string{"seed-ops"})
		query := "/api/v1/sso/callback?" + url.Values{"code": {code}, "state": {authURL.Query().Get("state")}}.Encode()
		require.Equal(t, "/", b.get(t, query).Header.Get("Location"))
		require.Contains(t, newSSOBrowser(t, s).get(t, query).Header.Get("Location"), "sso_error=")
	})
	t.Run("before setup, even with a ceremony already under way", func(t *testing.T) {
		s, idp := ssoServer(t)
		b := newSSOBrowser(t, s)
		authURL := b.login(t)
		code := idp.issueCode(t, authURL, "frank", []string{"seed-ops"})
		s.config.Lock()
		s.config.Auth.DefaultPasswordHash = auth.SetupModePlaceholder
		s.config.Unlock()

		resp := b.get(
			t,
			"/api/v1/sso/callback?"+url.Values{"code": {code}, "state": {authURL.Query().Get("state")}}.Encode(),
		)
		require.Contains(t, resp.Header.Get("Location"), "Complete+setup+first")
		require.False(t, b.signedIn(t))
		_, err := s.identityUsers.Get(t.Context(), sso.Username(idp.issuer(), "frank"))
		require.Error(t, err, "no account before setup")
		require.Contains(t, newSSOBrowser(t, s).get(t, "/api/v1/sso/login?provider=corp").Header.Get("Location"),
			"Complete+setup+first")
	})
}

func TestSSOIsPro(t *testing.T) {
	s, _ := ssoServer(t)
	mgr, err := license.NewManagerWithDir(t.TempDir())
	require.NoError(t, err)
	s.licenseMgr = mgr // Free: no trial

	b := newSSOBrowser(t, s)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, b.base+"/api/v1/sso/providers", http.NoBody)
	require.NoError(t, err)
	resp, err := b.client.Do(req)
	require.NoError(t, err)
	var list SSOProvidersResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&list))
	_ = resp.Body.Close()
	require.Empty(t, list.Providers, "Free shows no single sign-on buttons")

	login := b.get(t, "/api/v1/sso/login?provider=corp")
	require.Contains(t, login.Header.Get("Location"), "sso_error=")

	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, authedRequest(t, s, http.MethodGet, "/api/v1/sso/settings", "admin", ""))
	require.Equal(t, http.StatusUnprocessableEntity, w.Code)
}

func TestSSOProvidersListsConfigured(t *testing.T) {
	s, _ := ssoServer(t)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/sso/providers", nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"providers":[{"id":"corp","displayName":"Corp"}]}`, w.Body.String())
}

func TestSSOSettings(t *testing.T) {
	s, idp := ssoServer(t)
	serve := func(method, user, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, withStepUp(t, s, authedRequest(t, s, method, "/api/v1/sso/settings", user, body)))
		return w
	}

	t.Run("only an admin reads them", func(t *testing.T) {
		require.Equal(t, http.StatusForbidden, serve(http.MethodGet, "operator", "").Code)
		w := serve(http.MethodGet, "admin", "")
		require.Equal(t, http.StatusOK, w.Code)
		require.NotContains(t, w.Body.String(), testIDPSecret)
		require.NotContains(t, w.Body.String(), "enc:")
		require.Contains(t, w.Body.String(), `"hasClientSecret":true`)
	})

	t.Run("a save without a secret keeps the stored one", func(t *testing.T) {
		body := `{"providers":[{"id":"corp","displayName":"Corp SSO","enabled":true,"issuer":"` + idp.issuer() +
			`","clientId":"` + testIDPClientID + `","redirectUrl":"https://seed.example.test/api/v1/sso/callback",` +
			`"roleMap":[{"group":"seed-ops","role":"operator"}]}]}`
		w := serve(http.MethodPut, "admin", body)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		stored := s.config.Auth.SSO.Providers[0].ClientSecret
		require.True(t, config.IsEncrypted(stored), "the secret stays keyring ciphertext")
		require.Equal(t, "/", newSSOBrowser(t, s).signIn(t, idp, "erin", []string{"seed-ops"}),
			"the rebuilt provider still authenticates with the kept secret")
	})

	t.Run("a new secret is stored encrypted", func(t *testing.T) {
		body := `{"providers":[{"id":"corp","enabled":false,"issuer":"https://idp.example.test/",` +
			`"clientId":"c","clientSecret":"new-plaintext","redirectUrl":"https://seed.example.test/cb"}]}`
		require.Equal(t, http.StatusOK, serve(http.MethodPut, "admin", body).Code)
		stored := s.config.Auth.SSO.Providers[0].ClientSecret
		require.True(t, config.IsEncrypted(stored))
		require.NotContains(t, stored, "new-plaintext")
	})

	for _, bad := range []struct{ name, body string }{
		{"plain http issuer", `{"providers":[{"id":"x","issuer":"http://idp/","clientId":"c","redirectUrl":"https://s/cb"}]}`},
		{"bad id", `{"providers":[{"id":"X Y","issuer":"https://idp/","clientId":"c","redirectUrl":"https://s/cb"}]}`},
		{"missing client", `{"providers":[{"id":"x","issuer":"https://idp/","redirectUrl":"https://s/cb"}]}`},
		{"unknown role", `{"providers":[{"id":"x","issuer":"https://idp/","clientId":"c","redirectUrl":"https://s/cb",` +
			`"roleMap":[{"group":"g","role":"root"}]}]}`},
		{"duplicate id", `{"providers":[` +
			`{"id":"x","issuer":"https://idp/","clientId":"c","redirectUrl":"https://s/cb"},` +
			`{"id":"x","issuer":"https://idp/","clientId":"c","redirectUrl":"https://s/cb"}]}`},
	} {
		t.Run("refuses "+bad.name, func(t *testing.T) {
			require.Equal(t, http.StatusBadRequest, serve(http.MethodPut, "admin", bad.body).Code)
		})
	}
}

func TestSSOIdentityLink(t *testing.T) {
	s, idp := ssoServer(t)
	serve := func(method, user, target, body string) int {
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, withStepUp(t, s, authedRequest(t, s, method, target, user, body)))
		return w.Code
	}
	body := `{"issuer":"` + idp.issuer() + `","subject":"s-1"}`

	require.Equal(
		t,
		http.StatusForbidden,
		serve(http.MethodPut, "operator", "/api/v1/users/operator/sso-identity", body),
	)
	require.Equal(t, http.StatusOK, serve(http.MethodPut, "admin", "/api/v1/users/operator/sso-identity", body))
	require.Equal(t, http.StatusConflict, serve(http.MethodPut, "admin", "/api/v1/users/viewer/sso-identity", body),
		"one identity, one account")
	require.Equal(t, http.StatusNotFound, serve(http.MethodPut, "admin", "/api/v1/users/nobody/sso-identity",
		`{"issuer":"`+idp.issuer()+`","subject":"s-2"}`))
	require.Equal(t, http.StatusBadRequest, serve(http.MethodPut, "admin", "/api/v1/users/viewer/sso-identity",
		`{"issuer":"http://idp/","subject":"s-3"}`))

	op, err := s.identityUsers.Get(t.Context(), "operator")
	require.NoError(t, err)
	require.Equal(t, "s-1", op.ExternalID)

	require.Equal(t, http.StatusOK, serve(http.MethodDelete, "admin", "/api/v1/users/operator/sso-identity", ""))
	op, err = s.identityUsers.Get(t.Context(), "operator")
	require.NoError(t, err)
	require.Empty(t, op.ExternalID)
}

// TestSSOAccountHasNoPassword pins that an account single sign-on created can
// only come in through its provider's groups: it has no password to sign in
// with, and nobody, itself included, can give it one or set its role.
func TestSSOAccountHasNoPassword(t *testing.T) {
	s, idp := ssoServer(t)
	require.Equal(t, "/", newSSOBrowser(t, s).signIn(t, idp, "gina", []string{"seed-view"}))
	name := sso.Username(idp.issuer(), "gina")

	login := httptest.NewRecorder()
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
		strings.NewReader(`{"username":"`+name+`","password":"!sso-no-password"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	s.Handler().ServeHTTP(login, loginReq)
	require.Equal(t, http.StatusUnauthorized, login.Code, login.Body.String())

	patch := func(caller, body string) int {
		w := httptest.NewRecorder()
		s.Handler().
			ServeHTTP(w, withStepUp(t, s, authedRequest(t, s, http.MethodPatch, "/api/v1/users/"+name, caller, body)))
		return w.Code
	}
	const password = `{"password":"Correct-Horse-Battery-9"}`
	require.Equal(t, http.StatusBadRequest, patch(name, password), "the account cannot give itself a password")
	require.Equal(t, http.StatusConflict, patch("admin", password), "nor can an admin")
	require.Equal(t, http.StatusConflict, patch("admin", `{"role":"admin"}`), "its groups set its role")
	require.Equal(t, http.StatusOK, patch("admin", `{"isActive":false}`), "an admin can still disable it")
}

// TestSSOSettingsChangeEndsSessions pins that a change to who a provider
// admits applies at once: the accounts it created must sign in again, while a
// save that changes nothing about admission leaves them signed in.
func TestSSOSettingsChangeEndsSessions(t *testing.T) {
	s, idp := ssoServer(t)
	b := newSSOBrowser(t, s)
	require.Equal(t, "/", b.signIn(t, idp, "hank", []string{"seed-ops"}))
	require.Equal(t, http.StatusOK, b.get(t, "/api/v1/users/me").StatusCode)

	save := func(roleMap string) {
		t.Helper()
		body := `{"providers":[{"id":"corp","displayName":"Renamed","enabled":true,"issuer":"` + idp.issuer() +
			`","clientId":"` + testIDPClientID + `","redirectUrl":"https://seed.example.test/api/v1/sso/callback",` +
			`"roleMap":` + roleMap + `}]}`
		w := httptest.NewRecorder()
		s.Handler().
			ServeHTTP(w, withStepUp(t, s, authedRequest(t, s, http.MethodPut, "/api/v1/sso/settings", "admin", body)))
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	}

	save(`[{"group":"seed-admins","role":"admin"},{"group":"seed-ops","role":"operator"},` +
		`{"group":"seed-view","role":"viewer"}]`)
	require.Equal(t, http.StatusOK, b.get(t, "/api/v1/users/me").StatusCode, "a new label changes no admission")

	save(`[{"group":"seed-view","role":"viewer"}]`)
	require.Equal(t, http.StatusUnauthorized, b.get(t, "/api/v1/users/me").StatusCode,
		"a narrower role map ends the sessions the provider started")
}

func TestSSOSettingsKeepsNoSecretAcrossIssuers(t *testing.T) {
	s, _ := ssoServer(t)
	body := `{"providers":[{"id":"corp","enabled":true,"issuer":"https://elsewhere.example.test/",` +
		`"clientId":"` + testIDPClientID + `","redirectUrl":"https://seed.example.test/api/v1/sso/callback"}]}`
	w := httptest.NewRecorder()
	s.Handler().
		ServeHTTP(w, withStepUp(t, s, authedRequest(t, s, http.MethodPut, "/api/v1/sso/settings", "admin", body)))
	require.Equal(t, http.StatusBadRequest, w.Code)
	require.Contains(t, w.Body.String(), "clientSecret")
}

// TestSSOSignInRemovesTheAccountsFactors: a factor an account single sign-on
// created still has is removed when it next signs in, and logged; the sign-in
// itself goes through and the account keeps its API tokens: nobody reset it. A
// linked local account keeps its own.
func TestSSOSignInRemovesTheAccountsFactors(t *testing.T) {
	s, idp := ssoServer(t)
	require.Equal(t, "/", newSSOBrowser(t, s).signIn(t, idp, "gina", []string{"seed-ops"}))
	require.NoError(t, s.identitySSO.Link(t.Context(), "admin", idp.issuer(), "kris"))

	gina := sso.Username(idp.issuer(), "gina")
	for _, name := range []string{gina, "admin"} {
		user, err := s.identityUsers.Get(t.Context(), name)
		require.NoError(t, err)
		require.NoError(t, s.identityMFA.EnrolTOTP(t.Context(), name, "JBSWY3DPEHPK3PXP"))
		_, err = s.identityMFA.AddWebAuthnCredential(t.Context(), user.ID, mfa.WebAuthnCredential{
			CredentialID: []byte("key-" + name), Name: "Laptop", Record: []byte("{}"),
		})
		require.NoError(t, err)
	}
	token, _, err := tokens.New(gina, "ci", roles.Admin)
	require.NoError(t, err)
	require.NoError(t, s.identityTokens.Mint(t.Context(), token))

	removed := func(subject string) int {
		t.Helper()
		b := newSSOBrowser(t, s)
		n := 0
		for _, r := range captureLogs(t, func() {
			require.Equal(t, "/", b.signIn(t, idp, subject, []string{"seed-ops"}))
		}) {
			if r["event"] == "auth.factor.removed" {
				n++
			}
		}
		require.True(t, b.signedIn(t))
		require.Equal(t, http.StatusOK, b.get(t, "/api/v1/users/me").StatusCode, "the new session works")
		return n
	}
	require.Equal(t, 2, removed("gina"), "one entry per kind of factor")
	require.Zero(t, removed("gina"), "nothing left to remove")
	require.Zero(t, removed("kris"))
	_, active := s.identityTokens.Resolve(t.Context(), token.TokenHash)
	require.True(t, active, "the account's API token was revoked")

	_, enabled, err := s.identityMFA.GetTOTP(t.Context(), gina)
	require.NoError(t, err)
	require.False(t, enabled)
	_, enabled, err = s.identityMFA.GetTOTP(t.Context(), "admin")
	require.NoError(t, err)
	require.True(t, enabled, "a linked local account keeps its factors")
}
