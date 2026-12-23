package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/csrf"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

const updatePath = APIVersionPrefix + "/update"

// releaseMirror is a release mirror naming latest as its newest tag. down
// makes it refuse every request; requests counts every one it gets.
type releaseMirror struct {
	*httptest.Server

	requests atomic.Int64
}

func newReleaseMirror(t *testing.T, latest string, down bool) *releaseMirror {
	t.Helper()
	m := &releaseMirror{}
	m.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.requests.Add(1)
		if down || r.URL.Path != "/latest" {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(latest + "\n"))
	}))
	t.Cleanup(m.Close)
	return m
}

// newUpdateTestServer registers the update routes through the real registry,
// so every request meets the same auth, role and CSRF gates as in the daemon.
// The saved source is the mirror, and the running version is 0.300.0.
func newUpdateTestServer(t *testing.T, mirror *releaseMirror, settings update.Settings) *Server {
	t.Helper()
	s, _, db := usersTestSetup(t)
	seedRoledUser(t, db, "operator1", roles.Operator)
	seedRoledUser(t, db, "viewer1", roles.Viewer)
	dir := t.TempDir()
	settings.Source = mirror.URL
	if err := update.SaveSettings(dir, settings); err != nil {
		t.Fatal(err)
	}
	s.updates = &updater{
		dir:       dir,
		checker:   newMirrorChecker(t, mirror, dir, func() (bool, error) { return true, nil }),
		runs:      newRunLock(dir),
		startTask: func(context.Context, string) error { return nil },
	}
	s.routes = s.newRegistrar()
	s.routes.RegisterAll(s.updateRoutes())
	return s
}

func updateCall(t *testing.T, s *Server, method, path, user, body string) (*httptest.ResponseRecorder, UpdateResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.routes.Handler().
		ServeHTTP(rec, fromNewPeer(withStepUp(t, s, authedRequest(t, s, method, updatePath+path, user, body))))
	var resp UpdateResponse
	if rec.Code < http.StatusBadRequest {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
	}
	return rec, resp
}

// fromNewPeer gives req a client address no other request in the test used,
// so the per-address endpoint limiter on check and install never decides it.
func fromNewPeer(req *http.Request) *http.Request {
	var b [2]byte
	_, _ = rand.Read(b[:])
	req.RemoteAddr = netip.AddrPortFrom(netip.AddrFrom4([4]byte{10, 99, b[0], b[1]}), 40000).String()
	return req
}

// Reading is open to every role; every change is admin only and needs the
// session's CSRF token.
func TestUpdateRouteGates(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeCheck})
	settings := `{"mode":"check"}`

	for _, user := range []string{"viewer1", "operator1", "admin"} {
		if rec, _ := updateCall(t, s, http.MethodGet, "", user, ""); rec.Code != http.StatusOK {
			t.Errorf("GET by %s: %d, want 200 (%s)", user, rec.Code, rec.Body.String())
		}
	}
	for _, route := range []struct{ method, path, body string }{
		{http.MethodPut, "/settings", settings},
		{http.MethodPost, "/check", ""},
		{http.MethodPost, "/install", ""},
		{http.MethodPost, "/rollback", ""},
	} {
		for _, user := range []string{"viewer1", "operator1"} {
			if rec, _ := updateCall(
				t,
				s,
				route.method,
				route.path,
				user,
				route.body,
			); rec.Code != http.StatusForbidden {
				t.Errorf("%s %s by %s: %d, want 403", route.method, route.path, user, rec.Code)
			}
		}
		noCSRF := authedRequest(t, s, route.method, updatePath+route.path, "admin", route.body)
		noCSRF.Header.Del("X-Csrf-Token")
		rec := httptest.NewRecorder()
		s.routes.Handler().ServeHTTP(rec, fromNewPeer(noCSRF))
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s by admin without a CSRF token: %d, want 403", route.method, route.path, rec.Code)
		}
		unauthenticated := httptest.NewRecorder()
		s.routes.Handler().ServeHTTP(unauthenticated,
			fromNewPeer(httptest.NewRequest(route.method, updatePath+route.path, nil)))
		if unauthenticated.Code != http.StatusUnauthorized {
			t.Errorf("%s %s unauthenticated: %d, want 401", route.method, route.path, unauthenticated.Code)
		}
	}
	if _, pending, err := update.PendingRequest(s.updates.dir); err != nil || pending {
		t.Fatalf("a refused request left an install request (%v)", err)
	}

	// The same chain admits an admin with a token, so the refusals above are
	// the gates and not a broken fixture.
	if rec, _ := updateCall(t, s, http.MethodPost, "/check", "admin", ""); rec.Code != http.StatusOK {
		t.Fatalf("admin check: %d (%s)", rec.Code, rec.Body.String())
	}
	if rec, _ := updateCall(t, s, http.MethodPost, "/install", "admin", ""); rec.Code != http.StatusAccepted {
		t.Fatalf("admin install: %d (%s)", rec.Code, rec.Body.String())
	}
}

