package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/session"
)

// cookiesOf indexes the cookies a response set by name.
func cookiesOf(w *httptest.ResponseRecorder) map[string]*http.Cookie {
	out := map[string]*http.Cookie{}
	for _, c := range w.Result().Cookies() {
		out[c.Name] = c
	}
	return out
}

func postRefresh(s *Server, refresh string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/refresh", http.NoBody)
	req.AddCookie(&http.Cookie{Name: CookieRefresh, Value: refresh})
	return serveRouted(s, req)
}

// signedIn reports whether access still admits a request.
func signedIn(t *testing.T, s *Server, access string) bool {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/users/me", http.NoBody)
	req.Header.Set("Authorization", "Bearer "+access)
	w := serveRouted(s, req)
	switch w.Code {
	case http.StatusOK:
		return true
	case http.StatusUnauthorized:
		return false
	}
	t.Fatalf("GET /users/me = %d: %s", w.Code, w.Body)
	return false
}

// TestRefreshRotatesBothCookies: a refresh sets a new access and a new refresh
// cookie, and the refresh token it redeemed works no more.
func TestRefreshRotatesBothCookies(t *testing.T) {
	s, _ := stepUpServer(t)
	before := s.TestSession(t, "oper")

	w := postRefresh(s, before.Refresh)
	if w.Code != http.StatusOK {
		t.Fatalf("refresh = %d: %s", w.Code, w.Body)
	}
	set := cookiesOf(w)
	access, refresh := set[CookieAccess], set[CookieRefresh]
	if access == nil || refresh == nil {
		t.Fatalf("refresh set cookies %v, want both %s and %s", set, CookieAccess, CookieRefresh)
	}
	if access.Value == "" || access.Value == before.Access {
		t.Errorf("access cookie was not rotated")
	}
	if refresh.Value == "" || refresh.Value == before.Refresh {
		t.Errorf("refresh cookie was not rotated")
	}
	if !access.HttpOnly || !refresh.HttpOnly || !access.Secure || !refresh.Secure {
		t.Errorf("session cookies must be HttpOnly and Secure: access %+v refresh %+v", access, refresh)
	}
	if !signedIn(t, s, access.Value) {
		t.Error("the rotated access token does not admit a request")
	}

	// What a second tab sends when both refresh at once: refused, but not a
	// sign-out, and the cookies the two tabs share stay as they are.
	w = postRefresh(s, before.Refresh)
	if w.Code != http.StatusConflict {
		t.Errorf("redeeming the old refresh token again = %d, want 409", w.Code)
	}
	if set = cookiesOf(w); len(set) != 0 {
		t.Errorf("the refusal touched the shared cookies: %v", set)
	}
	if w = postRefresh(s, refresh.Value); w.Code != http.StatusOK {
		t.Errorf("the rotated refresh token = %d, want 200: %s", w.Code, w.Body)
	}
}

// TestRefreshOfAnEndedSessionLeavesTheCookiesAlone: a refresh token of a session
// that is over is refused as signed out. Another tab can have signed in meanwhile,
// and the tabs share the cookies.
func TestRefreshOfAnEndedSessionLeavesTheCookiesAlone(t *testing.T) {
	s, _ := stepUpServer(t)
	tokens := s.TestSession(t, "oper")
	s.sessions.RevokeAll()

	w := postRefresh(s, tokens.Refresh)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("refresh of an ended session = %d, want 401: %s", w.Code, w.Body)
	}
	if set := cookiesOf(w); len(set) != 0 {
		t.Errorf("the refusal touched the shared cookies: %v", set)
	}
}

