package api

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
)

// fakeStarter is the updater's starter on the host. down is why it would not take
// a request; start, if set, is what happens on one.
type fakeStarter struct {
	down    error
	start   func() error
	started int
}

func (f *fakeStarter) Check(context.Context) error { return f.down }

func (f *fakeStarter) Start(context.Context) error {
	f.started++
	if f.start == nil {
		return nil
	}
	return f.start()
}

func (u *updater) useStarter(starter *fakeStarter) {
	u.requests = update.NewRequests(u.dir, "0.300.0", starter, slog.New(slog.DiscardHandler))
}

type updateRequestTest func(t *testing.T, s *Server, starter *fakeStarter, ask func() (*httptest.ResponseRecorder, UpdateResponse))

// eachUpdateRequest is an install and a rollback that an administrator can ask for.
func eachUpdateRequest(t *testing.T, test updateRequestTest) {
	t.Helper()
	for path, body := range map[string]string{"/install": "", "/rollback": rollbackBody} {
		t.Run(strings.TrimPrefix(path, "/"), func(t *testing.T) {
			t.Parallel()
			s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
			keepRollbackPoint(t, s.updates.dir)
			if rec, _ := updateCall(t, s, http.MethodPost, "/check", "admin", ""); rec.Code != http.StatusOK {
				t.Fatalf("check: %d", rec.Code)
			}
			starter := &fakeStarter{}
			s.updates.useStarter(starter)
			test(t, s, starter, func() (*httptest.ResponseRecorder, UpdateResponse) {
				return updateCall(t, s, http.MethodPost, path, "admin", body)
			})
		})
	}
}

func wantNoUpdateRequest(t *testing.T, dir string) {
	t.Helper()
	if req, waiting, err := update.PendingRequest(dir); err != nil || waiting {
		t.Errorf("request waiting: %+v (%v), want none", req, err)
	}
}

func wantUpdaterAnswer(t *testing.T, rec *httptest.ResponseRecorder, down *update.StarterError) {
	t.Helper()
	said := rec.Body.String()
	for _, want := range []string{"Nothing was changed.", down.Name, down.Fix, down.Log} {
		if !strings.Contains(said, want) {
			t.Errorf("the answer does not say %q: %s", want, said)
		}
	}
}

// A request the updater would not take is refused before it is saved, the answer
// and the page say what helps, and it can be asked for again once that is done.
func TestUpdateNothingTakesTheRequest(t *testing.T) {
	t.Parallel()

	for _, down := range []*update.StarterError{
		{State: update.StarterMissing, Name: "seed-update.path"},
		{State: update.StarterOff, Name: "seed-update.path", Fix: "sudo enable-it", Shell: "posix"},
		{State: update.StarterFailed, Name: "seed-update.path", Fix: "sudo restart-it", Log: "sudo show-log", Shell: "posix"},
	} {
		t.Run(string(down.State), func(t *testing.T) {
			t.Parallel()
			eachUpdateRequest(t, func(
				t *testing.T, s *Server, starter *fakeStarter, ask func() (*httptest.ResponseRecorder, UpdateResponse),
			) {
				starter.down = down
				rec, _ := ask()
				wantUpdaterAnswer(t, rec, down)
				if rec.Code != http.StatusConflict || starter.started != 0 {
					t.Errorf("status %d, started %d times", rec.Code, starter.started)
				}
				wantNoUpdateRequest(t, s.updates.dir)
				_, state := updateCall(t, s, http.MethodGet, "", "admin", "")
				want := UpdaterDown{
					State: string(down.State), Name: down.Name, Fix: down.Fix, Log: down.Log, Shell: string(down.Shell),
				}
				if state.Updater == nil || *state.Updater != want {
					t.Errorf("updater = %+v, want %+v", state.Updater, want)
				}

				starter.down = nil
				if _, state = updateCall(t, s, http.MethodGet, "", "admin", ""); state.Updater != nil {
					t.Errorf("updater = %+v once it is ready, want none", state.Updater)
				}
				if rec, state = ask(); rec.Code != http.StatusAccepted || !state.RequestPending {
					t.Errorf("asked again: %d %s", rec.Code, rec.Body)
				}
			})
		})
	}
}

// The answer must not say that nothing was changed while the request is still there.
func TestUpdateRequestIsStillThere(t *testing.T) {
	t.Parallel()

	eachUpdateRequest(t, func(
		t *testing.T, s *Server, starter *fakeStarter, ask func() (*httptest.ResponseRecorder, UpdateResponse),
	) {
		starter.start = func() error {
			if err := os.WriteFile(filepath.Join(s.updates.dir, update.RequestName), []byte("{"), 0o600); err != nil {
				t.Error(err)
			}
			return &update.StarterError{State: update.StarterFailed, Name: WindowsUpdateTask}
		}
		if rec, _ := ask(); rec.Code != http.StatusInternalServerError ||
			!strings.Contains(rec.Body.String(), "may still take it") {
			t.Errorf("status %d: %s", rec.Code, rec.Body)
		}
	})
}