func TestUpdateSettingsRoundTrip(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		body     string
		wantCode int
		want     string
	}{
		{name: "off", body: `{"mode":"off"}`, wantCode: http.StatusOK, want: "off"},
		{name: "check", body: `{"mode":"check"}`, wantCode: http.StatusOK, want: "check"},
		{name: "automatic", body: `{"mode":"automatic"}`, wantCode: http.StatusOK, want: "automatic"},
		{name: "unknown mode", body: `{"mode":"always"}`, wantCode: http.StatusBadRequest, want: "automatic"},
		{name: "wrong case", body: `{"mode":"Check"}`, wantCode: http.StatusBadRequest, want: "automatic"},
		{name: "empty mode", body: `{"mode":""}`, wantCode: http.StatusBadRequest, want: "automatic"},
		{name: "mode missing", body: `{}`, wantCode: http.StatusBadRequest, want: "automatic"},
		{name: "the old pair", body: `{"check":true,"automatic":false}`, wantCode: http.StatusBadRequest, want: "automatic"},
		{
			name: "source is not settable here", body: `{"mode":"check","source":"/tmp"}`,
			wantCode: http.StatusBadRequest, want: "automatic",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mirror := newReleaseMirror(t, "v0.301.0", false)
			s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeAutomatic})
			rec, resp := updateCall(t, s, http.MethodPut, "/settings", "admin", tc.body)
			if rec.Code != tc.wantCode {
				t.Fatalf("PUT %s: %d, want %d (%s)", tc.body, rec.Code, tc.wantCode, rec.Body.String())
			}
			// A refused change leaves the saved mode; the source is never changed here.
			want := UpdateSettings{Mode: tc.want, Source: mirror.URL}
			saved, err := update.LoadSettings(s.updates.dir)
			if err != nil || (UpdateSettings{Mode: string(saved.Mode), Source: saved.Source}) != want {
				t.Fatalf("saved %+v (%v), want %+v", saved, err, want)
			}
			if tc.wantCode == http.StatusOK && resp.Settings != want {
				t.Fatalf("answered %+v, want %+v", resp.Settings, want)
			}
			if _, again := updateCall(t, s, http.MethodGet, "", "viewer1", ""); again.Settings != want {
				t.Fatalf("read back %+v, want %+v", again.Settings, want)
			}
			if mirror.requests.Load() != 0 {
				t.Fatal("changing a setting called out")
			}
		})
	}
}

