package api

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/identity/users"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// The log names accounts and addresses, so every route that reads it takes an
// administrator. Not parallel: the log buffer is the process's own.
func TestOnlyAnAdministratorReadsTheLog(t *testing.T) {
	const line = "a line only an administrator reads"
	s, db := ssoGateServerWithDB(t)
	s.logPath = filepath.Join(t.TempDir(), "seed.log")
	if err := os.WriteFile(s.logPath, []byte(line+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logging.InitBroadcaster(16).Write(logging.NewLogEntry("INFO", line))
	stored := &database.LogEntry{Timestamp: time.Now(), Level: "INFO", Layer: "backend", Message: line}
	if err := db.Logs().Create(t.Context(), stored); err != nil {
		t.Fatal(err)
	}

	seedRoledUser(t, db, "left", roles.Admin)
	inactive := false
	if _, err := db.ChangeUser(t.Context(), "left", users.Change{Active: &inactive}); err != nil {
		t.Fatal(err)
	}

	session := func(user string) func(*testing.T, string) *http.Request {
		return func(t *testing.T, path string) *http.Request {
			return authedRequest(t, s, http.MethodGet, path, user, "")
		}
	}
	apiToken := func(id, owner, scope string) func(*testing.T, string) *http.Request {
		token := mintFor(t, s, id, owner, scope)
		return func(_ *testing.T, path string) *http.Request {
			req := httptest.NewRequest(http.MethodGet, path, http.NoBody)
			req.Header.Set("Authorization", "Bearer "+token)
			return req
		}
	}
	callers := []struct {
		name    string
		request func(*testing.T, string) *http.Request
		want    int
	}{
		{"viewer", session("viewer"), http.StatusForbidden},
		{"operator", session("operator"), http.StatusForbidden},
		{"administrator", session("admin"), http.StatusOK},
		{"administrator's viewer token", apiToken("a", "admin", roles.Viewer), http.StatusForbidden},
		{"administrator's operator token", apiToken("b", "admin", roles.Operator), http.StatusForbidden},
		{"administrator's admin token", apiToken("c", "admin", roles.Admin), http.StatusOK},
		{"viewer's admin token", apiToken("d", "viewer", roles.Admin), http.StatusForbidden},
	}
	routes := []struct {
		path    string
		handler http.HandlerFunc
		shows   string
	}{
		{"/reporting/logs", s.handleLogs, line},
		{"/reporting/logs/query", s.handleLogsQuery, line},
		{"/reporting/logs/recent", s.handleLogsRecent, line},
		{"/reporting/logs/stats", s.handleLogsStats, `"totalCount":`},
	}
	check := func(t *testing.T, w *httptest.ResponseRecorder, want int, shows string) {
		t.Helper()
		if w.Code != want {
			t.Fatalf("status = %d, want %d: %s", w.Code, want, w.Body)
		}
		if got := strings.Contains(w.Body.String(), shows); got != (want == http.StatusOK) {
			t.Errorf("answer holds the log = %t: %s", got, w.Body)
		}
	}
	for _, route := range routes {
		path := APIVersionPrefix + route.path
		for _, caller := range callers {
			t.Run(route.path+" "+caller.name, func(t *testing.T) {
				w := httptest.NewRecorder()
				s.Handler().ServeHTTP(w, caller.request(t, path))
				check(t, w, caller.want, route.shows)
			})
		}
		// Straight at the handler: sign-in already keeps this account out.
		t.Run(route.path+" deactivated administrator", func(t *testing.T) {
			w := httptest.NewRecorder()
			route.handler(w, newAuthedRequest(http.MethodGet, path, nil, "left"))
			check(t, w, http.StatusUnauthorized, route.shows)
		})
	}
}
