package api

// PUT /alert-rules replaces the whole rule set, the seeded built-ins included
// (D-SEED-172). POST adds beside them.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// builtinRuleNames are the names of the rules migration 00049 seeds, sorted.
func builtinRuleNames() []string {
	return []string{
		"SNMP authenticationFailure trap", "SNMP linkDown trap",
		"Syslog alert", "Syslog critical", "Syslog emergency", "Syslog error",
	}
}

const replacementRule = `{"name":"only","enabled":true,"matchKind":"syslog-udp","alertType":"system",` +
	`"alertSeverity":"warning","alertTitle":"t","alertMessage":"m"}`

func callAlertRules(s *Server, method, body string) *httptest.ResponseRecorder {
	var rd io.Reader = http.NoBody
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, alertRulesPath, rd)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.handleAlertRules(w, req)
	return w
}

func ruleNames(t *testing.T, db *database.DB) []string {
	t.Helper()
	list, err := db.AlertRules().List(context.Background(), false)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	names := make([]string, 0, len(list))
	for _, r := range list {
		names = append(names, r.Name)
	}
	slices.Sort(names)
	return names
}

func TestAlertRulesFreshInstallListsTheBuiltins(t *testing.T) {
	t.Parallel()
	s, _ := newSeededAlertRulesTestServer(t)
	w := callAlertRules(s, http.MethodGet, "")
	var resp AlertRuleListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	var names []string
	for _, r := range resp.Rules {
		if !r.Enabled {
			t.Errorf("built-in %q is disabled", r.Name)
		}
		names = append(names, r.Name)
	}
	slices.Sort(names)
	if resp.Count != 6 || !slices.Equal(names, builtinRuleNames()) {
		t.Errorf("count=%d names=%v, want the six built-ins", resp.Count, names)
	}
}

func TestAlertRulesPOSTKeepsTheBuiltins(t *testing.T) {
	t.Parallel()
	s, db := newSeededAlertRulesTestServer(t)
	if w := callAlertRules(s, http.MethodPost, replacementRule); w.Code != http.StatusOK {
		t.Fatalf("POST: %d %s", w.Code, w.Body.String())
	}
	want := slices.Sorted(slices.Values(append([]string{"only"}, builtinRuleNames()...)))
	if got := ruleNames(t, db); !slices.Equal(got, want) {
		t.Errorf("rules = %v, want %v", got, want)
	}
}

func TestAlertRulesPUTReplacesTheSet(t *testing.T) {
	t.Parallel()
	s, db := newSeededAlertRulesTestServer(t)
	w := callAlertRules(s, http.MethodPut, `{"rules":[`+replacementRule+`]}`)
	if w.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", w.Code, w.Body.String())
	}
	var resp AlertRuleListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Count != 1 || resp.Rules[0].Name != "only" || resp.Rules[0].ThresholdCount != 1 {
		t.Errorf("response = %+v, want the one new rule", resp)
	}
	if got := ruleNames(t, db); !slices.Equal(got, []string{"only"}) {
		t.Errorf("rules = %v, want only the new rule", got)
	}
	if empty := callAlertRules(s, http.MethodPut, `{"rules":[]}`); empty.Code != http.StatusOK {
		t.Fatalf("PUT empty set: %d %s", empty.Code, empty.Body.String())
	}
	if got := ruleNames(t, db); len(got) != 0 {
		t.Errorf("rules after an empty set = %v, want none", got)
	}
}