// The daemon's check against a release mirror: it reports a newer release and
// nothing else, says why when the source cannot be reached, and with checking
// off makes no request at all.
func TestUpdateCheck(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name          string
		latest        string
		down          bool
		settings      update.Settings
		wantCode      int
		wantAvailable bool
		wantError     bool
		wantRequests  int64
	}{
		{
			name: "newer", latest: "v0.301.0", settings: update.Settings{Mode: update.ModeCheck},
			wantCode: http.StatusOK, wantAvailable: true, wantRequests: 1,
		},
		{
			name: "same", latest: "v0.300.0", settings: update.Settings{Mode: update.ModeCheck},
			wantCode: http.StatusOK, wantRequests: 1,
		},
		{
			name: "older", latest: "v0.299.9", settings: update.Settings{Mode: update.ModeCheck},
			wantCode: http.StatusOK, wantRequests: 1,
		},
		{
			name: "source down", down: true, settings: update.Settings{Mode: update.ModeCheck},
			wantCode: http.StatusOK, wantError: true, wantRequests: 1,
		},
		{
			name: "updates off", latest: "v0.301.0", settings: update.Settings{Mode: update.ModeOff},
			wantCode: http.StatusConflict,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mirror := newReleaseMirror(t, tc.latest, tc.down)
			s := newUpdateTestServer(t, mirror, tc.settings)
			rec, resp := updateCall(t, s, http.MethodPost, "/check", "admin", "")
			if rec.Code != tc.wantCode {
				t.Fatalf("check: %d, want %d (%s)", rec.Code, tc.wantCode, rec.Body.String())
			}
			if got := mirror.requests.Load(); got != tc.wantRequests {
				t.Fatalf("the check made %d request(s), want %d", got, tc.wantRequests)
			}
			if tc.wantCode != http.StatusOK {
				return
			}
			avail := resp.Availability
			if avail == nil || avail.Available != tc.wantAvailable || (avail.Error != "") != tc.wantError {
				t.Fatalf("availability = %+v; want available=%v error=%v", avail, tc.wantAvailable, tc.wantError)
			}
			if avail.Running != "0.300.0" {
				t.Fatalf("running = %q", avail.Running)
			}
			// A mirror has no release notes page; only GitHub does.
			if avail.NotesURL != "" {
				t.Fatalf("notesUrl = %q for a mirror", avail.NotesURL)
			}
		})
	}
}

// Air-gapped: with both opt-ins off, no part of the daemon reaches the source,
// whatever is asked of it, and the supervised checker's round makes no call.
// newMirrorChecker is the daemon's checker, at v0.300.0, reaching mirror.
func newMirrorChecker(
	t *testing.T, mirror *releaseMirror, dir string, setupComplete func() (bool, error),
) *update.Checker {
	t.Helper()
	checker, err := update.NewChecker(UpdateProduct(), dir, "v0.300.0", setupComplete)
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := mirror.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("the mirror's client has no *http.Transport")
	}
	checker.Transport = transport
	checker.Log = slog.New(slog.DiscardHandler)
	return checker
}

// TestUpdateCheckWaitsForSetup: with checking on, a daemon whose admin is not
// set up asks no release source (FR-F1).
func TestUpdateCheckWaitsForSetup(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	dir := t.TempDir()
	if err := update.SaveSettings(dir, update.Settings{Mode: update.ModeCheck, Source: mirror.URL}); err != nil {
		t.Fatal(err)
	}
	checker := newMirrorChecker(t, mirror, dir, func() (bool, error) { return false, nil })
	_, _ = checker.Check(t.Context())
	if n := mirror.requests.Load(); n != 0 {
		t.Fatalf("unclaimed daemon made %d release requests", n)
	}
}

func TestUpdateOffMakesNoRequest(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeOff})

	if _, err := s.updates.checker.Check(t.Context()); !errors.Is(err, update.ErrCheckOff) {
		t.Fatalf("checker round with updates off: %v, want ErrCheckOff", err)
	}
	updateCall(t, s, http.MethodGet, "", "admin", "")
	updateCall(t, s, http.MethodPost, "/check", "admin", "")
	updateCall(t, s, http.MethodPost, "/install", "admin", "")
	updateCall(t, s, http.MethodGet, "/changelog", "admin", "")
	if n := mirror.requests.Load(); n != 0 {
		t.Fatalf("updates off, and the daemon made %d request(s)", n)
	}
}

