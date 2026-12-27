// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/recovery"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/tokens"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/license"
)

// usersTestSetup creates a Server with a temp DB and a pre-seeded
// admin user named "admin" so the request flow can authenticate as
// that user on the request context (#2632). The returned license.Manager is fresh
// (no key activated) so tests can opt-in to Pro by calling
// mgr.StartTrial() when they need it.
func usersTestSetup(t *testing.T) (*Server, *license.Manager, *database.DB) {
	t.Helper()
	db, openErr := database.Open(dbtest.Path(t))
	if openErr != nil {
		t.Fatalf("open db: %v", openErr)
	}
	t.Cleanup(func() { _ = db.Close() })

	licenseDir := t.TempDir()
	mgr, mgrErr := license.NewManagerWithDir(licenseDir)
	if mgrErr != nil {
		t.Fatalf("license manager: %v", mgrErr)
	}

	// Seed the bootstrap admin so handlers that consult callerIsAdmin
	// against the request username find a real row.
	_, createErr := db.CreateUser(t.Context(), "admin", "$2a$10$x", roles.Admin)
	if createErr != nil {
		t.Fatalf("seed admin: %v", createErr)
	}

	s := &Server{passkeyGrants: recovery.NewGrants()}
	s.withRouteDeps(t)
	s.persist = app.NewPersistence(db)
	s.licenseMgr = mgr
	// Wire the identity use-cases (ADR-0024) so callerRole/requireRole and the
	// user/token handlers resolve through the repository ports against the
	// seeded store rather than nil-panicking on a bare server.
	s.initIdentityUseCases()
	return s, mgr, db
}

func TestUserCreate_RequiresAdmin(t *testing.T) {
	t.Parallel()
	s, mgr, db := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}

	// Add a non-admin user.
	_, err := db.CreateUser(t.Context(), "viewer1", "$2a$10$x", roles.Viewer)
	if err != nil {
		t.Fatalf("seed viewer: %v", err)
	}

	body, _ := json.Marshal(
		CreateUserRequest{Username: "newone", Password: "GoodPassw0rd!ABC", Role: roles.Operator},
	)
	req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/users", body, "viewer1")
	w := httptest.NewRecorder()
	s.handleUsers(w, req)

	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
}

func TestUserCreate_RequiresPro(t *testing.T) {
	t.Parallel()
	s, _, _ := usersTestSetup(t)
	// No trial → Free tier → multi_user gate fires.

	body, _ := json.Marshal(
		CreateUserRequest{Username: "newone", Password: "GoodPassw0rd!ABC", Role: roles.Operator},
	)
	req := newAuthedRequest(http.MethodPost, APIVersionPrefix+"/users", body, "admin")
	w := httptest.NewRecorder()
	s.handleUsers(w, req)

	requireToolsErr(t, w, toolsErrCase{"free tier", http.StatusUnprocessableEntity, apierr.Precondition, "", "Pro"})
}

func TestUserCreate_Success(t *testing.T) {
	t.Parallel()
	s, mgr, _ := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}

	body, _ := json.Marshal(
		CreateUserRequest{Username: "operator1", Password: "GoodPassw0rd!ABC", Role: roles.Operator},
	)
	req := newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/users", body, "admin")
	w := httptest.NewRecorder()
	s.handleUsers(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", w.Code, w.Body.String())
	}
	var got UserResponse
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Username != "operator1" || got.Role != roles.Operator {
		t.Errorf("unexpected response: %+v", got)
	}
	if got.AuthProvider != database.AuthProviderLocal {
		t.Errorf("expected auth_provider=local, got %q", got.AuthProvider)
	}
}

