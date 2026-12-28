package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/discovery/enumerate"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// writesWithoutRole returns every route that takes a writing method and names
// no role, each with why. A route that takes any method is listed as ANY.
func writesWithoutRole() map[string]string {
	const (
		signedOut = "serves a caller who is not signed in yet"
		ownFactor = "changes the caller's own sign-in"
		inHandler = roleInHandler
		ownScan   = "scans the own network as Seed is set up to; no target can be named"
		reads     = "reads what this computer holds, or a cached answer afresh"
	)
	return map[string]string{
		"POST /api/v1/auth/login":                                signedOut,
		"POST /api/v1/auth/login/totp":                           signedOut,
		"POST /api/v1/auth/webauthn/login/begin":                 signedOut,
		"POST /api/v1/auth/webauthn/login/finish":                signedOut,
		"POST /api/v1/setup/complete":                            signedOut,
		"POST /api/v1/recovery/complete":                         signedOut,
		"POST /api/v1/recovery/passkey/begin":                    signedOut,
		"POST /api/v1/recovery/passkey/finish":                   signedOut,
		"POST /api/v1/recovery/passkey/complete":                 signedOut,
		"POST /api/v1/auth/refresh":                              ownFactor,
		"POST /api/v1/auth/logout":                               ownFactor,
		"POST /api/v1/auth/step-up":                              ownFactor,
		"POST /api/v1/auth/step-up/sso":                          ownFactor,
		"POST /api/v1/auth/step-up/sso/claim":                    ownFactor,
		"POST /api/v1/auth/password":                             ownFactor,
		"POST /api/v1/auth/totp/setup":                           ownFactor,
		"POST /api/v1/auth/totp/verify":                          ownFactor,
		"POST /api/v1/auth/totp/disable":                         ownFactor,
		"POST /api/v1/auth/webauthn/register/begin":              ownFactor,
		"POST /api/v1/auth/webauthn/register/finish":             ownFactor,
		"POST /api/v1/auth/webauthn/credentials/{id}/rename":     ownFactor,
		"DELETE /api/v1/auth/webauthn/credentials/{id}":          ownFactor,
		"PUT /api/v1/users/me/dashboard":                         "saves the caller's own page layout",
		"POST /api/v1/users":                                     inHandler,
		"PATCH /api/v1/users/{username}":                         inHandler,
		"DELETE /api/v1/users/{username}":                        inHandler,
		"POST /api/v1/security/devices/scan":                     ownScan,
		"POST /api/v1/security/problems/scan":                    ownScan,
		"POST /api/v1/security/wifi/discovery/scan":              ownScan,
		"POST /api/v1/discovery/engine/scan":                     ownScan + "; its handler asks for the role when the scan is changed",
		"POST /api/v1/discovery/engine/quick":                    ownScan,
		"POST /api/v1/discovery/engine/full":                     ownScan,
		"POST /api/v1/security/guest-audit/run":                  "probes only the targets that an operator saved",
		"POST /api/v1/telemetry/dhcp/lease":                      reads,
		"POST /api/v1/telemetry/publicip":                        reads,
		"POST /api/v1/reporting/logs/client":                     "adds the caller's own browser messages to the log",
		"POST /api/v1/security/vulnerabilities/validate-api-key": "tries the key in the request and saves nothing",
		"ANY /api/": "answers that there is no such page",
		"ANY /":     "serves the pages",
	}
}

const roleInHandler = "asks for the role in its handler"

// writingRoutes returns the writing methods of each route that names no role,
// as the keys of [writesWithoutRole].
func writingRoutes(s *Server) []string {
	var writes []string
	for _, p := range s.routes.Policies() {
		if p.Scope != "" {
			continue
		}
		if len(p.Methods) == 0 {
			writes = append(writes, "ANY "+p.Path)
		}
		for _, method := range p.Methods {
			if !slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodOptions}, method) {
				writes = append(writes, method+" "+p.Path)
			}
		}
	}
	return writes
}