func TestUpdateInstall(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		latest   string
		mode     update.Mode
		checkNow bool
		wantCode int
	}{
		{name: "newer release found", latest: "v0.301.0", mode: update.ModeCheck, checkNow: true, wantCode: http.StatusAccepted},
		{name: "updates off", latest: "v0.301.0", mode: update.ModeOff, wantCode: http.StatusConflict},
		{name: "nothing checked yet", latest: "v0.301.0", mode: update.ModeCheck, wantCode: http.StatusConflict},
		{name: "already current", latest: "v0.300.0", mode: update.ModeCheck, checkNow: true, wantCode: http.StatusConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mirror := newReleaseMirror(t, tc.latest, false)
			s := newUpdateTestServer(t, mirror, update.Settings{Mode: tc.mode})
			if tc.checkNow {
				if rec, _ := updateCall(t, s, http.MethodPost, "/check", "admin", ""); rec.Code != http.StatusOK {
					t.Fatalf("check: %d", rec.Code)
				}
			}
			rec, resp := updateCall(t, s, http.MethodPost, "/install", "admin", "")
			if rec.Code != tc.wantCode {
				t.Fatalf("install: %d, want %d (%s)", rec.Code, tc.wantCode, rec.Body.String())
			}
			_, pending, err := update.PendingRequest(s.updates.dir)
			if err != nil {
				t.Fatal(err)
			}
			if wantPending := tc.wantCode == http.StatusAccepted; pending != wantPending ||
				resp.RequestPending != wantPending {
				t.Fatalf("request pending on disk %v, answered %v; want %v", pending, resp.RequestPending, wantPending)
			}
		})
	}
}

// Windows watches no request file, so Install starts the update task. A task
// that does not start leaves the request for the daily run.
func TestUpdateInstallStartsTheWindowsTask(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
	var started []string
	s.updates.startTask = func(_ context.Context, task string) error {
		if _, pending, err := update.PendingRequest(s.updates.dir); err != nil || !pending {
			t.Errorf("the task started before the request was saved (%v)", err)
		}
		started = append(started, task)
		return errors.New("schtasks: access denied")
	}
	if rec, _ := updateCall(t, s, http.MethodPost, "/check", "admin", ""); rec.Code != http.StatusOK {
		t.Fatalf("check: %d", rec.Code)
	}
	rec, resp := updateCall(t, s, http.MethodPost, "/install", "admin", "")
	if rec.Code != http.StatusAccepted || !resp.RequestPending || !slices.Equal(started, []string{WindowsUpdateTask}) {
		t.Fatalf("install: %d, pending %v, started %q", rec.Code, resp.RequestPending, started)
	}
}

// raiseFixture is an updater with an install waiting and two runs holding the
// lock.
type raiseFixture struct {
	*updater

	waiting update.Request
	started int
	ends    []func()
}

func newRaiseFixture(t *testing.T) *raiseFixture {
	t.Helper()
	f := &raiseFixture{waiting: update.Request{
		Action: update.ActionInstall, Trigger: update.TriggerRequest,
		RequestedAt: time.Date(2026, time.December, 1, 3, 0, 0, 0, time.UTC), By: "admin",
	}}
	f.updater = &updater{dir: t.TempDir(), startTask: func(context.Context, string) error {
		f.started++
		return nil
	}}
	f.runs = newRunLock(f.dir)
	f.runs.onIdle(f.reraiseRequest)
	for _, kind := range []string{speedtestJobKind, iperfJobKind} {
		end, err := f.runs.hold(kind)
		if err != nil {
			t.Fatal(err)
		}
		f.ends = append(f.ends, end)
	}
	if err := update.SaveRequest(f.dir, f.waiting); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *raiseFixture) request(t *testing.T) update.Request {
	t.Helper()
	req, pending, err := update.PendingRequest(f.dir)
	if err != nil || !pending {
		t.Fatalf("request pending %v, %v; want it waiting", pending, err)
	}
	return req
}

// A request made during a run waits for it. The last run to end raises it
// again, unchanged but for its time, so it does not wait for the daily run.
func TestLastRunEndRaisesTheWaitingRequest(t *testing.T) {
	t.Parallel()

	f := newRaiseFixture(t)
	f.ends[0]()
	if req := f.request(t); f.started != 0 || req != f.waiting {
		t.Fatalf("raised with a run active: %+v, task started %d times", req, f.started)
	}
	f.ends[1]()
	raised := f.request(t)
	if f.started != 1 || !raised.RequestedAt.After(f.waiting.RequestedAt) {
		t.Fatalf("request after the last run = %+v, task started %d times; want it raised once", raised, f.started)
	}
	if raised.RequestedAt = f.waiting.RequestedAt; raised != f.waiting {
		t.Fatalf("request raised as %+v, want %+v", raised, f.waiting)
	}
}

