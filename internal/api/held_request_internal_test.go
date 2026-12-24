package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/session"
	"github.com/MustardSeedNetworks/roots/pkg/stepup"
	"github.com/pquerna/otp/totp"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/deviceconfig"
	"github.com/MustardSeedNetworks/seed/internal/identity/mfa"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
)

// bodyAfter is a request body that runs before when it is first read.
type bodyAfter struct {
	io.Reader

	before func()
}

func (b *bodyAfter) Read(p []byte) (int, error) {
	if b.before != nil {
		b.before()
		b.before = nil
	}
	return b.Reader.Read(p)
}

// admitted is h behind a sign-in check that lets everyone through, for a test
// that calls a handler which checks its caller itself.
func admitted(h http.HandlerFunc) http.HandlerFunc {
	pass := func(next http.Handler) http.Handler { return next }
	rt := route.New(route.Config{Error: middlewareError, MaxBodyBytes: MaxBodySizeJSON, Auth: pass, AuthAgain: pass})
	rt.Register(
		route.Route{Path: "/", Handler: h, Auth: true, SelfRecheck: true, MaxBodyBytes: deviceconfig.MaxImageBytes},
	)
	return rt.Handler().ServeHTTP
}

func hold(req *http.Request, body string, before func()) {
	req.ContentLength = -1
	req.Body = io.NopCloser(&bodyAfter{Reader: strings.NewReader(body), before: before})
}

// accessChange is one change to the access of the administrator behind a
// request, and the answer a write of theirs gets once it is made.
type accessChange struct {
	name string
	make func(t *testing.T, db *database.DB) error
	want int
}

func accessChanges() []accessChange {
	change := func(c users.Change) func(*testing.T, *database.DB) error {
		return func(t *testing.T, db *database.DB) error {
			t.Helper()
			_, err := db.ChangeUser(t.Context(), "admin", c)
			return err
		}
	}
	return []accessChange{
		{"reset", func(t *testing.T, db *database.DB) error {
			t.Helper()
			return db.ResetCredentials(t.Context(), "admin", "new-hash")
		}, http.StatusUnauthorized},
		{"password", change(users.Change{PasswordHash: "new-hash"}), http.StatusUnauthorized},
		{
			"password and tokens", change(users.Change{PasswordHash: "new-hash", RevokeTokens: true}),
			http.StatusUnauthorized,
		},
		{"deactivated", change(users.Change{Active: new(false)}), http.StatusUnauthorized},
		{"removed", func(t *testing.T, db *database.DB) error {
			t.Helper()
			return db.DeleteUser(t.Context(), "admin")
		}, http.StatusUnauthorized},
		{"role", change(users.Change{Role: roles.Viewer}), http.StatusForbidden},
	}
}

