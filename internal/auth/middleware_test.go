package auth_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/auth"
)

const accessCookie = "seed_access"

// testSessions is a session manager whose accounts all sit at epoch 1.
func testSessions(t *testing.T) *session.Manager {
	t.Helper()
	return testSessionsAt(t, time.Now)
}

func testSessionsAt(t *testing.T, now func() time.Time) *session.Manager {
	t.Helper()
	key, err := session.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	csrfMgr := csrf.NewManager()
	t.Cleanup(csrfMgr.Stop)
	sessions, err := session.New(session.Config{
		Key:          key,
		Issuer:       "seed",
		CookiePrefix: "seed",
		Lifetime:     session.AccessTTL * 4,
		Epoch:        func(context.Context, string) (uint64, error) { return 1, nil },
		CSRF:         csrfMgr,
		Now:          now,
	})
	if err != nil {
		t.Fatal(err)
	}
	return sessions
}

func clientIs(client string) func(context.Context, string) (string, error) {
	return func(context.Context, string) (string, error) { return client, nil }
}

// TestSessionMiddlewareRefusesAnExpiredToken: an access token admits requests
// until its time is up, although its session goes on.
func TestSessionMiddlewareRefusesAnExpiredToken(t *testing.T) {
	t.Parallel()
	now := time.Now()
	sessions := testSessionsAt(t, func() time.Time { return now })
	tokens, err := sessions.Start("alice")
	if err != nil {
		t.Fatal(err)
	}
	h := auth.SessionMiddleware(sessions, clientIs(auth.DefaultClientID))(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, step := range []struct {
		at   time.Time
		want int
	}{
		{tokens.AccessExpires.Add(-2 * time.Second), http.StatusOK},
		{tokens.AccessExpires.Add(time.Second), http.StatusUnauthorized},
	} {
		now = step.at
		for name, set := range map[string]func(*http.Request){
			"cookie": func(r *http.Request) { r.AddCookie(&http.Cookie{Name: accessCookie, Value: tokens.Access}) },
			"bearer": func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tokens.Access) },
		} {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/status", http.NoBody)
			set(req)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != step.want {
				t.Errorf("%s, %v from its end: status = %d, want %d: %s",
					name, step.at.Sub(tokens.AccessExpires), rec.Code, step.want, rec.Body)
			}
		}
	}
	if _, err = sessions.Refresh(tokens.Refresh); err != nil {
		t.Errorf("the session ended with its access token: %v", err)
	}
}

// TestSessionMiddlewareAdmitsOnlyALiveAccessToken: an access token admits the
// request from the cookie, a bearer or a WebSocket subprotocol. A refresh or
// pending second-factor token never stands in for one, and the two refusals
// tell "not signed in" from "not valid".
func TestSessionMiddlewareAdmitsOnlyALiveAccessToken(t *testing.T) {
	t.Parallel()
	sessions := testSessions(t)
	tokens, err := sessions.Start("alice")
	if err != nil {
		t.Fatal(err)
	}
	pending, err := sessions.BeginSecondFactor("alice")
	if err != nil {
		t.Fatal(err)
	}
	ended, err := sessions.Start("alice")
	if err != nil {
		t.Fatal(err)
	}
	endedClaims, err := sessions.Authenticate(ended.Access)
	if err != nil {
		t.Fatal(err)
	}
	sessions.Revoke(endedClaims.SessionID)

	tests := []struct {
		name     string
		path     string
		set      func(*http.Request)
		want     int
		wantBody string
	}{
		{"access cookie", "/api/v1/status", func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: accessCookie, Value: tokens.Access})
		}, http.StatusOK, ""},
		{"access bearer", "/api/v1/status", func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+tokens.Access)
		}, http.StatusOK, ""},
		{"websocket subprotocol", "/ws/updates", func(r *http.Request) {
			r.Header.Set("Sec-WebSocket-Protocol", "access_token, "+tokens.Access)
		}, http.StatusOK, ""},
		{"no token", "/api/v1/status", func(*http.Request) {}, http.StatusUnauthorized, "You are not signed in."},
		{"refresh token as a bearer", "/api/v1/status", func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+tokens.Refresh)
		}, http.StatusUnauthorized, "Your session is not valid."},
		{"refresh token in the access cookie", "/api/v1/status", func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: accessCookie, Value: tokens.Refresh})
		}, http.StatusUnauthorized, "Your session is not valid."},
		{"pending token as a bearer", "/api/v1/status", func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+pending.Token)
		}, http.StatusUnauthorized, "Your session is not valid."},
		{"pending token in the access cookie", "/api/v1/status", func(r *http.Request) {
			r.AddCookie(&http.Cookie{Name: accessCookie, Value: pending.Token})
		}, http.StatusUnauthorized, "Your session is not valid."},
		{"ended session", "/api/v1/status", func(r *http.Request) {
			r.Header.Set("Authorization", "Bearer "+ended.Access)
		}, http.StatusUnauthorized, "Your session is not valid."},
	}
	h := auth.SessionMiddleware(sessions, clientIs(auth.DefaultClientID))(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			req := httptest.NewRequest(http.MethodGet, tt.path, http.NoBody)
			tt.set(req)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if !strings.Contains(rec.Body.String(), tt.wantBody) {
				t.Errorf("body = %s, want it to say %q", rec.Body, tt.wantBody)
			}
		})
	}
}