// A run that starts first refuses a rollback for good: raised later it would
// discard what the run saved. Settings shows that it did not run.
func TestLastRunEndDropsAWaitingRollback(t *testing.T) {
	t.Parallel()

	f := newRaiseFixture(t)
	if err := update.SaveRequest(f.dir, update.Request{
		Action: update.ActionRollback, Trigger: update.TriggerRequest,
		RequestedAt: time.Now(), By: "admin", Version: "0.299.0",
	}); err != nil {
		t.Fatal(err)
	}
	f.ends[0]()
	f.ends[1]()
	if _, pending, err := update.PendingRequest(f.dir); f.started != 0 || pending || err != nil {
		t.Fatalf("task started %d times, request pending %v, %v", f.started, pending, err)
	}
	st, found, err := update.LoadStatus(f.dir)
	if err != nil || !found || st.Outcome != update.OutcomeRollbackRefused || st.Error == "" {
		t.Fatalf("last attempt = %+v found=%v (%v), want the refusal and its reason", st, found, err)
	}
}

func TestRunEndWithNothingWaitingStartsNothing(t *testing.T) {
	t.Parallel()

	f := newRaiseFixture(t)
	if _, _, err := update.TakeRequest(f.dir); err != nil {
		t.Fatal(err)
	}
	f.ends[0]()
	f.ends[1]()
	if _, pending, err := update.PendingRequest(f.dir); f.started != 0 || pending || err != nil {
		t.Fatalf("task started %d times, request pending %v, %v", f.started, pending, err)
	}
}

// A shutdown ends the runs too. An update started then would bring back a
// service the operator is stopping.
func TestStoppingDaemonRaisesNothing(t *testing.T) {
	t.Parallel()

	f := newRaiseFixture(t)
	if err := (&Server{updates: f.updater, csrf: csrf.NewManager()}).Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.ends[0]()
	f.ends[1]()
	if req := f.request(t); f.started != 0 || req != f.waiting {
		t.Fatalf("raised while stopping: %+v, task started %d times", req, f.started)
	}
}

// The update finds the MSI install by its upgrade code and folder, and starts
// the task by name, so the MSI must be built with the same ones.
func TestInstallerMatchesTheUpdatePolicy(t *testing.T) {
	t.Parallel()

	pkg := UpdateProduct().WindowsPackage
	for _, workflow := range []string{"ci.yml", "release.yml"} {
		raw, err := os.ReadFile("../../.github/workflows/" + workflow)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"upgrade-code: " + pkg.UpgradeCode + "\n",
			"install-dir-name: " + pkg.InstallDir + "\n",
			"update-task-name: " + WindowsUpdateTask + "\n",
		} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s does not build the MSI with %q", workflow, want)
			}
		}
	}
}

// The notice follows the opt-in: a release found before checking was turned
// off is not shown after it, and the last attempt the verb recorded is.
func TestUpdateStateFollowsTheOptIn(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeCheck})
	updateCall(t, s, http.MethodPost, "/check", "admin", "")
	if _, resp := updateCall(t, s, http.MethodGet, "", "viewer1", ""); resp.Availability == nil {
		t.Fatal("no availability after a check")
	}
	updateCall(t, s, http.MethodPut, "/settings", "admin", `{"mode":"off"}`)
	_, resp := updateCall(t, s, http.MethodGet, "", "viewer1", "")
	if resp.Availability != nil {
		t.Fatalf("availability %+v shown with checking off", resp.Availability)
	}

	st := update.Status{Outcome: update.OutcomeRolledBack, From: "0.300.0", To: "0.301.0", Error: "health check"}
	if err := update.SaveStatus(s.updates.dir, st); err != nil {
		t.Fatal(err)
	}
	_, resp = updateCall(t, s, http.MethodGet, "", "viewer1", "")
	if resp.LastAttempt == nil || resp.LastAttempt.Outcome != "rolled_back" || resp.LastAttempt.To != "0.301.0" {
		t.Fatalf("lastAttempt = %+v", resp.LastAttempt)
	}
}

