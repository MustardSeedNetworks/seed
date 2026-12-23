package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

func TestAuditTrailIsForAdminsOnly(t *testing.T) {
	s, _ := ssoGateServerWithDB(t)
	for user, want := range map[string]int{
		"viewer": http.StatusForbidden, "operator": http.StatusForbidden, "admin": http.StatusOK,
	} {
		w := serveAs(s, authedRequest(t, s, http.MethodGet, APIVersionPrefix+"/audit", user, ""))
		if w.Code != want {
			t.Errorf("%s: %d, want %d", user, w.Code, want)
		}
	}
}

func TestAuditTrailPagesBackThroughEveryEntry(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	const total = auditPageSize + 3
	for range total {
		if err := db.RecordAuditLog(t.Context(), &database.AuditLogEntry{
			Action: "auth.user.created", User: "admin", ResourceType: "user", ResourceID: "dana",
			NewValueJSON: `{"role":"viewer"}`, IPAddress: "192.0.2.7",
		}); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) AuditTrailResponse {
		t.Helper()
		w := serveAs(s, authedRequest(t, s, http.MethodGet, APIVersionPrefix+path, "admin", ""))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, w.Code, w.Body.String())
		}
		var page AuditTrailResponse
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
		return page
	}
	first := get("/audit")
	if len(first.Entries) != auditPageSize || first.NextBefore == 0 {
		t.Fatalf("first page: %d entries, next %d", len(first.Entries), first.NextBefore)
	}
	newest := first.Entries[0]
	if newest.ID != total || string(newest.After) != `{"role":"viewer"}` || newest.Before != nil {
		t.Errorf("newest entry = %+v", newest)
	}
	last := get("/audit?before=" + strconv.FormatInt(first.NextBefore, 10))
	if len(last.Entries) != total-auditPageSize || last.NextBefore != 0 || last.Entries[len(last.Entries)-1].ID != 1 {
		t.Errorf("last page: %d entries, next %d", len(last.Entries), last.NextBefore)
	}

	for _, bad := range []string{"x", "0", "-4"} {
		w := serveAs(s, authedRequest(t, s, http.MethodGet, APIVersionPrefix+"/audit?before="+bad, "admin", ""))
		if w.Code != http.StatusBadRequest {
			t.Errorf("before=%s: %d, want 400", bad, w.Code)
		}
	}
}
