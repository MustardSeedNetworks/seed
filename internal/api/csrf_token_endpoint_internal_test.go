// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/testutil"

	"github.com/MustardSeedNetworks/roots/pkg/csrf"
)

// csrfEndpointServer builds a routed Server holding one admin, so a mutating
// write reaches the CSRF wall rather than stopping at the role gate.
func csrfEndpointServer(t *testing.T) *Server {
	t.Helper()

	dir := t.TempDir()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, createErr := db.CreateUser(t.Context(), "admin", "$2a$10$x", roles.Admin); createErr != nil {
		t.Fatalf("seed admin: %v", createErr)
	}

	cfg := testutil.NewConfigBuilder().WithPort(8080).Build()
	netMgr := netif.NewMockManager(netif.DefaultMockConfig())
	s := MustNewServer(t, Deps{
		Config:      cfg,
		ConfigPath:  filepath.Join(dir, "seed.json"),
		NetManager:  netMgr,
		Persistence: app.NewPersistence(db),
	})
	t.Cleanup(s.Close)

	return s
}

// fetchCSRFToken drives GET /auth/csrf through the real chain with the given
// bearer and returns the token the endpoint answered with.
func fetchCSRFToken(t *testing.T, s *Server, bearer string) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/auth/csrf", nil)
	req.Header.Set("Authorization", "Bearer "+bearer)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("GET /auth/csrf = %d, want 200: %s", w.Code, w.Body.String())
	}
	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode CSRF response %q: %v", w.Body.String(), err)
	}
	token := resp["csrfToken"]
	if token == "" {
		token = resp["token"]
	}
	if token == "" {
		t.Fatalf("CSRF response carried no token: %s", w.Body.String())
	}

	return token
}

// TestCSRFTokenEndpointDoesNotInvalidateTheFirstTab pins #2660. The endpoint
// minted with roots' Generate, which *replaces* the session's stored
// token. Both tabs of one session share a bearer, so they share a session key:
// the second tab's fetch silently invalidated the first tab's token and the
// operator's next write there answered 403. roots exposes GetOrCreate for
// exactly this — a token endpoint hands back the session's live token instead
// of rotating it on every read.
func TestCSRFTokenEndpointDoesNotInvalidateTheFirstTab(t *testing.T) {
	s := csrfEndpointServer(t)

	bearer := s.TestAccessToken(t, "admin")

	// Two tabs of one session, in the order a browser opens them.
	firstTab := fetchCSRFToken(t, s, bearer)
	secondTab := fetchCSRFToken(t, s, bearer)

	if firstTab != secondTab {
		t.Errorf("the two tabs of one session hold different CSRF tokens:\n first  = %q\n second = %q\n"+
			"the endpoint rotated the session's token instead of returning the live one", firstTab, secondTab)
	}

	// The operator now writes from the FIRST tab.
	body := `{"speedtest":{"serverId":"seed-csrf-2660"}}`
	req := httptest.NewRequest(http.MethodPut, APIVersionPrefix+"/settings", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Csrf-Token", firstTab)
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)

	if w.Code == http.StatusForbidden {
		t.Fatalf("PUT /settings from the first tab = 403 after a second tab fetched a token: %s", w.Body.String())
	}
	if w.Code != http.StatusOK {
		t.Fatalf("PUT /settings from the first tab = %d, want 200: %s", w.Code, w.Body.String())
	}
}

// TestCSRFTokenEndpointStillMintsForAFreshSession pins the other half: a
// session that has never asked still gets a token, and two different sessions
// never share one.
func TestCSRFTokenEndpointStillMintsForAFreshSession(t *testing.T) {
	s := csrfEndpointServer(t)

	session := s.TestSession(t, "admin")
	first := session.Access
	// A refresh yields a new bearer, which is a new session key.
	refreshed, err := s.RefreshSession(session.Refresh)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	second := refreshed.Access
	if first == second {
		t.Fatalf("a refresh returned the same bearer")
	}

	a := fetchCSRFToken(t, s, first)
	b := fetchCSRFToken(t, s, second)
	if a == b {
		t.Errorf("two sessions were handed the same CSRF token %q", a)
	}
}

// TestStaleCSRFTokenIsNamed: a write with another session's CSRF token is
// refused on the header that carried it. The page of a tab whose session
// another tab renewed goes by that field to fetch the new token and send again.
func TestStaleCSRFTokenIsNamed(t *testing.T) {
	s, _ := stepUpServer(t)
	stale := s.TestCSRFToken(t, s.TestSession(t, "oper").Access)
	renewed := s.TestSession(t, "oper")
	for _, token := range []string{"", stale} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password", strings.NewReader("{}"))
		req.AddCookie(&http.Cookie{Name: CookieAccess, Value: renewed.Access})
		req.Header.Set(csrf.HeaderName, token)
		w := serveRouted(s, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("token %q: status = %d, want 403: %s", token, w.Code, w.Body)
		}
		// auth-ui's CSRF_HEADER, which ui/src/api/client.ts compares it with.
		if got := decodeErr(t, w).Field; got != csrf.HeaderName {
			t.Errorf("token %q: field = %q, want %s", token, got, csrf.HeaderName)
		}
	}
}

// TestCSRFTokenEndpointGivesConcurrentTabsOneToken: tabs that ask at the same
// moment, as after a renewal, all get the token that then stays valid.
func TestCSRFTokenEndpointGivesConcurrentTabsOneToken(t *testing.T) {
	s := csrfEndpointServer(t)
	bearer := s.TestAccessToken(t, "admin")
	handler := s.Handler()

	const tabs = 16
	bodies := make([]string, tabs)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range tabs {
		wg.Go(func() {
			req := httptest.NewRequest(http.MethodGet, APIVersionPrefix+"/auth/csrf", http.NoBody)
			req.Header.Set("Authorization", "Bearer "+bearer)
			w := httptest.NewRecorder()
			<-start
			handler.ServeHTTP(w, req)
			bodies[i] = w.Body.String()
		})
	}
	close(start)
	wg.Wait()

	var got CSRFTokenResponse
	if err := json.Unmarshal([]byte(bodies[0]), &got); err != nil {
		t.Fatalf("decode %q: %v", bodies[0], err)
	}
	for i, body := range bodies {
		if body != bodies[0] {
			t.Errorf("tab %d got %s, tab 0 got %s", i, body, bodies[0])
		}
	}
	if err := s.csrf.Validate(csrf.SessionKey(bearer), got.Token); err != nil {
		t.Errorf("the token the tabs hold is not the session's: %v", err)
	}
}