func TestUserDelete_RefusesLastAdmin(t *testing.T) {
	t.Parallel()
	s, mgr, db := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}

	// Seed a second admin so we can delete one of them without hitting
	// the self-delete guard, then expect the last-admin guard to fire
	// when we try to delete the remaining admin (us).
	_, err := db.CreateUser(t.Context(), "admin2", "$2a$10$x", roles.Admin)
	if err != nil {
		t.Fatalf("seed admin2: %v", err)
	}

	// First delete admin2 — fine because two admins still exist.
	req := newSteppedUpRequest(t, s, http.MethodDelete, APIVersionPrefix+"/users/admin2", nil, "admin")
	w := httptest.NewRecorder()
	routed(userPath, s.handleUserByName)(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete admin2: status = %d, want 204; body=%s", w.Code, w.Body.String())
	}

	// Now try to delete admin via another admin — there's only one left.
	// We need a second admin to act, so re-seed and then try to delete
	// the first one.
	_, err = db.CreateUser(t.Context(), "admin3", "$2a$10$x", roles.Admin)
	if err != nil {
		t.Fatalf("seed admin3: %v", err)
	}
	// Now demote admin3 and try to delete admin (the only admin left).
	if _, upErr := db.ChangeUser(t.Context(), "admin3", users.Change{Role: roles.Operator}); upErr != nil {
		t.Fatalf("demote admin3: %v", upErr)
	}

	req = newSteppedUpRequest(t, s, http.MethodDelete, APIVersionPrefix+"/users/admin", nil, "admin3")
	w = httptest.NewRecorder()
	routed(userPath, s.handleUserByName)(w, req)
	if w.Code != http.StatusForbidden {
		// admin3 is now an operator → not admin → 403 is the expected guard.
		t.Errorf("non-admin delete: status = %d, want 403; body=%s", w.Code, w.Body.String())
	}
}

func TestUserDelete_RefusesSelfDelete(t *testing.T) {
	t.Parallel()
	s, mgr, _ := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}

	req := newSteppedUpRequest(t, s, http.MethodDelete, APIVersionPrefix+"/users/admin", nil, "admin")
	w := httptest.NewRecorder()
	routed(userPath, s.handleUserByName)(w, req)
	requireToolsErr(t, w, toolsErrCase{"self delete", http.StatusConflict, apierr.Conflict, "", "signed in"})
}

func TestUserList_AdminOnly(t *testing.T) {
	t.Parallel()
	s, mgr, db := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}
	_, err := db.CreateUser(t.Context(), "viewer1", "$2a$10$x", roles.Viewer)
	if err != nil {
		t.Fatalf("seed viewer: %v", err)
	}

	// Non-admin caller → 403.
	req := newAuthedRequest(http.MethodGet, APIVersionPrefix+"/users", nil, "viewer1")
	w := httptest.NewRecorder()
	s.handleUsers(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("viewer list: status = %d, want 403; body=%s", w.Code, w.Body.String())
	}

	// Admin caller → 200 + 2 rows (admin + viewer1).
	req = newAuthedRequest(http.MethodGet, APIVersionPrefix+"/users", nil, "admin")
	w = httptest.NewRecorder()
	s.handleUsers(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("admin list: status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var got []UserResponse
	if decodeErr := json.NewDecoder(w.Body).Decode(&got); decodeErr != nil {
		t.Fatalf("decode: %v", decodeErr)
	}
	if len(got) != 2 {
		t.Errorf("expected 2 users, got %d (%+v)", len(got), got)
	}
}

func TestCurrentUser_ReturnsCallerOwnRecord(t *testing.T) {
	t.Parallel()
	s, _, _ := usersTestSetup(t)

	req := newAuthedRequest(http.MethodGet, APIVersionPrefix+"/users/me", nil, "admin")
	w := httptest.NewRecorder()
	s.handleCurrentUser(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var got UserResponse
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Username != "admin" || got.Role != roles.Admin {
		t.Errorf("unexpected: %+v", got)
	}
}

// Verifies the api_tokens FK cascade by deleting a user that owns
// tokens and asserting the tokens are gone.
func TestDeleteUser_CascadesAPITokens(t *testing.T) {
	t.Parallel()
	s, mgr, db := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}

	// Seed a second admin so we can delete one of them.
	if _, err := db.CreateUser(t.Context(), "bob", "$2a$10$x", roles.Admin); err != nil {
		t.Fatalf("seed bob: %v", err)
	}

	repo := database.NewAPITokenRepository(db)

	// Insert a token owned by bob.
	if err := repo.Insert(t.Context(), tokens.Record{
		ID: "tokn-bob-001", OwnerUsername: "bob", Name: "ci",
		Scope:     roles.Admin,
		TokenHash: "hash-bob", Prefix: "sd_pat_bob",
	}); err != nil {
		t.Fatalf("insert token: %v", err)
	}

	// Delete bob (as admin "admin").
	req := newSteppedUpRequest(t, s, http.MethodDelete, APIVersionPrefix+"/users/bob", nil, "admin")
	w := httptest.NewRecorder()
	routed(userPath, s.handleUserByName)(w, req)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: status = %d; body=%s", w.Code, w.Body.String())
	}

	// Token row should have been cascaded away — Insert again with the
	// same id should succeed (it would conflict if the row remained).
	// First we need to also re-create bob so the FK passes.
	if _, err := db.CreateUser(t.Context(), "bob", "$2a$10$x", roles.Admin); err != nil {
		t.Fatalf("re-create bob: %v", err)
	}
	if err := repo.Insert(t.Context(), tokens.Record{
		ID: "tokn-bob-001", OwnerUsername: "bob", Name: "ci2",
		Scope:     roles.Admin,
		TokenHash: "hash-bob-2", Prefix: "sd_pat_bob2",
	}); err != nil {
		t.Fatalf("re-insert token after cascade: %v", err)
	}
}