func TestEveryWritingRouteNamesARole(t *testing.T) {
	listed := writesWithoutRole()
	for _, write := range writingRoutes(newRoutePolicyServer(t)) {
		if listed[write] == "" {
			t.Errorf("%s names no role: give its route a Scope or, with a reason, list it in writesWithoutRole", write)
		}
		delete(listed, write)
	}
	for write := range listed {
		t.Errorf("writesWithoutRole lists %s, which names a role or is not a route", write)
	}
}

// viewerServer is a licensed server on which nothing reaches a network, and a
// call that goes through its real chain as a viewer or an operator.
func viewerServer(t *testing.T) func(user, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	s, db := routedServer(t, "viewer1", roles.Viewer)
	seedRoledUser(t, db, "operator1", roles.Operator)
	if res := s.licenseManager().StartTrial(); !res.Success {
		t.Fatalf("start trial: %+v", res)
	}
	s.publicIP = nil
	s.wifiDiscovery = app.NewWiFiDiscovery(func() *enumerate.WiFiBridge { return nil })
	calls := 0
	return func(user, method, path, body string) *httptest.ResponseRecorder {
		calls++
		access := s.TestAccessToken(t, user)
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = fmt.Sprintf("192.0.2.%d:1", calls) // each its own rate limit
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+access)
		req.Header.Set("X-Csrf-Token", s.TestCSRFToken(t, access))
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, req)
		return w
	}
}

// refusedForRole reports whether w refuses the caller for the role, not for a
// missing step-up or a wrong password, which answer 403 as well.
func refusedForRole(t *testing.T, w *httptest.ResponseRecorder) bool {
	t.Helper()
	return w.Code == http.StatusForbidden && strings.Contains(w.Body.String(), errAdminRequired("").Hint)
}

func TestWritesWithoutARoleAnswerAViewer(t *testing.T) {
	call := viewerServer(t)
	for write, reason := range writesWithoutRole() {
		method, path, _ := strings.Cut(strings.Replace(write, "ANY ", http.MethodPost+" ", 1), " ")
		w := call("viewer1", method, strings.NewReplacer("{", "", "}", "").Replace(path), "{}")
		if refused := refusedForRole(t, w); refused != (reason == roleInHandler) {
			t.Errorf("%s as a viewer: %d %s, but it %s", write, w.Code, w.Body, reason)
		}
		if w.Code == http.StatusTooManyRequests {
			t.Errorf("%s: the rate limit answered, so this says nothing about the role", write)
		}
	}
}

// What a caller aims, or makes heavier, takes an operator.
func TestAimedProbesTakeAnOperator(t *testing.T) {
	call := viewerServer(t)
	for _, probe := range []struct {
		path, body string
		want       int // for the operator; no body here sends a packet
	}{
		{"/path/traceroute", `{}`, http.StatusBadRequest},
		{"/path/path", `{}`, http.StatusBadRequest},
		{"/discovery/engine/scan", `{"portScanIntensity":"quick"}`, http.StatusOK},
		{"/discovery/engine/scan", `{"portScanIntensity":"custom","portScanCustomPorts":[9]}`, http.StatusOK},
		{"/discovery/engine/scan", `{"timingProfile":"aggressive"}`, http.StatusOK},
	} {
		if w := call("viewer1", http.MethodPost, APIVersionPrefix+probe.path, probe.body); !refusedForRole(t, w) {
			t.Errorf("%s %s as a viewer: %d %s, want the role refused", probe.path, probe.body, w.Code, w.Body)
		}
		if w := call("operator1", http.MethodPost, APIVersionPrefix+probe.path, probe.body); w.Code != probe.want {
			t.Errorf("%s %s as an operator: %d %s, want %d", probe.path, probe.body, w.Code, w.Body, probe.want)
		}
	}
}
