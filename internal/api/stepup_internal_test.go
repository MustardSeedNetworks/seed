package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	fndpw "github.com/MustardSeedNetworks/foundation/pkg/password"
	"github.com/MustardSeedNetworks/foundation/pkg/session"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

const stepUpPassword = "correct horse battery staple"

// stepUpServer is a routed server holding an operator and an admin who sign in
// with stepUpPassword.
func stepUpServer(t *testing.T) (*Server, *database.DB) {
	t.Helper()
	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	hash, err := fndpw.Hash(stepUpPassword)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	for _, u := range []struct{ name, role string }{{"oper", roles.Operator}, {"admin", roles.Admin}} {
		if _, err = db.CreateUser(t.Context(), u.name, hash, u.role); err != nil {
			t.Fatalf("create %s: %v", u.name, err)
		}
	}
	s := MustNewServer(t, Deps{
		Config:      testutil.NewConfigBuilder().WithPort(8080).Build(),
		ConfigPath:  filepath.Join(t.TempDir(), "seed.json"),
		NetManager:  netif.NewMockManager(netif.DefaultMockConfig()),
		Persistence: app.NewPersistence(db),
	})
	t.Cleanup(s.Close)
	return s, db
}

// sessions mints one access token per user per test, as a browser holds one
// cookie across requests; the step-up is bound to that session.
type sessions struct {
	s      *Server
	tokens map[string]string
}

func newSessions(s *Server) *sessions { return &sessions{s: s, tokens: map[string]string{}} }

func (ss *sessions) request(t *testing.T, method, path, user, body string) *http.Request {
	t.Helper()
	token, ok := ss.tokens[user]
	if !ok {
		var err error
		if token, err = ss.s.authManager().GenerateAccessToken(t.Context(), user); err != nil {
			t.Fatalf("mint access token for %s: %v", user, err)
		}
		ss.tokens[user] = token
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	csrfToken, err := ss.s.csrfManager().GetOrCreate(auth.GetSessionIDFromRequest(req))
	if err != nil {
		t.Fatalf("mint CSRF token: %v", err)
	}
	req.Header.Set("X-Csrf-Token", csrfToken)
	return req
}

func serveRouted(s *Server, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	return w
}

type errBody struct {
	Code  string `json:"code"`
	Field string `json:"field"`
}

func decodeErr(t *testing.T, w *httptest.ResponseRecorder) errBody {
	t.Helper()
	var b errBody
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("decode %q: %v", w.Body, err)
	}
	return b
}

// stepUp asks for a token in the operator's session.
func stepUp(t *testing.T, ss *sessions, password string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	body, _ := json.Marshal(StepUpRequest{Password: password})
	w := serveRouted(ss.s, ss.request(t, http.MethodPost, "/api/v1/auth/step-up", "oper", string(body)))
	var resp StepUpResponse
	if w.Code == http.StatusOK {
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode step-up: %v", err)
		}
	}
	return w, resp.Token
}

// setMTU posts to a guarded host action, with token when it is not empty.
func setMTU(t *testing.T, ss *sessions, user, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := ss.request(t, http.MethodPost, "/api/v1/network/mtu", user, `{}`)
	if token != "" {
		req.Header.Set(stepUpHeader, token)
	}
	return serveRouted(ss.s, req)
}

func isStepUpRefusal(t *testing.T, w *httptest.ResponseRecorder) bool {
	t.Helper()
	if w.Code != http.StatusForbidden {
		return false
	}
	b := decodeErr(t, w)
	return b.Code == "permission_denied" && b.Field == stepUpHeader
}

func TestHostActionNeedsAFreshStepUp(t *testing.T) {
	s, _ := stepUpServer(t)
	ss := newSessions(s)

	if w := setMTU(t, ss, "oper", ""); !isStepUpRefusal(t, w) {
		t.Fatalf("no token: %d %s, want the step-up refusal", w.Code, w.Body)
	}
	if w := setMTU(t, ss, "oper", "made-up"); !isStepUpRefusal(t, w) {
		t.Fatalf("unknown token: %d %s, want the step-up refusal", w.Code, w.Body)
	}

	w, token := stepUp(t, ss, stepUpPassword)
	if w.Code != http.StatusOK || token == "" {
		t.Fatalf("step-up: %d %s", w.Code, w.Body)
	}
	if w = setMTU(t, ss, "oper", token); isStepUpRefusal(t, w) {
		t.Fatalf("fresh token refused: %s", w.Body)
	}
	if w = setMTU(t, ss, "oper", token); !isStepUpRefusal(t, w) {
		t.Fatalf("spent token: %d %s, want the step-up refusal", w.Code, w.Body)
	}

	_, token = stepUp(t, ss, stepUpPassword)
	if w = setMTU(t, ss, "admin", token); !isStepUpRefusal(t, w) {
		t.Fatalf("another session's token: %d %s, want the step-up refusal", w.Code, w.Body)
	}
}

