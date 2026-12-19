package api

// In-place update endpoints (S-U1, ADR-0037, roots pkg/update):
//
//   GET  /api/v1/update           the opt-in, the last check, the last attempt
//   PUT  /api/v1/update/settings  turn checking and automatic install on or off
//   POST /api/v1/update/check     look for a newer release now
//   POST /api/v1/update/install   ask the root-owned trigger to install it
//
// Any signed-in user may read; changing anything is admin only. The daemon
// runs unprivileged and never installs: it writes the opt-in and the install
// request into the directory that holds its database, and the privileged
// `seed update` verb, started by a systemd path unit, a launchd WatchPaths job
// or the Windows scheduled task, does the rest. While checking is off the
// daemon makes no update request at all.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/paths"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

// UpdateProduct is Seed's update policy: the names its release assets,
// services and install paths use.
func UpdateProduct() update.Product {
	return update.Product{
		Name:           "seed",
		Repository:     "MustardSeedNetworks/seed",
		LaunchdLabel:   "com.seed",
		DarwinBinary:   "/usr/local/seed/seed",
		WindowsService: "SeedNetworkDiagnostics",
	}
}

// UpdateDir is the directory the update files and the run lock live in: the
// one that holds the database. The state copy an update takes before it
// installs is of this directory, so a database migration by the new version
// rolls back with it. dbPath is the configured database path, relative paths
// resolved against workDir.
func UpdateDir(dbPath, workDir string) string {
	if dbPath == "" {
		dbPath = filepath.FromSlash(paths.DefaultDatabaseFile)
	}
	if !filepath.IsAbs(dbPath) {
		dbPath = filepath.Join(workDir, dbPath)
	}
	return filepath.Dir(dbPath)
}

// UpdateSettings is the persisted opt-in. Automatic needs Check.
type UpdateSettings struct {
	Check     bool   `json:"check"`
	Automatic bool   `json:"automatic"`
	Source    string `json:"source"`
}

// UpdateAvailability is what the last check found.
type UpdateAvailability struct {
	CheckedAt time.Time `json:"checkedAt"`
	Running   string    `json:"running"`
	Latest    string    `json:"latest,omitempty"`
	Available bool      `json:"available"`
	// NotesURL is the release's notes page; empty for a mirror or directory.
	NotesURL string `json:"notesUrl,omitempty"`
	// Error is why the last check failed, when it did.
	Error string `json:"error,omitempty"`
}

// UpdateAttempt is the outcome of the last install the verb attempted.
type UpdateAttempt struct {
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"         jsonschema:"enum=installed,enum=up_to_date,enum=rolled_back,enum=failed,enum=run_active"`
	From    string    `json:"from"`
	To      string    `json:"to,omitempty"`
	Error   string    `json:"error,omitempty"`
}

// UpdateResponse is GET /api/v1/update and the answer to every update
// action. Availability is null until a check has run while checking is on;
// LastAttempt is null until the verb has attempted an install.
type UpdateResponse struct {
	Settings     UpdateSettings      `json:"settings"`
	Availability *UpdateAvailability `json:"availability" jsonschema:"nullable"`
	LastAttempt  *UpdateAttempt      `json:"lastAttempt"  jsonschema:"nullable"`
	// RequestPending is an Install press the trigger has not taken yet.
	RequestPending bool `json:"requestPending"`
	// RunActive is a run the update must not interrupt; an install waits.
	RunActive bool `json:"runActive"`
}

// UpdateSettingsRequest is the PUT body. Both answers are required.
type UpdateSettingsRequest struct {
	Check     *bool `json:"check"     validate:"required"`
	Automatic *bool `json:"automatic" validate:"required"`
}

// updater is the daemon's half of the in-place update.
type updater struct {
	dir     string
	checker *update.Checker
	runs    *runLock
	// mu orders the read-modify-write of the settings file.
	mu sync.Mutex
}

// initUpdate builds the checker and the run lock over the database's
// directory. It runs before the job runner is built, which holds the lock.
func (s *Server) initUpdate(cfg *config.Config) error {
	workDir, err := filepath.Abs(".")
	if err != nil {
		workDir = "."
	}
	dir := UpdateDir(cfg.Database.Path, workDir)
	checker, err := update.NewChecker(UpdateProduct(), dir, version.GetVersion(), s.setupComplete)
	if err != nil {
		return fmt.Errorf("update checker: %w", err)
	}
	checker.Log = logging.GetLogger()
	s.updates = &updater{dir: dir, checker: checker, runs: newRunLock(dir)}
	s.updates.runs.claim()
	if s.background != nil {
		s.background.UpdateChecker = checker
	}
	return nil
}