// TestAnExpiredSignInIsRefused: an access token ends after its time and the refresh
// token renews it, but never past the day the session may last.
func TestAnExpiredSignInIsRefused(t *testing.T) {
	s, _ := stepUpServer(t)
	key, err := session.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.sessions, err = session.New(session.Config{
		Key: key, Issuer: sessionIssuer, CookiePrefix: sessionCookiePrefix, Lifetime: sessionLifetime,
		Epoch: func(_ context.Context, account string) (uint64, error) { return s.authMgr.Epoch(account), nil },
		CSRF:  s.csrf, Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	s.setupRoutes() // the route-level guards hold the sessions they were built with
	tokens := s.TestSession(t, "oper")

	now = now.Add(session.AccessTTL - time.Second)
	if !signedIn(t, s, tokens.Access) {
		t.Error("the access token was refused before its time was up")
	}
	now = now.Add(time.Second)
	if signedIn(t, s, tokens.Access) {
		t.Error("an expired access token still admits a request")
	}

	w := postRefresh(s, tokens.Refresh)
	if w.Code != http.StatusOK {
		t.Fatalf("refresh after the access token expired = %d: %s", w.Code, w.Body)
	}
	renewed := cookiesOf(w)
	if !signedIn(t, s, renewed[CookieAccess].Value) {
		t.Error("the renewed access token does not admit a request")
	}

	now = now.Add(sessionLifetime - session.AccessTTL)
	if signedIn(t, s, renewed[CookieAccess].Value) {
		t.Error("an access token outlived the session")
	}
	if w = postRefresh(s, renewed[CookieRefresh].Value); w.Code != http.StatusUnauthorized {
		t.Errorf("refresh of a session past its day = %d, want 401: %s", w.Code, w.Body)
	}
}

// TestLogoutEndsTheSession: after logout neither token of the session works,
// both cookies are cleared, and the same user's other session lives on.
func TestLogoutEndsTheSession(t *testing.T) {
	s, _ := stepUpServer(t)
	tokens := s.TestSession(t, "oper")
	otherTab := s.TestSession(t, "oper")
	if !signedIn(t, s, tokens.Access) {
		t.Fatal("a fresh session does not admit a request")
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", http.NoBody)
	req.AddCookie(&http.Cookie{Name: CookieAccess, Value: tokens.Access})
	w := serveRouted(s, req)
	if w.Code != http.StatusOK {
		t.Fatalf("logout = %d: %s", w.Code, w.Body)
	}
	set := cookiesOf(w)
	for _, name := range []string{CookieAccess, CookieRefresh} {
		if c := set[name]; c == nil || c.Value != "" || c.MaxAge >= 0 {
			t.Errorf("logout left cookie %s = %+v, want it cleared", name, c)
		}
	}

	if signedIn(t, s, tokens.Access) {
		t.Error("the access token still admits a request after logout")
	}
	if w = postRefresh(s, tokens.Refresh); w.Code != http.StatusUnauthorized {
		t.Errorf("refresh after logout = %d, want 401", w.Code)
	}
	if !signedIn(t, s, otherTab.Access) {
		t.Error("logout ended the user's other session")
	}
}

// TestStoredChangesEndTheUsersSessions: an administrator's password change or
// deactivation of a user ends that user's sessions at once, through the real
// database and the server's session hook, and leaves the administrator's own.
func TestStoredChangesEndTheUsersSessions(t *testing.T) {
	for _, tc := range []struct {
		name, body string
	}{
		{"password change", `{"password":"a brand new passphrase for oper"}`},
		{"deactivation", `{"isActive":false}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := stepUpServer(t)
			oper := s.TestSession(t, "oper")
			admins := newBrowsers(s)

			req := admins.request(t, http.MethodPatch, "/api/v1/users/oper", "admin", tc.body)
			req.Header.Set(stepUpHeader, adminStepUp(t, admins))
			w := serveRouted(s, req)
			if w.Code != http.StatusOK {
				t.Fatalf("PATCH /users/oper = %d: %s", w.Code, w.Body)
			}

			if signedIn(t, s, oper.Access) {
				t.Error("oper's access token still admits a request")
			}
			// The epoch alone refuses the tokens; the hook drops the session
			// itself. Logout names the account only of a session still held.
			held := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", http.NoBody)
			held.Header.Set("Authorization", "Bearer "+oper.Access)
			if account := s.sessions.Logout(httptest.NewRecorder(), held); account != "" {
				t.Errorf("the session of %q was still held: the change did not reach the session hook", account)
			}
			if _, err := s.sessions.Refresh(oper.Refresh); err == nil {
				t.Error("oper's refresh token still refreshes")
			}
			if !signedIn(t, s, admins.tokens["admin"]) {
				t.Error("the administrator's own session ended")
			}
		})
	}
}
