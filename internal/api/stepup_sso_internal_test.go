package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/foundation/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
)

// stepUpSession is one signed-in browser session: every request it makes
// carries the same access token, so the same session key.
type stepUpSession struct {
	s        *Server
	username string
	token    string
}

func newStepUpSession(t *testing.T, s *Server, username string) *stepUpSession {
	t.Helper()
	token, err := s.authManager().GenerateAccessToken(t.Context(), username)
	require.NoError(t, err)
	return &stepUpSession{s: s, username: username, token: token}
}

func (c *stepUpSession) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	csrfToken, err := c.s.csrfManager().GetOrCreate(auth.GetSessionIDFromRequest(req))
	require.NoError(t, err)
	req.Header.Set("X-Csrf-Token", csrfToken)
	w := httptest.NewRecorder()
	c.s.Handler().ServeHTTP(w, req)
	return w
}

func (c *stepUpSession) claims(t *testing.T) session.Claims {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+c.token)
	return session.Claims{Username: c.username, SessionID: auth.GetSessionIDFromRequest(req), Kind: session.KindBrowser}
}

// start begins an SSO step-up and returns its state, the URL the popup goes
// to, and the handshake cookie the popup carries back.
func (c *stepUpSession) start(t *testing.T) (string, *url.URL, *http.Cookie) {
	t.Helper()
	w := c.do(t, http.MethodPost, "/api/v1/auth/step-up/sso", `{}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var resp StepUpSSOStartResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	authURL, err := url.Parse(resp.AuthURL)
	require.NoError(t, err)
	require.Equal(t, "login", authURL.Query().Get("prompt"))
	require.Equal(t, "300", authURL.Query().Get("max_age"))
	var handshake *http.Cookie
	for _, ck := range w.Result().Cookies() {
		if ck.Name == ssoHandshakeCookie {
			handshake = ck
		}
	}
	require.NotNil(t, handshake)
	return resp.State, authURL, handshake
}

func (c *stepUpSession) claim(t *testing.T, state string) *httptest.ResponseRecorder {
	t.Helper()
	return c.do(t, http.MethodPost, "/api/v1/auth/step-up/sso/claim", `{"state":"`+state+`"}`)
}

// callback plays the popup's return from the identity provider. It carries
// no session: the session cookie is SameSite=Strict.
func ssoCallback(t *testing.T, s *Server, handshake *http.Cookie, state, code string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet,
		"/api/v1/sso/callback?"+url.Values{"code": {code}, "state": {state}}.Encode(), http.NoBody)
	req.AddCookie(handshake)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

// ssoStepUpServer signs gina in through the test provider, which creates her
// account without a password, and returns a session of hers.
func ssoStepUpServer(t *testing.T) (*Server, *testIDP, *stepUpSession) {
	t.Helper()
	s, idp := ssoServer(t)
	require.Equal(t, "/", newSSOBrowser(t, s).signIn(t, idp, "gina", []string{"seed-ops"}))
	return s, idp, newStepUpSession(t, s, sso.Username(idp.issuer(), "gina"))
}

func TestSSOStepUpWithAFreshSignIn(t *testing.T) {
	s, idp, gina := ssoStepUpServer(t)
	state, authURL, handshake := gina.start(t)

	require.Equal(t, http.StatusConflict, gina.claim(t, state).Code, "nothing to claim before the provider answers")

	code := idp.issueCodeAt(t, authURL, "gina", []string{"seed-ops"}, time.Now())
	cb := ssoCallback(t, s, handshake, state, code)
	require.Equal(t, http.StatusSeeOther, cb.Code)
	require.Equal(t, "/?sso_step_up=done", cb.Header().Get("Location"))
	for _, ck := range cb.Result().Cookies() {
		require.NotEqual(t, auth.CookieNameAccess, ck.Name, "a step-up never starts a session")
	}

	w := gina.claim(t, state)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var grant StepUpResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &grant))
	require.NoError(t, s.stepUps.Redeem(gina.claims(t), grant.Token), "the token authorizes one host action")
	require.Equal(t, http.StatusForbidden, gina.claim(t, state).Code, "the mark is spent")
}

func TestSSOStepUpRefusals(t *testing.T) {
	tests := []struct {
		name     string
		subject  string
		authTime func() time.Time
	}{
		{
			name: "the provider answered from an earlier sign-in", subject: "gina",
			authTime: func() time.Time { return time.Now().Add(-time.Hour) },
		},
		{name: "no auth_time", subject: "gina", authTime: func() time.Time { return time.Time{} }},
		{name: "another identity signed in", subject: "mallory", authTime: time.Now},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, idp, gina := ssoStepUpServer(t)
			state, authURL, handshake := gina.start(t)
			code := idp.issueCodeAt(t, authURL, tt.subject, []string{"seed-ops"}, tt.authTime())
			cb := ssoCallback(t, s, handshake, state, code)
			require.Equal(t, "/?sso_step_up=failed", cb.Header().Get("Location"))
			require.Equal(t, http.StatusForbidden, gina.claim(t, state).Code)
		})
	}
}

func TestSSOStepUpBelongsToTheSessionThatBeganIt(t *testing.T) {
	s, idp, gina := ssoStepUpServer(t)
	state, authURL, handshake := gina.start(t)
	code := idp.issueCodeAt(t, authURL, "gina", []string{"seed-ops"}, time.Now())
	require.Equal(t, "/?sso_step_up=done", ssoCallback(t, s, handshake, state, code).Header().Get("Location"))

	other := newStepUpSession(t, s, "admin")
	require.Equal(t, http.StatusForbidden, other.claim(t, state).Code, "another session cannot claim it")
	sameUserElsewhere := newStepUpSession(t, s, gina.username)
	require.NotEqual(t, gina.claims(t).SessionID, sameUserElsewhere.claims(t).SessionID)
	require.Equal(t, http.StatusForbidden, sameUserElsewhere.claim(t, state).Code,
		"nor can the same user's other session")
	require.Equal(t, http.StatusOK, gina.claim(t, state).Code, "the session that began it still can")
}

func TestSSOStepUpAndSignInStatesDoNotCross(t *testing.T) {
	s, idp, gina := ssoStepUpServer(t)

	// A sign-in state is not a step-up to claim.
	b := newSSOBrowser(t, s)
	loginURL := b.login(t)
	require.Equal(t, http.StatusForbidden, gina.claim(t, loginURL.Query().Get("state")).Code)

	// A step-up state signs nobody in, even with a fresh sign-in behind it.
	state, authURL, handshake := gina.start(t)
	code := idp.issueCodeAt(t, authURL, "gina", []string{"seed-ops"}, time.Now())
	cb := ssoCallback(t, s, handshake, state, code)
	require.Equal(t, "/?sso_step_up=done", cb.Header().Get("Location"))
	for _, ck := range cb.Result().Cookies() {
		require.NotEqual(t, auth.CookieNameAccess, ck.Name)
	}
}

func TestStepUpMethodAndPasswordRefusalForSSOAccounts(t *testing.T) {
	s, _, gina := ssoStepUpServer(t)

	var method StepUpMethodResponse
	w := gina.do(t, http.MethodGet, "/api/v1/auth/step-up/method", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &method))
	require.Equal(t, StepUpMethodResponse{Method: stepUpMethodSSO, Provider: "Corp"}, method)

	w = gina.do(t, http.MethodPost, "/api/v1/auth/step-up", `{"password":"anything"}`)
	require.Equal(t, http.StatusConflict, w.Code, "no password to check, and no failure counted: %s", w.Body.String())

	admin := newStepUpSession(t, s, "admin")
	w = admin.do(t, http.MethodGet, "/api/v1/auth/step-up/method", "")
	var adminMethod StepUpMethodResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &adminMethod))
	require.Equal(t, StepUpMethodResponse{Method: stepUpMethodLocal}, adminMethod)
	require.Equal(t, http.StatusConflict, admin.do(t, http.MethodPost, "/api/v1/auth/step-up/sso", `{}`).Code,
		"an account with a password confirms with it")
}