// TestUpdateAttemptCutShort: an attempt that has not ended is under way at
// first, and cut off once no update could still be running.
func TestUpdateAttemptCutShort(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeOff})
	for age, want := range map[time.Duration]bool{time.Minute: false, time.Hour: true} {
		st := update.Status{
			At: time.Now().Add(-age).UTC(), Outcome: update.OutcomeUnsettled, From: "0.300.0", To: "0.301.0",
		}
		if err := update.SaveStatus(s.updates.dir, st); err != nil {
			t.Fatal(err)
		}
		_, resp := updateCall(t, s, http.MethodGet, "", "viewer1", "")
		if resp.LastAttempt == nil || resp.LastAttempt.Outcome != "unsettled" || resp.LastAttempt.CutShort != want {
			t.Errorf("after %s: lastAttempt = %+v, want cutShort %v", age, resp.LastAttempt, want)
		}
	}
}

func TestRunLock(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	l := newRunLock(dir)

	release, err := l.hold(speedtestJobKind)
	if err != nil {
		t.Fatalf("hold a speed test: %v", err)
	}
	if !l.Active() {
		t.Fatal("a speed test is running and Active is false")
	}
	// The update verb is another process: it cannot take the lock now.
	if _, err = update.NewRunGuard(dir).Acquire(); !errors.Is(err, update.ErrRunLockHeld) {
		t.Fatalf("the verb took the lock under a run: %v", err)
	}
	release()
	release()
	if l.Active() {
		t.Fatal("Active after the run ended")
	}

	// A path monitor never ends, so it does not hold the lock.
	if _, err = l.hold(pathMonitorJobKind); err != nil || l.Active() {
		t.Fatalf("path-monitor: %v, active %v", err, l.Active())
	}

	// While an update holds the lock, no run starts.
	verb, err := update.NewRunGuard(dir).Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer verb()
	if _, err = l.hold(iperfJobKind); !errors.Is(err, update.ErrRunLockHeld) {
		t.Fatalf("an iperf run started under an update: %v", err)
	}
	if l.Active() {
		t.Fatal("a refused run counts as active")
	}
}

// A run the job runner refuses because an update holds the lock is a 409
// naming the update.
func TestJobRefusedDuringAnUpdate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv, runner := newJobsTestServer(t, jobs.Config{Hold: newRunLock(dir).hold})
	srv.registerJobKinds()
	verb, err := update.NewRunGuard(dir).Acquire()
	if err != nil {
		t.Fatal(err)
	}
	defer verb()

	_, err = runner.Submit(speedtestJobKind, nil)
	if !errors.Is(err, update.ErrRunLockHeld) {
		t.Fatalf("Submit under an update: %v", err)
	}
	rec := httptest.NewRecorder()
	writeJobError(rec, httptest.NewRequest(http.MethodPost, jobsPath, nil), err)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409 (%s)", rec.Code, rec.Body.String())
	}
}

// Every job kind the daemon registers is classified for the run lock, so a new
// kind cannot quietly run unprotected.
func TestEveryJobKindIsClassifiedForTheRunLock(t *testing.T) {
	t.Parallel()

	srv, runner := newJobsTestServer(t, jobs.Config{})
	srv.registerJobKinds()
	kinds := runner.Kinds()
	if len(kinds) == 0 {
		t.Fatal("no job kinds registered")
	}
	for _, kind := range kinds {
		if runKind(kind) == runUnclassified {
			t.Errorf("job kind %q is not classified in runKind", kind)
		}
	}
}

func TestUpdateDir(t *testing.T) {
	t.Parallel()

	work := t.TempDir()
	elsewhere := filepath.Join(t.TempDir(), "seed")
	for _, tc := range []struct{ dbPath, want string }{
		{"", filepath.Join(work, "data")},
		{filepath.FromSlash("data/seed.db"), filepath.Join(work, "data")},
		{filepath.Join(elsewhere, "seed.db"), elsewhere},
	} {
		if got := UpdateDir(tc.dbPath, work); got != tc.want {
			t.Errorf("UpdateDir(%q) = %q, want %q", tc.dbPath, got, tc.want)
		}
	}
}