// heldServer is stepUpServer on the Pro trial, with a second administrator and
// the viewers u0 and u1.
func heldServer(t *testing.T) (*Server, *database.DB) {
	t.Helper()
	s, db := stepUpServer(t)
	if res := s.licenseManager().StartTrial(); !res.Success {
		t.Fatalf("StartTrial: %s", res.Message)
	}
	for name, role := range map[string]string{"other": roles.Admin, "u0": roles.Viewer, "u1": roles.Viewer} {
		if _, err := db.CreateUser(t.Context(), name, "$2a$10$x", role); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	return s, db
}

// accessState is everything that says who can use Seed and how.
func accessState(t *testing.T, s *Server, db *database.DB) string {
	t.Helper()
	var state strings.Builder
	for _, query := range []string{
		`SELECT json_group_array(json_array(username, password_hash, role, is_active, token_version, totp_enabled,
			COALESCE(totp_secret, ''), COALESCE(oidc_issuer, ''), COALESCE(external_id, ''))) FROM users`,
		`SELECT json_group_array(json_array(id, owner_username, scope, COALESCE(revoked_at, ''))) FROM api_tokens`,
		`SELECT json_group_array(json_array(user_id, hex(credential_id), name)) FROM webauthn_credentials`,
	} {
		var rows string
		if err := db.QueryRow(t.Context(), query).Scan(&rows); err != nil {
			t.Fatalf("read the access state: %v", err)
		}
		state.WriteString(rows)
	}
	settings, err := json.Marshal(s.config.Security)
	if err != nil {
		t.Fatalf("marshal the settings: %v", err)
	}
	state.Write(settings)
	return state.String()
}

// TestAccessChangesCheckTheCaller: a change to who can use Seed is made on the
// caller's current access.
func TestAccessChangesCheckTheCaller(t *testing.T) {
	cases := append(grantCases(t), ownFactorCases(t)...)
	cases = append(cases, grantCase{
		name: "change the own password", route: "POST /api/v1/auth/password", ownFactor: true,
		path: fixed("/api/v1/auth/password"),
		body: fixed(jsonBody(t, PasswordChangeRequest{CurrentPassword: stepUpPassword, NewPassword: newPassphrase})),
	})
	for _, tc := range cases {
		for _, change := range accessChanges() {
			if tc.ownFactor && change.want == http.StatusForbidden {
				continue // any role may change its own sign-in
			}
			t.Run(tc.name+"/"+change.name, func(t *testing.T) { runHeldGrant(t, tc, change) })
		}
	}
}

func runHeldGrant(t *testing.T, tc grantCase, change accessChange) {
	t.Helper()
	s, db := heldServer(t)
	if tc.prepare != nil {
		tc.prepare(t, s, db, "0")
	}
	method, _, _ := strings.Cut(tc.route, " ")
	req := withStepUp(t, s, newBrowsers(s).request(t, method, tc.path("0"), "admin", ""))
	var after string
	hold(req, tc.body("0"), func() {
		if err := change.make(t, db); err != nil {
			t.Fatalf("%s: %v", change.name, err)
		}
		after = accessState(t, s, db)
	})

	w := serveRouted(s, req)

	if w.Code != change.want {
		t.Errorf("status = %d, want %d: %s", w.Code, change.want, w.Body)
	}
	if accessState(t, s, db) != after {
		t.Error("the refused request changed who can use Seed")
	}
}

// outsideTheUserStore are the stepped-up changes that no transaction of the
// user store makes, each with why.
func outsideTheUserStore() map[string]string {
	return map[string]string{
		"PUT /api/v1/sso/settings":                  "is kept in the config file",
		"POST /api/v1/auth/totp/setup":              "stages a secret for this session",
		"POST /api/v1/auth/webauthn/register/begin": "stages a ceremony for this session",
	}
}

// TestAccessChangesCheckTheCallerInTheStore: the user store compares the
// caller's session itself, and the handler answers its refusal. The step-up's
// clock is read between the route's checks and the store.
// TestAccessWritesCheckTheCaller has every way the store refuses.
func TestAccessChangesCheckTheCallerInTheStore(t *testing.T) {
	for _, tc := range append(grantCases(t), ownFactorCases(t)...) {
		if _, ok := outsideTheUserStore()[tc.route]; ok {
			continue
		}
		t.Run(tc.name, func(t *testing.T) { runStoreCheck(t, tc) })
	}
}

func runStoreCheck(t *testing.T, tc grantCase) {
	t.Helper()
	s, db := heldServer(t)
	var next func()
	s.stepUps = stepup.New(nil, func() time.Time {
		if next != nil {
			run := next
			next = nil
			run()
		}
		return time.Now()
	})
	s.setupRoutes() // the route-level guards hold the store they were built with
	if tc.prepare != nil {
		tc.prepare(t, s, db, "0")
	}
	method, _, _ := strings.Cut(tc.route, " ")
	req := withStepUp(t, s, newBrowsers(s).request(t, method, tc.path("0"), "admin", tc.body("0")))
	var after string
	next = func() {
		if err := db.IncrementTokenVersion(t.Context(), "admin"); err != nil {
			t.Fatalf("end the sessions: %v", err)
		}
		after = accessState(t, s, db)
	}

	w := serveRouted(s, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401: %s", w.Code, w.Body)
	}
	if after == "" || accessState(t, s, db) != after {
		t.Error("the refused request changed who can use Seed")
	}
}

// TestOwnSignInChangesCheckTheCallerInTheStore is the same for the changes to
// the caller's own sign-in that take no step-up.
func TestOwnSignInChangesCheckTheCallerInTheStore(t *testing.T) {
	const sessionID, secret = "session", "JBSWY3DPEHPK3PXP"
	s, db := heldServer(t)
	admin, err := db.GetUser(t.Context(), "admin")
	if err != nil {
		t.Fatal(err)
	}
	passkeyID := []byte("credential")
	if _, err = db.AddWebAuthnCredential(t.Context(), admin.ID,
		mfa.WebAuthnCredential{CredentialID: passkeyID, Name: "old", Record: []byte("{}")}); err != nil {
		t.Fatal(err)
	}
	s.totpEnrolments.stage("admin", sessionID, secret)
	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	before := accessState(t, s, db)
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		body    any
	}{
		{
			"change the password", s.handleChangePassword,
			PasswordChangeRequest{CurrentPassword: stepUpPassword, NewPassword: newPassphrase},
		},
		{"turn TOTP on", s.handleTOTPVerify, TOTPVerifyRequest{Code: code}},
		{"rename a passkey", s.handlePasskeyRename, PasskeyRenameRequest{Name: "new"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(jsonBody(t, tc.body)))
			req.Header.Set("Content-Type", "application/json")
			req.SetPathValue("id", base64.RawURLEncoding.EncodeToString(passkeyID))
			ctx := auth.WithSession(auth.WithUsername(req.Context(), "admin"), session.Claims{
				Username: "admin", SessionID: sessionID, Kind: session.KindBrowser, Epoch: uint64(admin.TokenVersion),
			})
			ctx = users.WithCaller(ctx, users.Caller{
				Username: "admin", Epoch: uint64(admin.TokenVersion), Role: roles.Operator,
			})
			w := httptest.NewRecorder()
			tc.handler(w, req.WithContext(ctx))
			if w.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401: %s", w.Code, w.Body)
			}
		})
	}
	if accessState(t, s, db) != before {
		t.Error("a refused request changed who can use Seed")
	}
}

