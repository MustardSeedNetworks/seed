package api

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/identity/sso"
)

// stepUpSession is one signed-in browser page: every request it makes
// carries the same access token, so the same session key, and it holds the
// claim secret of the step-up it last began.
type stepUpSession struct {
	s           *Server
	username    string
	token       string
	claimSecret string
	// stepUp is sent with every request while set.
	stepUp string
}

func newStepUpSession(t *testing.T, s *Server, username string) *stepUpSession {
	t.Helper()
	return &stepUpSession{s: s, username: username, token: s.TestAccessToken(t, username)}
}

func (c *stepUpSession) do(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", c.s.TestCSRFToken(t, c.token))
	if c.stepUp != "" {
		req.Header.Set(stepUpHeader, c.stepUp)
	}
	w := httptest.NewRecorder()
	c.s.Handler().ServeHTTP(w, req)
	return w
}

func (c *stepUpSession) claims(t *testing.T) session.Claims {
	t.Helper()
	claims, err := c.s.sessions.Authenticate(c.token)
	require.NoError(t, err)
	return claims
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
	require.NotEmpty(t, resp.ClaimSecret)
	require.NotContains(t, resp.AuthURL, resp.ClaimSecret, "the claim secret never travels in a URL")
	c.claimSecret = resp.ClaimSecret
	return resp.State, authURL, handshake
}

func (c *stepUpSession) claim(t *testing.T, state string) *httptest.ResponseRecorder {
	t.Helper()
	return c.claimWith(t, state, c.claimSecret)
}

func (c *stepUpSession) claimWith(t *testing.T, state, secret string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(StepUpSSOClaimRequest{State: state, ClaimSecret: secret})
	require.NoError(t, err)
	return c.do(t, http.MethodPost, "/api/v1/auth/step-up/sso/claim", string(body))
}

// refreshed is the same page after its access token was refreshed: a new
// session key, the same claim secret.
func (c *stepUpSession) refreshed(t *testing.T) *stepUpSession {
	t.Helper()
	next := newStepUpSession(t, c.s, c.username)
	require.NotEqual(t, c.claims(t).SessionID, next.claims(t).SessionID)
	next.claimSecret = c.claimSecret
	return next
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

// confirm runs a whole step-up at the identity provider and returns its token.
func (c *stepUpSession) confirm(t *testing.T, idp *testIDP, subject string) string {
	t.Helper()
	state, authURL, handshake := c.start(t)
	code := idp.issueCodeAt(t, authURL, subject, []string{"seed-ops"}, time.Now())
	require.Equal(t, http.StatusSeeOther, ssoCallback(t, c.s, handshake, state, code).Code)
	w := c.claim(t, state)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var grant StepUpResponse
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &grant))
	return grant.Token
}