// The daemon creates the lock file itself, so the root updater never owns it.
func TestRunLockClaimCreatesTheFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	newRunLock(dir).claim()
	if _, err := os.Stat(filepath.Join(dir, update.RunLockName)); err != nil {
		t.Fatalf("claim left no lock file: %v", err)
	}
}

// Installing replaces Seed's binary, a host action: a session alone is not
// enough without a fresh password step-up (ADR-0036).
func TestUpdateInstallNeedsAStepUp(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeCheck})
	updateCall(t, s, http.MethodPost, "/check", "admin", "")

	rec := httptest.NewRecorder()
	s.routes.Handler().ServeHTTP(rec,
		fromNewPeer(authedRequest(t, s, http.MethodPost, updatePath+"/install", "admin", "")))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("install without a step-up: %d, want 403 (%s)", rec.Code, rec.Body.String())
	}
	if _, pending, err := update.PendingRequest(s.updates.dir); err != nil || pending {
		t.Fatalf("a refused install left a request (%v)", err)
	}
}

// keepRollbackPoint writes the daemon's copy of a rollback point the way the
// update verb does, so the routes see what an in-place update leaves.
func keepRollbackPoint(t *testing.T, dir string) {
	t.Helper()
	point, err := json.Marshal(update.RollbackPoint{Version: "0.299.0", ReplacedBy: "0.300.0", At: time.Now().UTC()})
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

// With no rollback point kept there is nothing to offer or to request, in any
// update mode.
func TestUpdateRollbackWithoutAPoint(t *testing.T) {
	t.Parallel()

	for _, mode := range allUpdateModes() {
		t.Run(string(mode), func(t *testing.T) {
			t.Parallel()

			s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: mode})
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
				before.Rollback.Version != "0.299.0" || before.Rollback.ReplacedBy != "0.300.0" {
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

func changelogCall(t *testing.T, s *Server, user string) (*httptest.ResponseRecorder, UpdateChangelogResponse) {
	t.Helper()
	rec := httptest.NewRecorder()
	s.routes.Handler().
		ServeHTTP(rec, fromNewPeer(authedRequest(t, s, http.MethodGet, updatePath+"/changelog", user, "")))
	var resp UpdateChangelogResponse
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
	}
	return rec, resp
}

// The notes are public release text, so like the rest of the update state the
// changelog is open to every signed-in role and closed to everyone else.
func TestUpdateChangelogGates(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeCheck})
	updateCall(t, s, http.MethodPost, "/check", "admin", "")

	for _, user := range []string{"viewer1", "operator1", "admin"} {
		if rec, _ := changelogCall(t, s, user); rec.Code != http.StatusOK {
			t.Errorf("changelog by %s: %d, want 200 (%s)", user, rec.Code, rec.Body.String())
		}
	}
	unauthenticated := httptest.NewRecorder()
	s.routes.Handler().ServeHTTP(unauthenticated,
		fromNewPeer(httptest.NewRequest(http.MethodGet, updatePath+"/changelog", nil)))
	if unauthenticated.Code != http.StatusUnauthorized {
		t.Errorf("changelog unauthenticated: %d, want 401", unauthenticated.Code)
	}
}

// An update.json from before update modes cannot be read; the refusal names
// the command that replaces it rather than a bare internal error.
func TestUpdateLegacySettingsFileNamesTheFix(t *testing.T) {
	t.Parallel()

	s := newUpdateTestServer(t, newReleaseMirror(t, "v0.301.0", false), update.Settings{Mode: update.ModeCheck})
	legacy := `{"check":true,"automatic":false,"source":"github"}`
	if err := os.WriteFile(filepath.Join(s.updates.dir, update.SettingsName), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.routes.Handler().ServeHTTP(rec, fromNewPeer(authedRequest(t, s, http.MethodGet, updatePath, "viewer1", "")))
	var body apierr.Body
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if rec.Code != http.StatusInternalServerError || !strings.Contains(body.Hint, ifapproval.ReplaceUpdateSettings()) {
		t.Fatalf("GET /update with a legacy update.json = %d %+v, want 500 naming %q",
			rec.Code, body, ifapproval.ReplaceUpdateSettings())
	}
}

// The changelog is refused while updates are off or nothing newer was found,
// and neither case makes a request.
func TestUpdateChangelogRefused(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		latest   string
		mode     update.Mode
		checkNow bool
	}{
		{name: "updates off", latest: "v0.301.0", mode: update.ModeOff},
		{name: "nothing checked yet", latest: "v0.301.0", mode: update.ModeCheck},
		{name: "already current", latest: "v0.300.0", mode: update.ModeCheck, checkNow: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			mirror := newReleaseMirror(t, tc.latest, false)
			s := newUpdateTestServer(t, mirror, update.Settings{Mode: tc.mode})
			if tc.checkNow {
				updateCall(t, s, http.MethodPost, "/check", "admin", "")
			}
			checks := mirror.requests.Load()
			if rec, _ := changelogCall(t, s, "viewer1"); rec.Code != http.StatusConflict {
				t.Fatalf("changelog: %d, want 409 (%s)", rec.Code, rec.Body.String())
			}
			if n := mirror.requests.Load(); n != checks {
				t.Fatalf("the refused changelog made %d release request(s)", n-checks)
			}
		})
	}
}