// TestSessionMiddlewareResolvesTheClientPerRequest: the handler sees the
// session's user and the client the resolver names now, never one the caller
// sent; a user whose client cannot be resolved is refused.
func TestSessionMiddlewareResolvesTheClientPerRequest(t *testing.T) {
	t.Parallel()
	sessions := testSessions(t)
	tokens, err := sessions.Start("alice")
	if err != nil {
		t.Fatal(err)
	}

	client := "acme"
	var clientErr error
	clientOf := func(_ context.Context, username string) (string, error) {
		if username != "alice" {
			t.Errorf("resolver asked for %q, want alice", username)
		}
		return client, clientErr
	}
	var gotUser, gotClient string
	var gotSession session.Claims
	h := auth.SessionMiddleware(sessions, clientOf)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		gotUser = auth.UsernameFromContext(r.Context())
		gotClient, _ = auth.ClientIDFromContext(r.Context())
		gotSession, _ = auth.SessionFromContext(r.Context())
	}))
	serve := func() int {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/anything", http.NoBody)
		req.Header.Set("Authorization", "Bearer "+tokens.Access)
		req.Header.Set("X-Client-Id", "attacker-tenant")
		req.Header.Set("X-Username", "root")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := serve(); code != http.StatusOK || gotUser != "alice" || gotClient != "acme" {
		t.Fatalf("first request: status %d user %q client %q, want 200 alice acme", code, gotUser, gotClient)
	}
	if gotSession.Username != "alice" || gotSession.Kind != session.KindBrowser || gotSession.SessionID == "" {
		t.Errorf("session on the context = %+v, want alice's browser session", gotSession)
	}

	client = "globex"
	if code := serve(); code != http.StatusOK || gotClient != "globex" {
		t.Errorf("after a move: status %d client %q, want 200 globex", code, gotClient)
	}

	clientErr = errors.New("database is locked")
	if code := serve(); code != http.StatusUnauthorized {
		t.Errorf("unresolvable client: status %d, want 401", code)
	}
}

// TestSessionMiddlewareTrustsOnlyTheResolvedPATMarker pins the #2450 fix: a
// request skips session verification only when the PAT middleware resolved its
// token and marked the context. A bearer that merely looks like a PAT is not
// enough; the prefix is caller-controlled.
func TestSessionMiddlewareTrustsOnlyTheResolvedPATMarker(t *testing.T) {
	t.Parallel()
	reached := false
	handler := auth.SessionMiddleware(testSessions(t), clientIs(auth.DefaultClientID))(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	request := func(marked bool) *http.Request {
		r := httptest.NewRequest(http.MethodPut, "/api/v1/settings", http.NoBody)
		r.Header.Set("Authorization", "Bearer sd_pat_deadbeef")
		if marked {
			r = r.WithContext(auth.WithAPITokenAuth(r.Context()))
		}
		return r
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, request(false))
	if reached || rec.Code != http.StatusUnauthorized {
		t.Errorf("unmarked PAT-shaped bearer: reached=%t status=%d, want refused with 401", reached, rec.Code)
	}

	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, request(true))
	if !reached {
		t.Errorf("a PAT-authenticated request was refused: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSessionFromRequestNoToken(t *testing.T) {
	t.Parallel()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/status", http.NoBody)
	if _, err := auth.SessionFromRequest(testSessions(t), req); !errors.Is(err, auth.ErrNoSession) {
		t.Errorf("SessionFromRequest with no token = %v, want ErrNoSession", err)
	}
}

func TestExtractTokenFromSubprotocol(t *testing.T) {
	tests := []struct {
		name     string
		protocol string
		expected string
	}{
		{"access_token format", "access_token, mytoken123", "mytoken123"},
		{"bearer format", "bearer, mytoken456", "mytoken456"},
		{"single token fallback", "mytoken789", "mytoken789"},
		{"empty string", "", ""},
		{"access_token at end without token", "something, access_token", ""},
		{"multiple protocols with access_token", "other, access_token, mytoken", "mytoken"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := auth.ExportExtractTokenFromSubprotocol(tt.protocol); got != tt.expected {
				t.Errorf("extractTokenFromSubprotocol(%q) = %q, want %q", tt.protocol, got, tt.expected)
			}
		})
	}
}