// guardedWrite is one write behind a sign-in: path fills in the route's
// pattern, and scope is the role it needs.
type guardedWrite struct{ method, pattern, path, scope string }

// guardedWrites are the writes the registrar checks a second time, from the
// route list, so a new one is covered the day it is added.
func guardedWrites(s *Server) []guardedWrite {
	var writes []guardedWrite
	for _, p := range s.routes.Policies() {
		if !p.Auth || p.Hidden || p.SelfRecheck {
			continue
		}
		path := strings.NewReplacer("{", "", "}", "", "...", "").Replace(p.Path)
		for _, method := range p.Methods {
			if method != http.MethodGet && method != http.MethodHead {
				writes = append(writes, guardedWrite{method, p.Path, path, p.Scope})
			}
		}
	}
	return writes
}

func TestEveryWriteChecksTheCaller(t *testing.T) {
	for _, change := range accessChanges() {
		if change.name == "reset" || change.name == "role" {
			t.Run(change.name, func(t *testing.T) { runHeldWrites(t, change) })
		}
	}
}

func runHeldWrites(t *testing.T, change accessChange) {
	t.Helper()
	s, db := heldServer(t)
	for i, write := range guardedWrites(s) {
		if change.want == http.StatusForbidden && write.scope == "" {
			continue // any role may
		}
		restoreAdmin(t, db)
		req := newBrowsers(s).request(t, write.method, write.path, "admin", "")
		req.RemoteAddr = fmt.Sprintf("192.0.2.%d:1", i%250+1)
		read := false
		hold(req, "{}", func() {
			read = true
			if err := change.make(t, db); err != nil {
				t.Fatalf("%s: %v", change.name, err)
			}
		})
		if w := serveRouted(s, req); w.Code != change.want || !read {
			t.Errorf("%s %s: %d, body read %v; want %d after the body: %s",
				write.method, write.path, w.Code, read, change.want, w.Body)
		}
	}
}

func restoreAdmin(t *testing.T, db *database.DB) {
	t.Helper()
	if _, err := db.ChangeUser(t.Context(), "admin", users.Change{Role: roles.Admin, Active: new(true)}); err != nil {
		t.Fatalf("restore admin: %v", err)
	}
}

// TestLargeUploadsCheckTheCallerThemselves has a case for every route that
// leaves the check to its handler, with a body the handler would accept.
func TestLargeUploadsCheckTheCallerThemselves(t *testing.T) {
	eox, err := os.ReadFile("../lifecycle/testdata/eox-response.json")
	if err != nil {
		t.Fatal(err)
	}
	image := url.Values{
		"name":     {"image.bin"},
		"platform": {string(deviceconfig.PlatformCiscoIOS)},
		"hash":     {imageSHA512(testImage)},
	}
	cases := map[string]struct {
		method, target, body, list string
	}{
		"/api/v1/lifecycle/eox": {
			http.MethodPut, "/api/v1/lifecycle/eox", string(eox), "/api/v1/lifecycle/eox",
		},
		"/api/v1/device-images": {
			http.MethodPost, deviceImagesPath + "?" + image.Encode(), testImage, deviceImagesPath,
		},
	}
	s, _ := heldServer(t)
	for _, p := range s.routes.Policies() {
		if !p.SelfRecheck {
			continue
		}
		tc, ok := cases[p.Path]
		if !ok {
			t.Errorf("%s checks its caller itself and has no case here", p.Path)
			continue
		}
		delete(cases, p.Path)
		for _, change := range accessChanges() {
			t.Run(
				p.Path+"/"+change.name,
				func(t *testing.T) { runLargeUpload(t, tc.method, tc.target, tc.body, tc.list, change) },
			)
		}
	}
	if len(cases) > 0 {
		t.Errorf("cases for routes that no longer check their caller themselves: %v", cases)
	}
}