// TestAlertRulesPUTInvalidSetChangesNothing sends sets whose last rule is bad:
// every one is a 400 and the built-ins stay.
func TestAlertRulesPUTInvalidSetChangesNothing(t *testing.T) {
	t.Parallel()
	good := replacementRule
	tests := []struct{ name, body string }{
		{"missing rules", `{}`},
		{"not JSON", `{"rules":`},
		{"unknown field", `{"rules":[],"extra":1}`},
		{"missing title", `{"rules":[` + good + `,{"name":"b","alertType":"system","alertSeverity":"warning"}]}`},
		{"duplicate names", `{"rules":[` + good + `,` + good + `]}`},
		{"threshold without window", `{"rules":[` + good + `,{"name":"b","alertType":"system",` +
			`"alertSeverity":"warning","alertTitle":"t","thresholdCount":3}]}`},
		{"negative window", `{"rules":[` + good + `,{"name":"b","alertType":"system",` +
			`"alertSeverity":"warning","alertTitle":"t","windowSeconds":-1}]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s, db := newSeededAlertRulesTestServer(t)
			w := callAlertRules(s, http.MethodPut, tt.body)
			if w.Code != http.StatusBadRequest {
				t.Errorf("status = %d %s, want 400", w.Code, w.Body.String())
			}
			if got := ruleNames(t, db); !slices.Equal(got, builtinRuleNames()) {
				t.Errorf("rules = %v, want the built-ins untouched", got)
			}
		})
	}
}

// TestAlertRulesPUTUnknownGroupChangesNothing proves the group check runs
// for every rule before the write.
func TestAlertRulesPUTUnknownGroupChangesNothing(t *testing.T) {
	t.Parallel()
	s, db := newDeviceGroupsTestServer(t)
	body := `{"rules":[` + replacementRule + `,{"name":"b","alertType":"system","alertSeverity":"warning",` +
		`"alertTitle":"t","groupId":"dg-missing"}]}`
	w := httptest.NewRecorder()
	s.handleAlertRules(w, withClaim(httptest.NewRequest(http.MethodPut, alertRulesPath, strings.NewReader(body))))
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "groupId") {
		t.Errorf("status = %d %s, want a 400 naming groupId", w.Code, w.Body.String())
	}
	if got := ruleNames(t, db); !slices.Equal(got, builtinRuleNames()) {
		t.Errorf("rules = %v, want the built-ins untouched", got)
	}
}

// TestAlertRulesPUTRoundTrips sends GET's body back unchanged.
func TestAlertRulesPUTRoundTrips(t *testing.T) {
	t.Parallel()
	s, db := newSeededAlertRulesTestServer(t)
	listed := callAlertRules(s, http.MethodGet, "")
	w := callAlertRules(s, http.MethodPut, listed.Body.String())
	if w.Code != http.StatusOK {
		t.Fatalf("PUT of GET's body: %d %s", w.Code, w.Body.String())
	}
	var before, after AlertRuleListResponse
	if err := json.Unmarshal(listed.Body.Bytes(), &before); err != nil {
		t.Fatalf("decode GET: %v", err)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &after); err != nil {
		t.Fatalf("decode PUT: %v", err)
	}
	strip := func(rs []AlertRuleResponse) []AlertRuleResponse {
		out := slices.Clone(rs)
		for i := range out {
			out[i].ID, out[i].CreatedAt, out[i].UpdatedAt = 0, "", ""
		}
		return out
	}
	if !slices.Equal(strip(before.Rules), strip(after.Rules)) {
		t.Errorf("round trip changed the rules:\nbefore %+v\nafter  %+v", before.Rules, after.Rules)
	}
	if got := ruleNames(t, db); !slices.Equal(got, builtinRuleNames()) {
		t.Errorf("rules = %v, want the built-ins", got)
	}
}

// TestAlertRulesPUTNeedsAdminAndCSRF drives the routes through the real
// chain: an operator may POST but not PUT, and an admin's PUT needs the CSRF
// token.
func TestAlertRulesPUTNeedsAdminAndCSRF(t *testing.T) {
	t.Parallel()
	call := func(s *Server, user, method, body string, withCSRF bool) *httptest.ResponseRecorder {
		token := s.TestAccessToken(t, user)
		req := httptest.NewRequest(method, alertRulesPath, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		if withCSRF {
			req.Header.Set("X-Csrf-Token", fetchCSRFToken(t, s, token))
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		return rec
	}
	set := `{"rules":[` + replacementRule + `]}`

	op, _ := routedServer(t, "op", roles.Operator)
	if rec := call(op, "op", http.MethodPut, set, true); rec.Code != http.StatusForbidden ||
		!strings.Contains(rec.Body.String(), "admin") {
		t.Errorf("operator PUT: %d %s, want 403 from the role gate", rec.Code, rec.Body.String())
	}
	if rec := call(op, "op", http.MethodPost, replacementRule, true); rec.Code != http.StatusOK {
		t.Errorf("operator POST: %d %s, want 200", rec.Code, rec.Body.String())
	}

	admin, db := routedServer(t, "root", roles.Admin)
	if rec := call(admin, "root", http.MethodPut, set, false); rec.Code != http.StatusForbidden {
		t.Errorf("admin PUT without CSRF: %d %s, want 403", rec.Code, rec.Body.String())
	}
	if got := ruleNames(t, db); !slices.Equal(got, builtinRuleNames()) {
		t.Errorf("rules after a refused PUT = %v, want the built-ins", got)
	}
	if rec := call(admin, "root", http.MethodPut, set, true); rec.Code != http.StatusOK {
		t.Errorf("admin PUT: %d %s, want 200", rec.Code, rec.Body.String())
	}
	if got := ruleNames(t, db); !slices.Equal(got, []string{"only"}) {
		t.Errorf("rules after the admin PUT = %v, want only the new rule", got)
	}
	audits, err := db.GetAuditLogs(
		t.Context(),
		database.AuditLogOptions{ResourceType: database.AlertRulesAuditResource},
	)
	if err != nil || len(audits) != 1 || audits[0].User != "root" ||
		audits[0].OldValueJSON != `{"count":6}` || audits[0].NewValueJSON != `{"count":1}` {
		t.Errorf("audit = %+v (%v), want one replace by root from 6 to 1 rules", audits, err)
	}
}