func (s *Server) updateRoutes() []route.Route {
	admin := roles.Admin
	return []route.Route{
		{Path: APIVersionPrefix + "/update", Handler: s.handleUpdate, Methods: []string{http.MethodGet}, Auth: true},
		{
			Path:    APIVersionPrefix + "/update/settings",
			Handler: s.handleUpdateSettings,
			Methods: []string{http.MethodPut},
			Scope:   admin,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/update/check",
			Handler: s.handleUpdateCheck,
			Methods: []string{http.MethodPost},
			Scope:   admin,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
		{
			Path:    APIVersionPrefix + "/update/install",
			Handler: s.requireStepUp(s.handleUpdateInstall),
			Methods: []string{http.MethodPost},
			Scope:   admin,
			Limiter: limitEndpoint,
			Auth:    true,
			CSRF:    true,
		},
	}
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	s.writeUpdateState(w, r, http.StatusOK)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var req UpdateSettingsRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeConfig) || !validateStruct(w, r, &req, i18n.FromRequest(r)) {
		return
	}
	if *req.Automatic && !*req.Check {
		writeErr(w, r, apierr.New(apierr.InvalidInput,
			"Installing updates automatically needs checking for updates on.",
			"Turn on checking for updates, or leave automatic install off.").WithField("automatic"))
		return
	}
	u := s.updates
	u.mu.Lock()
	defer u.mu.Unlock()
	settings, err := update.LoadSettings(u.dir)
	if err != nil {
		writeErr(w, r, updateFileError(err, "read"))
		return
	}
	previous := settings
	settings.Check, settings.Automatic = *req.Check, *req.Automatic
	if err = update.SaveSettings(u.dir, settings); err != nil {
		writeErr(w, r, updateFileError(err, "save"))
		return
	}
	logging.FromContext(r.Context()).InfoContext(r.Context(), "update settings changed",
		"event", "update.settings_changed",
		"mode", updateMode(settings), "previous_mode", updateMode(previous),
		"source", logsafe.String(settings.SourceSpec()), "user", logsafe.String(usernameFromContext(r)))
	s.writeUpdateState(w, r, http.StatusOK)
}

// updateMode names the opt-in as one of three fixed words, so the log records
// the whole setting without echoing request values.
func updateMode(s update.Settings) string {
	switch {
	case s.Automatic:
		return "automatic"
	case s.Check:
		return "check"
	default:
		return "off"
	}
}

// handleUpdateCheck looks for a newer release now. A source that cannot be
// reached is not a failed request: the answer carries the reason in
// availability.error, as the scheduled check does.
func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if !s.requireUpdateChecking(w, r) {
		return
	}
	_, err := s.updates.checker.Check(r.Context())
	if errors.Is(err, update.ErrCheckOff) {
		writeErr(w, r, errUpdateCheckingOff())
		return
	}
	s.writeUpdateState(w, r, http.StatusOK)
}

// handleUpdateInstall writes the install request the root-owned trigger takes.
// It names no version: the verb installs the newest release that verifies,
// and only one newer than the running version.
func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if !s.requireUpdateChecking(w, r) {
		return
	}
	if avail, ok := s.updates.checker.Last(); !ok || !avail.Available {
		writeErr(w, r, apierr.New(apierr.Conflict,
			"No newer release has been found to install.",
			"Check for updates first; Install is offered once a newer release is found."))
		return
	}
	user := usernameFromContext(r)
	if err := update.SaveRequest(s.updates.dir, update.Request{RequestedAt: time.Now().UTC(), By: user}); err != nil {
		writeErr(w, r, updateFileError(err, "save"))
		return
	}
	logging.FromContext(r.Context()).InfoContext(r.Context(), "update install requested",
		"event", "update.requested", "user", logsafe.String(user))
	s.writeUpdateState(w, r, http.StatusAccepted)
}

// requireUpdateChecking replies 409 unless the operator has turned checking
// on, so neither action can make Seed call out against the opt-in.
func (s *Server) requireUpdateChecking(w http.ResponseWriter, r *http.Request) bool {
	settings, err := update.LoadSettings(s.updates.dir)
	if err != nil {
		writeErr(w, r, updateFileError(err, "read"))
		return false
	}
	if !settings.Check {
		writeErr(w, r, errUpdateCheckingOff())
		return false
	}
	return true
}

func (s *Server) writeUpdateState(w http.ResponseWriter, r *http.Request, status int) {
	resp, err := s.updateState()
	if err != nil {
		writeErr(w, r, err)
		return
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), status, resp)
}

func (s *Server) updateState() (UpdateResponse, error) {
	u := s.updates
	settings, err := update.LoadSettings(u.dir)
	if err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	resp := UpdateResponse{
		Settings:  UpdateSettings{Check: settings.Check, Automatic: settings.Automatic, Source: settings.SourceSpec()},
		RunActive: u.runs.Active(),
	}
	// A check from before checking was turned off is not shown: the notice
	// follows the opt-in, not the last round.
	if avail, ok := u.checker.Last(); ok && settings.Check {
		resp.Availability = &UpdateAvailability{
			CheckedAt: avail.CheckedAt,
			Running:   avail.Running,
			Latest:    avail.Latest,
			Available: avail.Available,
			NotesURL:  avail.NotesURL,
			Error:     avail.Error,
		}
	}
	st, found, err := update.LoadStatus(u.dir)
	if err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	if found {
		resp.LastAttempt = &UpdateAttempt{
			At: st.At, Outcome: string(st.Outcome), From: st.From, To: st.To, Error: st.Error,
		}
	}
	if _, resp.RequestPending, err = update.PendingRequest(u.dir); err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	return resp, nil
}

