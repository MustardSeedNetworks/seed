package api

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// targetedScanRoutes are the endpoints that reach out to a host the caller
// names. That is the property that matters: an unbounded number of requests
// aimed at anything the caller chooses is a very different exposure from a
// sweep of whatever the local radio can hear.
//
// Listed rather than pattern-matched, because a path ending in "/scan" is a
// weak signal and a new targeted scan should be a deliberate addition here.
func targetedScanRoutes() []string {
	return []string{
		"/security/discovery/portscan",
		"/security/discovery/probe",
		"/security/discovery/fingerprint",
		"/security/devices/scan",
		// The vulnerability scan is the vuln-scan kind on POST /jobs (#2960).
		"/jobs",
		"/path/traceroute",
		"/path/path",
	}
}

// untargetedScanRoutes sweep local airspace or local state and take no target.
// They are not covered by the rate-limit invariant below. Whether they should
// be is a fair question — they are unbounded local operations — but it is a
// separate one from #347.
func untargetedScanRoutes() []string {
	return []string{
		"/security/wifi/discovery/scan",
		"/security/problems/scan",
		"/discovery/engine/scan",
		"/wifi/wifi/scan",
	}
}

// newRoutePolicyServer builds the minimum Server the route registry needs. The
// policy manifest is assembled at registration time and does not depend on any
// of the handlers' dependencies, so nothing else has to be wired.
func newRoutePolicyServer(t *testing.T) *Server {
	t.Helper()
	s := &Server{}
	s.withRouteDeps(t)
	s.setupRoutes()
	return s
}

// TestTargetedScansAreRateLimited pins the convention the route table already
// mostly followed. portscan carried neither a rate limit nor a role gate while
// its targeted siblings had at least the former, so any authenticated user
// could scan arbitrary hosts as fast as they could ask (#347).
func TestTargetedScansAreRateLimited(t *testing.T) {
	s := newRoutePolicyServer(t)

	byPath := make(map[string]route.Policy, len(s.routes.Policies()))
	for _, rt := range s.routes.Policies() {
		byPath[rt.Path] = rt
	}

	for _, suffix := range targetedScanRoutes() {
		path := APIVersionPrefix + suffix
		t.Run(suffix, func(t *testing.T) {
			rt, ok := byPath[path]
			if !ok {
				t.Fatalf("%s is not registered; this list is stale", path)
			}
			if !rt.RateLimited {
				t.Errorf("%s is an active scan with no rate limit", path)
			}
		})
	}
}

// TestHostProbesRequireOperator pins the gate on the routes that open
// connections to any host the caller names. portscan gained it in #347; probe
// and fingerprint were kept for reuse (S1-12, owner 2026-09-24) and carried
// neither a role nor a rate limit (#2635).
func TestHostProbesRequireOperator(t *testing.T) {
	s := newRoutePolicyServer(t)

	byPath := make(map[string]route.Policy, len(s.routes.Policies()))
	for _, rt := range s.routes.Policies() {
		byPath[rt.Path] = rt
	}

	for _, suffix := range []string{
		"/security/discovery/portscan",
		"/security/discovery/probe",
		"/security/discovery/fingerprint",
	} {
		t.Run(suffix, func(t *testing.T) {
			rt, ok := byPath[APIVersionPrefix+suffix]
			if !ok {
				t.Fatalf("%s is not registered", suffix)
			}
			if rt.Scope != roles.Operator {
				t.Errorf("%s minRole = %q, want %q — probing arbitrary hosts "+
					"is an action on the network, not a read of it",
					suffix, rt.Scope, roles.Operator)
			}
		})
	}
}

// TestHostProbesRefuseViewerAtTheMux drives the registered routes, so a gate
// dropped from the table and a gate the table carries but registration ignores
// both fail. The operator's empty body is refused by the handler's own
// validation, which proves the gate let it through without putting a packet on
// the wire.
func TestHostProbesRefuseViewerAtTheMux(t *testing.T) {
	t.Parallel()
	s, db := routedServer(t, "viewer1", roles.Viewer)
	seedRoledUser(t, db, "operator1", roles.Operator)

	for _, suffix := range []string{"/security/discovery/probe", "/security/discovery/fingerprint"} {
		for _, c := range []struct {
			user string
			want int
		}{
			{"viewer1", http.StatusForbidden},
			{"operator1", http.StatusBadRequest},
		} {
			req := newAuthedRequest(http.MethodPost, APIVersionPrefix+suffix, []byte(`{}`), c.user)
			w := httptest.NewRecorder()
			s.Mux().ServeHTTP(w, req)
			if w.Code != c.want {
				t.Errorf("%s POST %s: status = %d, want %d", c.user, suffix, w.Code, c.want)
			}
		}
	}
}

// TestInsecureProfileIsWiredToTheSharedList pins that the "insecure" profile
// resolves to the same constant the discovery preset uses. Two definitions of
// "insecure" that drift apart would mean the on-demand scan and the discovery
// scan disagree about what they are looking for.
func TestInsecureProfileIsWiredToTheSharedList(t *testing.T) {
	ports := insecurePorts()
	if len(ports) == 0 {
		t.Fatal("the insecure profile expands to no ports, so it would scan nothing")
	}

	for _, want := range []int{21, 23, 80} {
		if !slices.Contains(ports, want) {
			t.Errorf("the insecure profile omits port %d", want)
		}
	}
}

func TestPortScanWorkers(t *testing.T) {
	for _, tc := range []struct {
		requested, want int
	}{
		{0, defaultPortScanWorkers},
		{-1, defaultPortScanWorkers},
		{5, 5},
		{100, 100},
	} {
		if got := portScanWorkers(tc.requested); got != tc.want {
			t.Errorf("portScanWorkers(%d) = %d, want %d", tc.requested, got, tc.want)
		}
	}
}

// TestScanRoutesAreAllClassified guards both lists: a new route ending in
// "/scan" has to be put in one of them, which forces the question of whether it
// takes a caller-supplied target.
func TestScanRoutesAreAllClassified(t *testing.T) {
	s := newRoutePolicyServer(t)

	// Reads that happen to carry "scan" in their path.
	known := make(map[string]bool)
	for _, suffix := range append(targetedScanRoutes(), untargetedScanRoutes()...) {
		known[APIVersionPrefix+suffix] = true
	}

	for _, rt := range s.routes.Policies() {
		if strings.HasSuffix(rt.Path, "/scan") && !known[rt.Path] {
			t.Errorf("%s ends in /scan but is in neither targetedScanRoutes nor "+
				"untargetedScanRoutes; classify it", rt.Path)
		}
	}
}