// TestUserHandlers_DomainErrorStatus pins how each user-store sentinel maps to
// a status and error code, so moving the sentinels between packages (seed#2750)
// cannot silently turn a 404 or 409 into a 500.
func TestUserHandlers_DomainErrorStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		wantCode int
		wantErr  apierr.Code
	}{
		{
			"create existing",
			http.MethodPost,
			"/users",
			`{"username":"admin","password":"GoodPassw0rd!ABC"}`,
			http.StatusConflict,
			apierr.Conflict,
		},
		{
			"get missing",
			http.MethodGet,
			"/users/ghost",
			"",
			http.StatusNotFound,
			apierr.NotFound,
		},
		{
			"role missing",
			http.MethodPatch,
			"/users/ghost",
			`{"role":"operator"}`,
			http.StatusNotFound,
			apierr.NotFound,
		},
		{
			"deactivate missing",
			http.MethodPatch,
			"/users/ghost",
			`{"isActive":false}`,
			http.StatusNotFound,
			apierr.NotFound,
		},
		{
			"demote last admin",
			http.MethodPatch,
			"/users/admin",
			`{"role":"operator"}`,
			http.StatusConflict,
			apierr.Conflict,
		},
		{
			"delete missing",
			http.MethodDelete,
			"/users/ghost",
			"",
			http.StatusNotFound,
			apierr.NotFound,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s, mgr, _ := usersTestSetup(t)
			if r := mgr.StartTrial(); !r.Success {
				t.Fatalf("StartTrial: %s", r.Message)
			}
			var body []byte
			if tc.body != "" {
				body = []byte(tc.body)
			}
			req := newSteppedUpRequest(t, s, tc.method, APIVersionPrefix+tc.path, body, "admin")
			w := httptest.NewRecorder()
			if tc.path == "/users" {
				s.handleUsers(w, req)
			} else {
				routed(userPath, s.handleUserByName)(w, req)
			}
			assertUserRefusal(t, w, tc.wantCode, tc.wantErr)
		})
	}
}

// TestLastAdminRefusalFitsTheChange: of two administrators who remove each other
// at once, the second passed every check before the store refused it. The answer
// names the part at fault and fits a deactivation too, in the caller's language.
func TestLastAdminRefusalFitsTheChange(t *testing.T) {
	t.Parallel()
	tests := []struct {
		lang, field, want string
		change            users.Change
	}{
		{"en", "isActive", "This is the last active administrator.", users.Change{Active: new(false)}},
		{"es", "isActive", "Este es el último administrador activo.", users.Change{Active: new(false)}},
		{"en", "role", "This is the last active administrator.", users.Change{Role: roles.Viewer}},
	}
	for _, tc := range tests {
		req := httptest.NewRequest(http.MethodPatch, APIVersionPrefix+"/users/admin", http.NoBody)
		req.Header.Set("Accept-Language", tc.lang)
		w := httptest.NewRecorder()
		i18n.Middleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeUserChangeError(w, r, "admin", tc.change, users.ErrLastAdmin)
		})).ServeHTTP(w, req)
		var got apierr.Body
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		if w.Code != http.StatusConflict || got.Field != tc.field ||
			!strings.HasPrefix(got.Message, tc.want) || got.Hint == "" {
			t.Errorf("%s: %d %+v, want 409 on %s starting %q", tc.lang, w.Code, got, tc.field, tc.want)
		}
	}
}

// weakPassword has every character class but is a zxcvbn dictionary pattern,
// so only the score rejects it.
const weakPassword = "Password1234!"

func TestUserCreate_RejectsWeakPassword(t *testing.T) {
	t.Parallel()
	s, mgr, _ := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}

	body, _ := json.Marshal(CreateUserRequest{Username: "operator1", Password: weakPassword, Role: roles.Operator})
	w := httptest.NewRecorder()
	s.handleUsers(w, newAuthedRequest(http.MethodPost, APIVersionPrefix+"/users", body, "admin"))

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", w.Code, w.Body.String())
	}
	var rej apierr.Body
	if err := json.Unmarshal(w.Body.Bytes(), &rej); err != nil || rej.Code != apierr.InvalidInput ||
		rej.Field != "password" || rej.Hint == "" {
		t.Errorf("rejection = %+v (%v), want invalid_input on password with a hint", rej, err)
	}
	if _, err := s.identityUsers.Get(t.Context(), "operator1"); err == nil {
		t.Error("weak-password create persisted the user")
	}
}

