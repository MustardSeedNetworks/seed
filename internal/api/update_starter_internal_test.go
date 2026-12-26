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
)

// fakeStarter is the updater's starter on the host. down is why it would not take
// a request; asked and start, if set, are what happens on a question and on a request.
type fakeStarter struct {
	down    error
	asked   func()
	start   func() error
	started int
}

func (f *fakeStarter) Check(context.Context) error {
	if f.asked != nil {
		f.asked()
	}
	return f.down
}

func (f *fakeStarter) Start(context.Context) error {
	f.started++
	if f.start == nil {
		return nil
	}
	return f.start()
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
			s.updates.starter = starter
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

// A request whose updater does not start is withdrawn: the daily run would take it,
// and going back discards what was saved since. The page says so until the next
// attempt.
func TestUpdateFailedStartWithdrawsTheRequest(t *testing.T) {
	t.Parallel()

	eachUpdateRequest(t, func(
		t *testing.T, s *Server, starter *fakeStarter, ask func() (*httptest.ResponseRecorder, UpdateResponse),
	) {
		starter.start = func() error {
			if _, waiting, err := update.PendingRequest(s.updates.dir); err != nil || !waiting {
				t.Errorf("request waiting at the start: %v (%v), want true", waiting, err)
			}
			return &update.StarterError{State: update.StarterFailed, Name: WindowsUpdateTask}
		}
		if rec, _ := ask(); rec.Code != http.StatusConflict {
			t.Errorf("status %d: %s", rec.Code, rec.Body)
		}
		wantNoUpdateRequest(t, s.updates.dir)
		_, state := updateCall(t, s, http.MethodGet, "", "admin", "")
		if state.Updater == nil || state.Updater.State != "failed" {
			t.Errorf("updater = %+v, want the failure", state.Updater)
		}
		if err := update.SaveStatus(s.updates.dir, update.Status{
			At: time.Now().Add(time.Second), Outcome: update.OutcomeFailed, From: "0.300.0",
		}); err != nil {
			t.Fatal(err)
		}
		if _, state = updateCall(t, s, http.MethodGet, "", "admin", ""); state.Updater != nil {
			t.Errorf("updater = %+v after a later attempt, want none", state.Updater)
		}
		starter.start = nil
		if rec, _ := ask(); rec.Code != http.StatusAccepted {
			t.Errorf("asked again: %d %s", rec.Code, rec.Body)
		}
	})
}

// The updater has the request already, so the update is under way whatever the
// start said.
func TestUpdateStartsAfterAll(t *testing.T) {
	t.Parallel()

	eachUpdateRequest(t, func(
		t *testing.T, s *Server, starter *fakeStarter, ask func() (*httptest.ResponseRecorder, UpdateResponse),
	) {
		starter.start = func() error {
			if _, taken, err := update.TakeRequest(s.updates.dir); err != nil || !taken {
				t.Errorf("taken = %v (%v)", taken, err)
			}
			return context.DeadlineExceeded
		}
		if rec, _ := ask(); rec.Code != http.StatusAccepted {
			t.Errorf("status %d: %s", rec.Code, rec.Body)
		}
	})
}

// The host can take seconds to say whether the updater is ready, and every open
// page asks for it again and again. An install must not wait for that.
func TestUpdateStateHoldsNobodyUp(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
	asked := false
	s.updates.starter = &fakeStarter{asked: func() {
		asked = true
		if !s.updates.requestMu.TryLock() {
			t.Error("the question holds up an install")
			return
		}
		s.updates.requestMu.Unlock()
	}}
	updateCall(t, s, http.MethodGet, "", "admin", "")
	if !asked {
		t.Error("the state does not ask the host")
	}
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

// Settings must not say that a request is gone if it could not be withdrawn, and
// says nothing where the updater had it: its own outcome is the one to show.
func TestWithdrawWaiting(t *testing.T) {
	t.Parallel()

	u := &updater{dir: t.TempDir()}
	u.withdrawWaiting(context.DeadlineExceeded)
	if st, saved, err := update.LoadStatus(u.dir); err != nil || saved {
		t.Errorf("last attempt = %+v (%v), want none", st, err)
	}
	if err := os.WriteFile(filepath.Join(u.dir, update.RequestName), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	u.withdrawWaiting(context.DeadlineExceeded)
	st, _, err := update.LoadStatus(u.dir)
	if err != nil || !strings.Contains(st.Error, "may still take it") {
		t.Errorf("last attempt = %+v (%v), want the request named as still there", st, err)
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
