package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/version"
)

// keepRollbackPoint writes the daemon's copy of a rollback point the way the
// update verb does, so the routes see what an in-place update leaves.
func keepRollbackPoint(t *testing.T, dir string) {
	t.Helper()
	keepRollbackPointOf(t, dir, strings.TrimPrefix(version.GetVersion(), "v"))
}

func keepRollbackPointOf(t *testing.T, dir, replacedBy string) {
	t.Helper()
	point, err := json.Marshal(update.RollbackPoint{Version: "0.299.0", ReplacedBy: replacedBy, At: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, update.RollbackName), point, 0o600); err != nil {
		t.Fatal(err)
	}
}

// rollbackBody asks for the version keepRollbackPoint keeps.
const rollbackBody = `{"version":"0.299.0"}`

func allUpdateModes() []update.Mode {
	return []update.Mode{update.ModeOff, update.ModeCheck, update.ModeAutomatic}
}

// With no rollback point kept, or one of an update before the release that was then
// installed by hand, there is nothing to offer or to request, in any update mode.
func TestUpdateRollbackWithoutAPoint(t *testing.T) {
	t.Parallel()

	for i, mode := range append(allUpdateModes(), allUpdateModes()...) {
		installedByHand := i >= len(allUpdateModes())
		t.Run(fmt.Sprintf("%s, installed by hand %v", mode, installedByHand), func(t *testing.T) {
			t.Parallel()

			s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: mode})
			if installedByHand {
				keepRollbackPointOf(t, s.updates.dir, "0.300.0")
			}
			if _, resp := updateCall(t, s, http.MethodGet, "", "viewer1", ""); resp.Rollback != nil {
				t.Fatalf("rollback offered with no point: %+v", resp.Rollback)
			}
			rec, _ := updateCall(t, s, http.MethodPost, "/rollback", "admin", rollbackBody)
			if rec.Code != http.StatusConflict {
				t.Fatalf("rollback: %d, want 409 (%s)", rec.Code, rec.Body.String())
			}
			if _, pending, err := update.PendingRequest(s.updates.dir); err != nil || pending {
				t.Fatalf("a refused rollback left a request (%v)", err)
			}
		})
	}
}

// A rollback makes no network request, so it is accepted whatever the update
// mode once a rollback point is kept.
func TestUpdateRollbackRequest(t *testing.T) {
	t.Parallel()

	for _, mode := range allUpdateModes() {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			mirror := newReleaseMirror(t, "v0.301.0", false)
			s := newUpdateTestServer(t, mirror, update.Settings{Mode: mode})
			keepRollbackPoint(t, s.updates.dir)
			if _, before := updateCall(t, s, http.MethodGet, "", "viewer1", ""); before.Rollback == nil ||
				before.Rollback.Version != "0.299.0" {
				t.Fatalf("rollback before the request = %+v", before.Rollback)
			}
			rec, resp := updateCall(t, s, http.MethodPost, "/rollback", "admin", rollbackBody)
			if rec.Code != http.StatusAccepted || !resp.RequestPending || resp.Rollback == nil {
				t.Fatalf("rollback: %d %+v (%s), want 202 pending with the point", rec.Code, resp, rec.Body.String())
			}
			req, pending, err := update.PendingRequest(s.updates.dir)
			if err != nil || !pending || req.Action != update.ActionRollback || req.By != "admin" ||
				req.Version != "0.299.0" {
				t.Fatalf("request = %+v found=%v (%v), want a rollback by admin to 0.299.0", req, pending, err)
			}
			if n := mirror.requests.Load(); n != 0 {
				t.Fatalf("a rollback request made %d release request(s)", n)
			}
		})
	}
}

// The administrator approved going back to the version the dialog showed, and
// what a run saves meanwhile must not be discarded.
func TestUpdateRollbackIsRefused(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name, body string
		run        bool
		wantCode   int
	}{
		{name: "another version kept by now", body: `{"version":"0.298.0"}`, wantCode: http.StatusConflict},
		{name: "during a run", body: rollbackBody, run: true, wantCode: http.StatusConflict},
		{name: "no version", body: `{}`, wantCode: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
			keepRollbackPoint(t, s.updates.dir)
			if tc.run {
				end, err := s.updates.runs.hold(iperfJobKind)
				if err != nil {
					t.Fatal(err)
				}
				defer end()
			}
			rec, _ := updateCall(t, s, http.MethodPost, "/rollback", "admin", tc.body)
			if rec.Code != tc.wantCode {
				t.Fatalf("rollback: %d, want %d (%s)", rec.Code, tc.wantCode, rec.Body.String())
			}
			if _, pending, err := update.PendingRequest(s.updates.dir); err != nil || pending {
				t.Fatalf("a refused rollback left a request (%v)", err)
			}
		})
	}
}

// Install and Roll back share one request file, so the second of the two would
// replace the first without a word.
func TestUpdateRequestIsNotReplaced(t *testing.T) {
	t.Parallel()

	bodies := map[string]string{"/install": "", "/rollback": rollbackBody}
	for first, body := range bodies {
		for second, secondBody := range bodies {
			t.Run(first+" then "+second, func(t *testing.T) {
				t.Parallel()

				s := newUpdateTestServer(
					t,
					newReleaseMirror(t, "v0.301.0", false),
					update.Settings{Mode: update.ModeCheck},
				)
				keepRollbackPoint(t, s.updates.dir)
				updateCall(t, s, http.MethodPost, "/check", "admin", "")
				if rec, _ := updateCall(t, s, http.MethodPost, first, "admin", body); rec.Code != http.StatusAccepted {
					t.Fatalf("%s: %d (%s)", first, rec.Code, rec.Body.String())
				}
				waiting, _, err := update.PendingRequest(s.updates.dir)
				if err != nil {
					t.Fatal(err)
				}
				rec, _ := updateCall(t, s, http.MethodPost, second, "admin", secondBody)
				if rec.Code != http.StatusConflict {
					t.Fatalf("%s: %d, want 409 (%s)", second, rec.Code, rec.Body.String())
				}
				now, pending, err := update.PendingRequest(s.updates.dir)
				if err != nil || !pending || now != waiting {
					t.Fatalf("waiting = %+v pending=%v (%v), want %+v", now, pending, err, waiting)
				}
			})
		}
	}
}

// Rolling back replaces Seed's binary and discards state: like an install, it
// needs a fresh password step-up.
func TestUpdateRollbackNeedsAStepUp(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeCheck})
	keepRollbackPoint(t, s.updates.dir)

	rec := httptest.NewRecorder()
	s.routes.Handler().ServeHTTP(rec,
		fromNewPeer(authedRequest(t, s, http.MethodPost, updatePath+"/rollback", "admin", "")))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("rollback without a step-up: %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if _, pending, err := update.PendingRequest(s.updates.dir); err != nil || pending {
		t.Fatalf("a refused rollback left a request (%v)", err)
	}
}