func errUpdateCheckingOff() *apierr.Error {
	return apierr.New(apierr.Conflict,
		"Checking for updates is off.",
		"Turn on checking for updates in Settings first. While it is off Seed makes no update request.")
}

// updateFileError is an update file in the data directory that could not be
// read or written.
func updateFileError(err error, verb string) *apierr.Error {
	return apierr.Wrap(err, apierr.Internal,
		"Seed could not "+verb+" its update settings.",
		"The service log names the file and the cause. Deleting a damaged update.json restores the default: "+
			"checking and automatic install off.")
}

// runLock is the daemon's hold on the update run lock. The job runner takes it
// for every job of a kind runKind says holds it and releases it when the job
// ends, so
// the update verb never installs under one and none starts while an update
// holds the lock. Active is the daemon's own count: RunGuard does not say
// whether it is held.
type runLock struct {
	guard *update.RunGuard

	mu     sync.Mutex
	active int
}

func newRunLock(dir string) *runLock {
	return &runLock{guard: update.NewRunGuard(dir)}
}

// claim creates the lock file as the service account. Roots opens it
// with O_CREATE and mode 0600, so a file the root updater created first would
// be root's, and every later hold here would fail open. The database already
// sits in this directory, so the daemon gets there first on every install.
func (l *runLock) claim() {
	release, err := l.guard.Acquire()
	switch {
	case err == nil:
		release()
	case !errors.Is(err, update.ErrRunLockHeld):
		logging.GetLogger().Warn("update run lock unavailable",
			"event", "update.run_lock_unavailable", "error", err)
	}
}

// hold is the job runner's Config.Hold.
func (l *runLock) hold(kind string) (func(), error) {
	if runKind(kind) != runHolds {
		return func() {}, nil
	}
	release, err := l.guard.Acquire()
	if errors.Is(err, update.ErrRunLockHeld) {
		return nil, err
	}
	if err != nil {
		// The lock file cannot be opened, so no update can be told apart
		// from this run either way. Refusing every measurement over it would
		// cost more than the run it protects.
		logging.GetLogger().Warn("run lock unavailable; the run is not protected from an update",
			"event", "update.run_lock_unavailable", "kind", kind, "error", err)
		return func() {}, nil
	}
	l.mu.Lock()
	l.active++
	l.mu.Unlock()
	return sync.OnceFunc(func() {
		l.mu.Lock()
		l.active--
		l.mu.Unlock()
		release()
	}), nil
}

// Active reports whether a run holds the lock.
func (l *runLock) Active() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active > 0
}

// runClass is how a job kind stands with the run lock.
type runClass int

const (
	// runUnclassified is a kind runKind does not name, which a test refuses.
	runUnclassified runClass = iota
	// runHolds is a run an update must not interrupt.
	runHolds
	// runFree is a job that may be interrupted.
	runFree
)

// runKind classifies a job kind for the run lock (ADR-0037). runHolds is
// for the kinds an update must not interrupt: every one-shot measurement,
// capture and scan, whose result a binary swap halfway through would cut short
// or mix across two builds, and the jobs that change a device, which must not
// stop between steps. path-monitor runs until it is cancelled, so holding the
// lock would block every update while one is open; an update ends it as a
// restart does. A configuration backup, a push plan and a WMI inventory only
// read, fail cleanly and are run again.
func runKind(kind string) runClass {
	switch kind {
	case speedtestJobKind, iperfJobKind,
		qosSendJobKind, qosListenJobKind, qosSingleHostJobKind,
		multicastListenJobKind, multicastObserveJobKind,
		packetCaptureJobKind, autotestJobKind,
		pathMTUJobKind, multiPathJobKind,
		engineScanJobKind, deviceScanJobKind, vulnScanJobKind,
		wifiDiscoveryScanJobKind, bluetoothScanJobKind,
		deviceConfigPushApplyJobKind, deviceImageStageJobKind, deviceImageReloadJobKind:
		return runHolds
	case pathMonitorJobKind, deviceConfigJobKind, deviceConfigPushPlanJobKind, wmiJobKind:
		return runFree
	default:
		return runUnclassified
	}
}

// startUpdateCheck is the supervised worker that runs the checker.
func startUpdateCheck(c *update.Checker) func(context.Context) error {
	return func(ctx context.Context) error {
		c.Run(ctx)
		return nil
	}
}
