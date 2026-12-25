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

// Releases 0.306 and 0.307 left columns NULL in what a restore and an undone
// rollback wrote. One such entry kept the whole log from being read.
func TestAuditTrailShowsWhatARestoreWrote(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	if _, err := db.Exec(t.Context(), `INSERT INTO audit_log
		(action, user, resource_type, resource_id, new_value_json, timestamp) VALUES
		('access.current_kept', 'seed restore', 'user', 'all', '{"deactivated":["bob"]}', '2026-12-24T00:00:00Z'),
		('access.changes_kept', 'seed update', 'user', 'all', '{"accounts":["bob"]}', '2026-12-24T00:00:01Z')`,
	); err != nil {
		t.Fatal(err)
	}
	w := serveAs(s, authedRequest(t, s, http.MethodGet, APIVersionPrefix+"/audit", "admin", ""))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /audit: %d %s", w.Code, w.Body.String())
	}
	var page AuditTrailResponse
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Entries) != 2 {
		t.Fatalf("%d entries, want 2", len(page.Entries))
	}
	if e := page.Entries[1]; e.Action != "access.current_kept" || e.User != "seed restore" ||
		string(e.After) != `{"deactivated":["bob"]}` || e.Before != nil {
		t.Errorf("the restore's entry = %+v", e)
	}
}