// TestSSOAccountTurnsTOTPOff: an account single sign-on created has no
// password, so it proves itself at its provider. One that already has TOTP on
// could not turn it off while removal asked for a password (D-SEED-213).
func TestSSOAccountTurnsTOTPOff(t *testing.T) {
	ResetMFAAttempts()
	t.Cleanup(ResetMFAAttempts)
	s, idp, gina := ssoStepUpServer(t)
	s.UseTestKeyring(t)
	const secret = "JBSWY3DPEHPK3PXP"
	require.NoError(t, s.identityMFA.EnrolTOTP(t.Context(), gina.username, secret))
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)

	gina.stepUp = gina.confirm(t, idp, "gina")
	w := gina.do(t, http.MethodPost, "/api/v1/auth/totp/disable", `{"code":"`+code+`"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	_, enabled, err := s.identityMFA.GetTOTP(t.Context(), gina.username)
	require.NoError(t, err)
	require.False(t, enabled)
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
		require.NotEqual(t, CookieAccess, ck.Name, "a step-up never starts a session")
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

func TestSSOStepUpBelongsToThePageThatBeganIt(t *testing.T) {
	s, idp, gina := ssoStepUpServer(t)
	state, authURL, handshake := gina.start(t)
	code := idp.issueCodeAt(t, authURL, "gina", []string{"seed-ops"}, time.Now())
	require.Equal(t, "/?sso_step_up=done", ssoCallback(t, s, handshake, state, code).Header().Get("Location"))

	other := newStepUpSession(t, s, "admin")
	require.Equal(t, http.StatusForbidden, other.claimWith(t, state, gina.claimSecret).Code,
		"another account cannot claim it, even with the secret")
	sameUserElsewhere := newStepUpSession(t, s, gina.username)
	require.Equal(t, http.StatusForbidden, sameUserElsewhere.claimWith(t, state, "guess").Code,
		"nor can the same user's other page without the secret")
	require.Equal(t, http.StatusForbidden, gina.claimWith(t, state, "").Code)

	// The refused attempts left the mark in place, and a token refresh during
	// the round trip does not lose it.
	w := gina.refreshed(t).claim(t, state)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
}

func TestSSOStepUpCallbackFailuresEndTheWait(t *testing.T) {
	tests := []struct {
		name     string
		callback func(t *testing.T, s *Server, handshake *http.Cookie, state string) *httptest.ResponseRecorder
	}{
		{
			name: "the provider answered with an error",
			callback: func(t *testing.T, s *Server, handshake *http.Cookie, state string) *httptest.ResponseRecorder {
				t.Helper()
				req := httptest.NewRequest(http.MethodGet, "/api/v1/sso/callback?"+url.Values{
					"error": {"access_denied"}, "state": {state},
				}.Encode(), http.NoBody)
				req.AddCookie(handshake)
				w := httptest.NewRecorder()
				s.Handler().ServeHTTP(w, req)
				return w
			},
		},
		{
			name: "the handshake cookie is missing",
			callback: func(t *testing.T, s *Server, _ *http.Cookie, state string) *httptest.ResponseRecorder {
				t.Helper()
				req := httptest.NewRequest(http.MethodGet, "/api/v1/sso/callback?"+url.Values{
					"code": {"any"}, "state": {state},
				}.Encode(), http.NoBody)
				w := httptest.NewRecorder()
				s.Handler().ServeHTTP(w, req)
				return w
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _, gina := ssoStepUpServer(t)
			state, _, handshake := gina.start(t)
			cb := tt.callback(t, s, handshake, state)
			require.Equal(t, http.StatusSeeOther, cb.Code)
			require.Equal(t, "/?sso_step_up=failed", cb.Header().Get("Location"))
			require.Equal(t, http.StatusForbidden, gina.claim(t, state).Code,
				"the dialog learns the failure instead of waiting")
		})
	}
}

func TestSSOStepUpClaimWindow(t *testing.T) {
	var st ssoStepUpStore
	now := time.Now()
	secret := "secret"
	require.NoError(t, st.begin("s", ssoStepUp{
		username: "gina", secretHash: sha256.Sum256([]byte(secret)), expires: now.Add(10 * time.Minute),
	}, now))
	st.settle("s", true, now)
	require.ErrorIs(t, st.claim("s", "gina", secret, now.Add(ssoStepUpClaimWindow)), errSSOStepUpFailed,
		"a verified mark is not claimable past its window")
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
		require.NotEqual(t, CookieAccess, ck.Name)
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

func TestProviderErrorCode(t *testing.T) {
	for raw, want := range map[string]string{
		"access_denied":         "access_denied",
		"login_required":        "login_required",
		"access_denied\nforged": "unrecognized",
		"":                      "unrecognized",
	} {
		require.Equal(t, want, providerErrorCode(raw), raw)
	}
}

func TestCheckAuthURLPinsTheIssuerHost(t *testing.T) {
	s, idp := ssoServer(t)
	providers := s.ssoProviders.list()
	require.Len(t, providers, 1)
	p := providers[0]
	issuer, err := url.Parse(idp.issuer())
	require.NoError(t, err)

	require.NoError(t, p.checkAuthURL("https://"+issuer.Host+"/authorize?state=x"))
	for _, bad := range []string{
		"https://evil.example/authorize",
		"http://" + issuer.Host + "/authorize",
		"https://" + issuer.Host + "@evil.example/authorize",
	} {
		require.ErrorIs(t, p.checkAuthURL(bad), errAuthURLOffIssuer, bad)
	}
}