func TestStepUpWrongPasswordCountsTowardTheUsersLock(t *testing.T) {
	s, db := stepUpServer(t)
	ss := newSessions(s)

	w, token := stepUp(t, ss, "not it")
	if w.Code != http.StatusForbidden || token != "" {
		t.Fatalf("wrong password: %d %s", w.Code, w.Body)
	}
	if b := decodeErr(t, w); b.Code != "permission_denied" || b.Field != "password" {
		t.Fatalf("wrong password error = %+v, want permission_denied on password", b)
	}
	u, err := db.GetUser(t.Context(), "oper")
	if err != nil {
		t.Fatalf("GetUser: %v", err)
	}
	if u.FailedAttempts != 1 {
		t.Fatalf("failed attempts = %d, want 1", u.FailedAttempts)
	}

	// A right password confirms the action but is not a sign-in: the count stays.
	if w, _ = stepUp(t, ss, stepUpPassword); w.Code != http.StatusOK {
		t.Fatalf("step-up: %d %s", w.Code, w.Body)
	}
	if u, err = db.GetUser(t.Context(), "oper"); err != nil || u.FailedAttempts != 1 {
		t.Fatalf("after a right step-up failed attempts = %d (%v), want 1", u.FailedAttempts, err)
	}
	if u, err = db.GetUser(t.Context(), "admin"); err != nil || u.FailedAttempts != 0 {
		t.Fatalf("another user's failed attempts = %d (%v), want 0", u.FailedAttempts, err)
	}
}

func TestStepUpRefusesAnAPIToken(t *testing.T) {
	s, _ := stepUpServer(t)
	req := authedRequest(t, s, http.MethodPost, "/api/v1/network/mtu", "oper", `{}`)
	req = req.WithContext(auth.WithUsername(auth.WithAPITokenAuth(req.Context()), "oper"))
	if _, err := stepUpClaims(req); err == nil {
		t.Fatal("stepUpClaims admitted an API token")
	}
	w := httptest.NewRecorder()
	s.requireStepUp(func(http.ResponseWriter, *http.Request) {
		t.Fatal("guarded handler ran for an API token")
	})(w, req)
	if b := decodeErr(t, w); w.Code != http.StatusForbidden || b.Code != "permission_denied" || b.Field != "" {
		t.Fatalf("API token: %d %+v, want permission_denied without the step-up field", w.Code, b)
	}
}

func TestStepUpGuardsEveryHostAction(t *testing.T) {
	s, _ := stepUpServer(t)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/network/mtu"},
		{http.MethodPost, "/api/v1/telemetry/dhcp/renew"},
		{http.MethodPost, "/api/v1/telemetry/vlan/interface"},
		{http.MethodDelete, "/api/v1/telemetry/vlan/interface"},
		{http.MethodPut, "/api/v1/telemetry/ipconfig/settings"},
		{http.MethodPost, "/api/v1/wifi/wifi/connect"},
		{http.MethodPost, "/api/v1/service/restart"},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			if w := serveRouted(s, authedRequest(t, s, tc.method, tc.path, "admin", `{}`)); !isStepUpRefusal(t, w) {
				t.Fatalf("%d %s, want the step-up refusal", w.Code, w.Body)
			}
		})
	}
}

// withStepUp grants req's session a step-up as username, for tests of what a
// host action does rather than of the guard.
func withStepUp(t *testing.T, s *Server, req *http.Request, username string) *http.Request {
	t.Helper()
	token, _, err := s.stepUps.GrantVerified(t.Context(), session.Claims{
		Username:  username,
		SessionID: auth.GetSessionIDFromRequest(req),
		Kind:      session.KindBrowser,
	}, func(context.Context) error { return nil })
	if err != nil {
		t.Fatalf("grant step-up: %v", err)
	}
	req.Header.Set(stepUpHeader, token)
	return req
}
