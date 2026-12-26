package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// plantUndone puts what the updater leaves in the data directory there: the
// record of an update it undid, and the log lines of the same time.
func plantUndone(t *testing.T, s *Server, version string, cause update.Cause, until time.Time) {
	t.Helper()
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	record := update.UndoneUpdate{Version: version, At: at, Reason: "it did not come up", Cause: cause, Until: until}
	if cause == update.CauseNoRoom {
		record.Room = 1 << 30
	}
	for name, v := range map[string]any{
		update.UndoneName:    record,
		update.UndoneLogName: map[string]any{"at": at, "lines": []string{"opening the database", "<b>out of memory</b>"}},
	} {
		data, err := json.Marshal(v)
		if err == nil {
			err = os.WriteFile(filepath.Join(s.updates.dir, name), data, 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestUpdateStateShowsAnUndoneRelease(t *testing.T) {
	t.Parallel()

	ahead, passed := time.Now().Add(48*time.Hour).UTC(), time.Now().Add(-time.Minute).UTC()
	for name, tc := range map[string]struct {
		mode    update.Mode
		version string
		cause   update.Cause
		until   time.Time
		want    *UndoneUpdate
	}{
		"waits for a newer release": {
			mode: update.ModeAutomatic, version: "0.301.0", cause: update.CauseStartLimit,
			want: &UndoneUpdate{Version: "0.301.0", Cause: "start_limit", Held: true},
		},
		"waits until a date": {
			mode: update.ModeCheck, version: "0.301.0", cause: update.CauseCutShort, until: ahead,
			want: &UndoneUpdate{Version: "0.301.0", Cause: "cut_short", Held: true, Until: &ahead},
		},
		"is tried again": {
			mode: update.ModeAutomatic, version: "0.301.0", cause: update.CauseFailed, until: passed,
			want: &UndoneUpdate{Version: "0.301.0", Cause: "failed", Until: &passed},
		},
		"updates are off": {
			mode: update.ModeOff, version: "0.301.0", cause: update.CauseFailed, until: ahead,
			want: &UndoneUpdate{Version: "0.301.0", Cause: "failed"},
		},
		"waits for room": {
			mode: update.ModeAutomatic, version: "0.301.0", cause: update.CauseNoRoom,
			want: &UndoneUpdate{Version: "0.301.0", Cause: "no_room", Held: true, Room: 1 << 30},
		},
		"this version runs now": {mode: update.ModeAutomatic, version: "0.300.0", cause: update.CauseFailed, until: ahead},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: tc.mode})
			plantUndone(t, s, tc.version, tc.cause, tc.until)
			rec, resp := updateCall(t, s, http.MethodGet, "", "viewer1", "")
			if strings.Contains(rec.Body.String(), "out of memory") {
				t.Errorf("the status carries log lines: %s", rec.Body.String())
			}
			if resp.Undone != nil {
				if resp.Undone.At.IsZero() {
					t.Error("no time given")
				}
				resp.Undone.At = time.Time{}
			}
			if !reflect.DeepEqual(resp.Undone, tc.want) {
				t.Errorf("undone = %+v, want %+v", resp.Undone, tc.want)
			}
		})
	}
}

// The attempt names its cause too, and the other copy that had the data: a cut-off
// that is tried again leaves no undone release to show.
func TestUpdateAttemptNamesItsCause(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
	for outcome, cause := range map[update.Outcome]update.Cause{
		update.OutcomeRolledBack: update.CauseCutShort, update.OutcomeInstalled: "",
		update.OutcomeFailed: update.CauseInUse,
	} {
		st := update.Status{At: time.Now().UTC(), Outcome: outcome, From: "0.300.0", To: "0.301.0", Cause: cause}
		if cause == update.CauseInUse {
			st.Process = 4711
		}
		if err := update.SaveStatus(s.updates.dir, st); err != nil {
			t.Fatal(err)
		}
		_, resp := updateCall(t, s, http.MethodGet, "", "viewer1", "")
		if resp.LastAttempt == nil || resp.LastAttempt.Cause != string(cause) ||
			resp.LastAttempt.Process != st.Process || resp.Undone != nil {
			t.Errorf(
				"%s: lastAttempt = %+v, undone = %+v, want cause %q, process %d alone",
				outcome,
				resp.LastAttempt,
				resp.Undone,
				cause,
				st.Process,
			)
		}
	}
}

// The log lines go to who may install, although the route is a read, which a
// route's Scope lets every role make.
func TestUpdateUndoneLogIsForAnAdministrator(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
	read := func(user, tokenScope string) (int, string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, updatePath+"/undone/log", nil)
		if user != "" {
			req = authedRequest(t, s, http.MethodGet, updatePath+"/undone/log", user, "")
		}
		if tokenScope != "" {
			req = req.WithContext(auth.WithTokenScope(req.Context(), tokenScope))
		}
		rec := httptest.NewRecorder()
		s.routes.Handler().ServeHTTP(rec, fromNewPeer(req))
		if got := rec.Header().Get("Cache-Control"); rec.Code == http.StatusOK && got != "no-store" {
			t.Errorf("Cache-Control = %q, want no-store", got)
		}
		return rec.Code, strings.TrimSpace(rec.Body.String())
	}

	if code, body := read("admin", ""); code != http.StatusOK || body != `{"lines":[]}` {
		t.Errorf("with nothing undone: %d %s", code, body)
	}
	plantUndone(t, s, "0.301.0", update.CauseStartSilent, time.Time{})
	for _, tc := range []struct {
		user, tokenScope string
		want             int
	}{
		{"", "", http.StatusUnauthorized},
		{"viewer1", "", http.StatusForbidden},
		{"operator1", "", http.StatusForbidden},
		{"admin", roles.Viewer, http.StatusForbidden},
		{"admin", roles.Operator, http.StatusForbidden},
		{"viewer1", roles.Admin, http.StatusForbidden},
		{"inactive", "", http.StatusUnauthorized},
	} {
		if code, body := read(tc.user, tc.tokenScope); code != tc.want || strings.Contains(body, "out of memory") {
			t.Errorf("read by %q with token scope %q: %d %s, want %d and no line",
				tc.user, tc.tokenScope, code, body, tc.want)
		}
	}
	code, body := read("admin", "")
	var resp UpdateUndoneLogResponse
	if err := json.Unmarshal([]byte(body), &resp); err != nil {
		t.Fatal(err)
	}
	if want := []string{
		"opening the database",
		"<b>out of memory</b>",
	}; code != http.StatusOK ||
		!slices.Equal(resp.Lines, want) {
		t.Errorf("read by an administrator: %d %q, want %q", code, resp.Lines, want)
	}
}