// TestUserPasswordChange_PolicyApplies: the fleet password policy holds for a
// self change and an administrator's reset alike, once each has proved itself
// (D-SEED-163: the current password, or a step-up).
func TestUserPasswordChange_PolicyApplies(t *testing.T) {
	cases := []struct {
		name     string
		caller   string
		password string
		want     int
	}{
		{"self change rejects weak", "oper", weakPassword, http.StatusBadRequest},
		{"admin reset rejects weak", "admin", weakPassword, http.StatusBadRequest},
		{"self change rejects too short", "oper", "short", http.StatusBadRequest},
		{"passphrase without classes is accepted", "oper", "quokka lantern orbit marmalade thistle", http.StatusOK},
		{"self change accepts strong", "oper", newPassphrase, http.StatusOK},
		{"admin reset accepts strong", "admin", newPassphrase, http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, db := stepUpServer(t)
			ss := newBrowsers(s)
			before := passwordHash(t, db, "oper")

			var w *httptest.ResponseRecorder
			if tc.caller == "oper" {
				w = changeOwnPassword(t, ss, "oper", tc.password, stepUpPassword)
			} else {
				w = changePassword(t, ss, "admin", "oper", resetBody(t, tc.password), adminStepUp(t, ss))
			}

			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d; body=%s", w.Code, tc.want, w.Body.String())
			}
			if changed := passwordHash(t, db, "oper") != before; changed != (tc.want == http.StatusOK) {
				t.Errorf("hash changed = %v with status %d", changed, w.Code)
			}
		})
	}
}

// assertUserRefusal checks a refused user request: the status, its closed-set
// code and a next step.
func assertUserRefusal(t *testing.T, w *httptest.ResponseRecorder, wantStatus int, wantCode apierr.Code) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body=%s", w.Code, wantStatus, w.Body.String())
	}
	var got apierr.Body
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Code != wantCode || got.Hint == "" {
		t.Errorf("refusal = %+v, want %s with a hint", got, wantCode)
	}
}

// Every account follows roots' username rule, so a name such as an
// email address, a single character or one holding a slash is created and
// then addressed by its escaped path segment.
func TestUserCreate_RootsUsernameRule(t *testing.T) {
	t.Parallel()
	s, mgr, _ := usersTestSetup(t)
	if r := mgr.StartTrial(); !r.Success {
		t.Fatalf("StartTrial: %s", r.Message)
	}
	mux := http.NewServeMux()
	mux.HandleFunc(APIVersionPrefix+"/users/{username}", s.handleUserByName)

	for _, name := range []string{"x", "ops@example.com", "a/b", "opé"} {
		body, _ := json.Marshal(CreateUserRequest{Username: name, Password: "GoodPassw0rd!ABC", Role: roles.Viewer})
		w := httptest.NewRecorder()
		s.handleUsers(w, newSteppedUpRequest(t, s, http.MethodPost, APIVersionPrefix+"/users", body, "admin"))
		if w.Code != http.StatusCreated {
			t.Fatalf("create %q: status = %d, want 201; body=%s", name, w.Code, w.Body.String())
		}

		w = httptest.NewRecorder()
		mux.ServeHTTP(w, newAuthedRequest(http.MethodGet,
			APIVersionPrefix+"/users/"+url.PathEscape(name), nil, "admin"))
		var got UserResponse
		if err := json.NewDecoder(w.Body).Decode(&got); err != nil || got.Username != name {
			t.Errorf("get %q: status %d, user %q, err %v", name, w.Code, got.Username, err)
		}
	}

	for _, name := range []string{"", "net ops", "ad\x00min", strings.Repeat("a", 65)} {
		body, _ := json.Marshal(CreateUserRequest{Username: name, Password: "GoodPassw0rd!ABC", Role: roles.Viewer})
		w := httptest.NewRecorder()
		s.handleUsers(w, newAuthedRequest(http.MethodPost, APIVersionPrefix+"/users", body, "admin"))
		if w.Code != http.StatusBadRequest {
			t.Errorf("create %q: status = %d, want 400", name, w.Code)
		}
	}
}