// The page says that nothing took a rollback, and it can be asked for again.
func TestUpdateRollbackExpires(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
	keepRollbackPoint(t, s.updates.dir)
	if err := update.SaveRequest(s.updates.dir, update.Request{
		Action: update.ActionRollback, Trigger: update.TriggerRequest, Version: "0.299.0",
		RequestedAt: time.Now().Add(-time.Hour), By: "admin",
	}); err != nil {
		t.Fatal(err)
	}
	_, state := updateCall(t, s, http.MethodGet, "", "admin", "")
	if state.RequestPending || state.LastAttempt == nil ||
		state.LastAttempt.Outcome != string(update.OutcomeRollbackRefused) {
		t.Fatalf("state = %+v, want no request and a refused rollback", state)
	}
	rec, _ := updateCall(t, s, http.MethodPost, "/rollback", "admin", rollbackBody)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("asked again: %d %s", rec.Code, rec.Body)
	}
}

// Every role may read the update state, but only who may install gets the
// updater's name and the commands for the host. An API token counts as the lower
// of its own role and its owner's.
func TestUpdaterDetailsAreForAnAdministrator(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
	s.updates.useStarter(&fakeStarter{down: &update.StarterError{
		State: update.StarterFailed, Name: "seed-update.path",
		Fix: "sudo restart-it", Log: "sudo show-log", Shell: "posix",
	}})
	const short = `"updater":{"state":"unavailable"}`
	for _, tc := range []struct {
		user, tokenScope string
		details          bool
	}{
		{"admin", "", true},
		{"admin", roles.Admin, true},
		{"operator1", "", false},
		{"viewer1", "", false},
		{"admin", roles.Operator, false},
		{"admin", roles.Viewer, false},
		{"viewer1", roles.Admin, false},
	} {
		req := authedRequest(t, s, http.MethodGet, updatePath, tc.user, "")
		if tc.tokenScope != "" {
			req = req.WithContext(auth.WithTokenScope(req.Context(), tc.tokenScope))
		}
		rec := httptest.NewRecorder()
		s.routes.Handler().ServeHTTP(rec, fromNewPeer(req))
		body := rec.Body.String()
		if rec.Code != http.StatusOK || strings.Contains(body, short) == tc.details {
			t.Errorf("read by %q with token scope %q: %d %s", tc.user, tc.tokenScope, rec.Code, body)
		}
		for _, detail := range []string{"seed-update.path", "restart-it", "show-log", `"state":"failed"`} {
			if strings.Contains(body, detail) != tc.details {
				t.Errorf("read by %q with token scope %q: %q shown = %t", tc.user, tc.tokenScope, detail, !tc.details)
			}
		}
	}
}

// The updater was switched off while an install waited for a run. The install must
// not run by surprise once it is back; Settings says so.
func TestLastRunEndWithdrawsWhatNothingTakes(t *testing.T) {
	t.Parallel()

	f := newRaiseFixture(t)
	f.starter.down = &update.StarterError{State: update.StarterOff, Name: "seed-update.path"}
	f.ends[0]()
	f.ends[1]()
	wantNoUpdateRequest(t, f.dir)
	st, _, err := update.LoadStatus(f.dir)
	if err != nil || st.Outcome != update.OutcomeFailed || !strings.Contains(st.Error, "seed-update.path") {
		t.Errorf("last attempt = %+v (%v), want a failure that names the updater", st, err)
	}
}

// TestTheUpdaterOnThisHost asks the real system for what the package installs to
// start the updater. CI sets the answer to expect: "missing" or "ready".
func TestTheUpdaterOnThisHost(t *testing.T) {
	want := os.Getenv("SEED_TEST_UPDATER")
	if want == "" {
		t.Skip("set SEED_TEST_UPDATER to missing or ready")
	}
	var log strings.Builder
	err := update.NewStarter(UpdateProduct(), slog.New(slog.NewTextHandler(&log, nil))).Check(t.Context())
	if log.Len() > 0 {
		t.Errorf("the system gave no answer: %s", log.String())
	}
	if want == "ready" {
		if err != nil {
			t.Fatalf("Check() = %v, want none", err)
		}
		return
	}
	name := map[string]string{
		"linux": "seed-update.path", "darwin": "com.seed.update", "windows": WindowsUpdateTask,
	}[runtime.GOOS]
	down, ok := errors.AsType[*update.StarterError](err)
	if !ok || down.State != update.StarterMissing || down.Name != name {
		t.Fatalf("Check() = %v, want %s missing", err, name)
	}
}