func runLargeUpload(t *testing.T, method, target, body, list string, change accessChange) {
	t.Helper()
	s, db := heldServer(t)
	images, err := app.NewDeviceConfigImages(s.persistence)
	if err != nil {
		t.Fatalf("build image use-case: %v", err)
	}
	s.deviceImages = images
	s.lifecycleEoX = app.NewLifecycleStore(s.persistence)
	read := func() []byte {
		w := serveRouted(s, newBrowsers(s).request(t, http.MethodGet, list, "other", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("list: %d %s", w.Code, w.Body)
		}
		return w.Body.Bytes()
	}
	before := read()
	req := newBrowsers(s).request(t, method, target, "admin", "")
	hold(req, body, func() {
		if changeErr := change.make(t, db); changeErr != nil {
			t.Fatalf("%s: %v", change.name, changeErr)
		}
	})
	if w := serveRouted(s, req); w.Code != change.want {
		t.Errorf("status = %d, want %d: %s", w.Code, change.want, w.Body)
	}
	if after := read(); !bytes.Equal(after, before) {
		t.Errorf("the refused upload was kept: %s", after)
	}
	accepted := newBrowsers(s).request(t, method, target, "other", body)
	if w := serveRouted(s, accepted); w.Code >= http.StatusBadRequest {
		t.Errorf("the same upload from an admitted caller: %d %s", w.Code, w.Body)
	}
}

// TestImageIsCheckedBeforeItIsRecorded: the caller is checked at the end of the
// body and once more when the image is ready.
func TestImageIsCheckedBeforeItIsRecorded(t *testing.T) {
	s, _ := heldServer(t)
	images, err := app.NewDeviceConfigImages(s.persistence)
	if err != nil {
		t.Fatalf("build image use-case: %v", err)
	}
	s.deviceImages = images
	q := url.Values{
		"name":     {"image.bin"},
		"platform": {string(deviceconfig.PlatformCiscoIOS)},
		"hash":     {imageSHA512(testImage)},
	}
	post := func(admit int) (*httptest.ResponseRecorder, int) {
		checks := 0
		pass := func(next http.Handler) http.Handler { return next }
		rt := route.New(route.Config{
			Error: middlewareError, MaxBodyBytes: MaxBodySizeJSON, Auth: pass,
			AuthAgain: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if checks++; checks > admit {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}
					next.ServeHTTP(w, r)
				})
			},
		})
		rt.Register(route.Route{
			Path: "/", Handler: s.handleDeviceImages, Auth: true, SelfRecheck: true,
			MaxBodyBytes: deviceconfig.MaxImageBytes,
		})
		req := newAuthedRequest(http.MethodPost, "/?"+q.Encode(), []byte(testImage), "admin")
		req = req.WithContext(auth.WithClientID(req.Context(), database.DefaultClientID))
		w := httptest.NewRecorder()
		rt.Handler().ServeHTTP(w, req)
		return w, checks
	}
	for admit, want := range []int{http.StatusUnauthorized, http.StatusUnauthorized, http.StatusCreated} {
		w, checks := post(admit)
		if w.Code != want || checks != min(admit+1, 2) {
			t.Errorf("admitted %d times: %d after %d checks, want %d: %s", admit, w.Code, checks, want, w.Body)
		}
	}
}

// deadlineRecorder records the read deadline a handler asks its connection for.
type deadlineRecorder struct {
	*httptest.ResponseRecorder

	read time.Time
}

func (d *deadlineRecorder) SetReadDeadline(at time.Time) error {
	d.read = at
	return nil
}

func (d *deadlineRecorder) SetWriteDeadline(time.Time) error { return nil }

// TestImageUploadExtendsItsReadTime: an image gets more time than the server
// gives an ordinary request, through everything that wraps the route.
func TestImageUploadExtendsItsReadTime(t *testing.T) {
	s, _ := heldServer(t)
	images, err := app.NewDeviceConfigImages(s.persistence)
	if err != nil {
		t.Fatalf("build image use-case: %v", err)
	}
	s.deviceImages = images
	q := url.Values{
		"name":     {"image.bin"},
		"platform": {string(deviceconfig.PlatformCiscoIOS)},
		"hash":     {imageSHA512(testImage)},
	}
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}

	s.Handler().
		ServeHTTP(w, newBrowsers(s).request(t, http.MethodPost, deviceImagesPath+"?"+q.Encode(), "admin", testImage))

	if left := time.Until(w.read); w.Code != http.StatusCreated || left < imageUploadWindow-time.Minute {
		t.Errorf("status %d %s, read time left %s; want 201 and about %s", w.Code, w.Body, left, imageUploadWindow)
	}
}