// A source that publishes no notes, like a mirror, answers 200 with an empty
// list rather than null, and makes no request of its own.
func TestUpdateChangelogWithoutNotes(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeCheck})
	updateCall(t, s, http.MethodPost, "/check", "admin", "")
	checks := mirror.requests.Load()

	rec, resp := changelogCall(t, s, "admin")
	if rec.Code != http.StatusOK || resp.Target == "" || resp.Releases == nil || len(resp.Releases) != 0 {
		t.Fatalf("changelog: %d %+v (%s), want a target and an empty, non-null release list",
			rec.Code, resp, rec.Body.String())
	}
	if n := mirror.requests.Load(); n != checks {
		t.Fatalf("the changelog made %d release request(s)", n-checks)
	}
}

func TestUpdateChangelogIsCachedPerTarget(t *testing.T) {
	t.Parallel()

	mirror := newReleaseMirror(t, "v0.301.0", false)
	s := newUpdateTestServer(t, mirror, update.Settings{Mode: update.ModeCheck})
	updateCall(t, s, http.MethodPost, "/check", "admin", "")
	_, first := changelogCall(t, s, "admin")
	if first.Target == "" {
		t.Fatal("the first changelog has no target")
	}

	// A second call answers from the cache: the marker only the cache holds
	// comes back, whatever the source would say now.
	s.updates.changelog.NotesURL = "https://example.test/cached"
	rec, second := changelogCall(t, s, "admin")
	if rec.Code != http.StatusOK || second.NotesURL != "https://example.test/cached" {
		t.Fatalf("second changelog: %d %+v, want the cached answer", rec.Code, second)
	}

	// A cache held for another target is replaced.
	s.updates.changelog = &UpdateChangelogResponse{Target: "0.250.0", NotesURL: "https://example.test/stale"}
	_, third := changelogCall(t, s, "admin")
	if third.Target != first.Target || third.NotesURL == "https://example.test/stale" {
		t.Fatalf("changelog after a new target = %+v, want target %q", third, first.Target)
	}
}

// The updater refuses a release without the provenance under the name roots
// gives, so the release workflow must upload it under that one.
func TestReleaseWorkflowNamesTheProvenance(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	want := UpdateProduct().Policy().ProvenanceAsset
	names := regexp.MustCompile(`[\w-]+\.intoto\.jsonl`).FindAllString(string(raw), -1)
	if len(names) == 0 {
		t.Error("release.yml uploads no provenance")
	}
	for _, name := range names {
		if name != want {
			t.Errorf("release.yml has the provenance as %s, and the updater looks for %s", name, want)
		}
	}
}
