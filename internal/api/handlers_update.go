package api

// In-place update endpoints (S-U1, ADR-0037, roots pkg/update):
//
//   GET  /api/v1/update           the mode, the last check, the last attempt
//   PUT  /api/v1/update/settings  choose off, check or automatic, and the source
//   POST /api/v1/update/check     look for a newer release now
//   GET  /api/v1/update/changelog the release notes up to the newer release
//   GET  /api/v1/update/undone/log what an undone release logged last
//   POST /api/v1/update/install   ask the root-owned trigger to install it
//   POST /api/v1/update/rollback  ask it to restore the release it replaced
//
// Any signed-in user may read, except that log and why an update or a check failed:
// those are for who may install, as is changing anything. The daemon
// runs unprivileged and never installs: it writes the mode and the install
// request into the directory that holds its database, and the privileged
// `seed update` verb, started by a systemd path unit, a launchd WatchPaths job
// or the Windows scheduled task, does the rest. While the mode is off the
// daemon makes no update request at all.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"
	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/update"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/identity/roles"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/license"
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
		WindowsService: paths.WindowsServiceName,
		WindowsTask:    WindowsUpdateTask,
		// upgrade-code and install-dir-name in release.yml.
		WindowsPackage: update.WindowsPackage{
			UpgradeCode: "30FD0766-C044-453A-8E22-0E96F336FEDE",
			InstallDir:  "Seed",
		},
		// The license lies beside the database only where the settings put the
		// database there. An older copy would lose a key entered since, or not
		// know that the trial was used.
		KeepOnRollback: []string{license.Policy().LicenseFileName},
	}
}

// WindowsUpdateTask is the scheduled task the MSI registers to run
// `seed update --scheduled` as SYSTEM (update-task-name in release.yml).
const WindowsUpdateTask = "Seed Update"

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

// UpdateSettings is the persisted update choice. Who may not install gets "own" for
// a Source other than "github".
type UpdateSettings struct {
	Mode   string `json:"mode"   jsonschema:"enum=off,enum=check,enum=automatic"`
	Source string `json:"source"`
}

// UpdateAvailability is what the last check found.
type UpdateAvailability struct {
	CheckedAt time.Time `json:"checkedAt"`
	Running   string    `json:"running"`
	Latest    string    `json:"latest,omitempty"`
	Available bool      `json:"available"`
	// NotesURL is the release's notes page; empty for a mirror or directory.
	NotesURL string `json:"notesUrl,omitempty"`
	// Failed is a last check that failed. Error is why, for who may install.
	Failed bool   `json:"failed"`
	Error  string `json:"error,omitempty"`
}

// UpdateAttempt is the outcome of the last install the verb attempted.
type UpdateAttempt struct {
	At      time.Time `json:"at"`
	Outcome string    `json:"outcome"      jsonschema:"enum=installed,enum=up_to_date,enum=rolled_back,enum=failed,enum=run_active,enum=reverted,enum=rollback_refused,enum=held,enum=unsettled"`
	From    string    `json:"from"`
	To      string    `json:"to,omitempty"`
	// Error and Process are for who may install.
	Error string `json:"error,omitempty"`
	// Cause is why an install failed, when it did.
	Cause string `json:"cause,omitempty" jsonschema:"enum=start_limit,enum=start_silent,enum=cut_short,enum=no_room,enum=in_use,enum=failed"`
	// Process is the other running copy of Seed that had the data, for in_use when known.
	Process int `json:"process,omitempty"`
	// CutShort is an attempt that started and never ended. The next run of
	// `seed update` finishes it.
	CutShort bool `json:"cutShort"`
	// DetailsHidden is an attempt with an error or a process this reader does not get.
	DetailsHidden bool `json:"detailsHidden,omitempty"`
}

// UpdateResponse is GET /api/v1/update and the answer to every update
// action. Availability is null until a check has run while checking is on;
// LastAttempt is null until the verb has attempted an install.
type UpdateResponse struct {
	Settings     UpdateSettings      `json:"settings"`
	Availability *UpdateAvailability `json:"availability" jsonschema:"nullable"`
	LastAttempt  *UpdateAttempt      `json:"lastAttempt"  jsonschema:"nullable"`
	// Undone is null when no newer release was undone.
	Undone *UndoneUpdate `json:"undone" jsonschema:"nullable"`
	// RequestPending is an Install press the trigger has not taken yet.
	RequestPending bool `json:"requestPending"`
	// RunActive is a run the update must not interrupt; an install waits.
	RunActive bool `json:"runActive"`
	// Rollback is the update a Roll back restores from; null when there is
	// none, which is always so on Windows.
	Rollback *UpdateRollback `json:"rollback" jsonschema:"nullable"`
	// Updater is why an install or a rollback would not start now, or did not
	// start the last time; null while the updater is ready.
	Updater *UpdaterDown `json:"updater" jsonschema:"nullable"`
}

// UpdaterDown is why what runs the updater on this host takes no request, and
// what helps. Name is the systemd unit, launchd job or scheduled task. Fix is the
// command that switches it on or starts it again, empty where only the package
// helps; Log shows why it failed. Both run in Shell.
type UpdaterDown struct {
	State string `json:"state"           jsonschema:"enum=missing,enum=off,enum=failed"`
	Name  string `json:"name"`
	Fix   string `json:"fix,omitempty"`
	Log   string `json:"log,omitempty"`
	Shell string `json:"shell,omitempty" jsonschema:"enum=posix,enum=powershell-admin"`
}

// UndoneUpdate is a newer release whose update failed and was undone. Held is
// whether automatic runs leave it alone now; without Until they do so until a
// newer release is out, or for no_room until Room bytes are free. While updates are
// off nothing is held.
type UndoneUpdate struct {
	Version string     `json:"version"`
	At      time.Time  `json:"at"`
	Cause   string     `json:"cause"           jsonschema:"enum=start_limit,enum=start_silent,enum=cut_short,enum=no_room,enum=failed"`
	Held    bool       `json:"held"`
	Until   *time.Time `json:"until,omitempty"`
	Room    uint64     `json:"room,omitempty"`
}

// UpdateUndoneLogResponse is GET /api/v1/update/undone/log: the last lines the
// undone release wrote to its log, oldest first, as plain text and never markup.
// It is empty when none were kept, which is always so on Windows.
type UpdateUndoneLogResponse struct {
	Lines []string `json:"lines"`
}

// UpdateRollback is the release a Roll back restores, and when the update it
// undoes ran: everything saved since then is discarded.
type UpdateRollback struct {
	Version    string    `json:"version"`
	ReplacedBy string    `json:"replacedBy"`
	At         time.Time `json:"at"`
}

// UpdateSettingsRequest is the PUT body.
type UpdateSettingsRequest struct {
	Mode string `json:"mode" validate:"required,oneof=off check automatic"`
}

// UpdateRollbackRequest names the version the administrator was shown.
type UpdateRollbackRequest struct {
	Version string `json:"version" validate:"required"`
}

// UpdateChangelogResponse is GET /api/v1/update/changelog: the notes of every
// release from the running one up to Target, newest first. Releases is empty
// when the source publishes none; NotesURL then links them, when there is one.
// A body is the source's unsigned text, never markup.
type UpdateChangelogResponse struct {
	Target   string               `json:"target"`
	Releases []UpdateReleaseNotes `json:"releases"`
	NotesURL string               `json:"notesUrl,omitempty"`
}

// UpdateReleaseNotes is one release's notes; Truncated is a body cut short.
type UpdateReleaseNotes struct {
	Tag         string    `json:"tag"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"publishedAt,omitzero"`
	Truncated   bool      `json:"truncated,omitempty"`
}

// updateStarter has the host's updater take the request in the data directory. Both
// methods fail with a [*update.StarterError] if it would not, or did not.
// *[update.Starter] is the daemon's.
type updateStarter interface {
	Check(ctx context.Context) error
	Start(ctx context.Context) error
}

// updater is the daemon's half of the in-place update.
type updater struct {
	dir     string
	running string
	checker *update.Checker
	runs    *runLock
	starter updateStarter
	// mu orders the read-modify-write of the settings file.
	mu sync.Mutex
	// requestMu orders writes of the request file: raising a request again must
	// not replace one an administrator makes meanwhile.
	requestMu sync.Mutex
	// startFailure is why the updater did not start on the last request, and
	// startFailed when. requestMu guards both.
	startFailure *update.StarterError
	startFailed  time.Time

	// changelog caches the notes up to one target: the GitHub API allows an
	// address 60 unauthenticated requests an hour, and the notes of a
	// published release do not change.
	changelogMu sync.Mutex
	changelog   *UpdateChangelogResponse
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
	s.updates = &updater{
		dir: dir, running: version.GetVersion(), checker: checker, runs: newRunLock(dir),
		starter: update.NewStarter(UpdateProduct(), logging.GetLogger()),
	}
	s.updates.runs.claim()
	s.updates.runs.onIdle(s.updates.reraiseRequest)
	if s.background != nil {
		s.background.UpdateChecker = checker
	}
	return nil
}

// updateInstallRole may install a release, and reads why an update failed.
const updateInstallRole = roles.Admin

func (s *Server) updateRoutes() []route.Route {
	admin := updateInstallRole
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
			Path:    APIVersionPrefix + "/update/changelog",
			Handler: s.handleUpdateChangelog,
			Methods: []string{http.MethodGet},
			Limiter: limitEndpoint,
			Auth:    true,
		},
		{
			Path:    APIVersionPrefix + "/update/undone/log",
			Handler: s.handleUpdateUndoneLog,
			Methods: []string{http.MethodGet},
			Auth:    true,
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
		{
			Path:    APIVersionPrefix + "/update/rollback",
			Handler: s.requireStepUp(s.handleUpdateRollback),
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
	u := s.updates
	u.mu.Lock()
	defer u.mu.Unlock()
	settings, err := update.LoadSettings(u.dir)
	if err != nil {
		writeErr(w, r, updateFileError(err, "read"))
		return
	}
	previous := settings.Mode
	before := UpdateSettings{Mode: string(previous), Source: settings.ShownSource()}
	settings.Mode = update.Mode(req.Mode)
	if err = update.SaveSettings(u.dir, settings); err != nil {
		writeErr(w, r, updateFileError(err, "save"))
		return
	}
	logging.FromContext(r.Context()).InfoContext(r.Context(), "update settings changed",
		"event", "update.settings_changed",
		"mode", string(settings.Mode), "previous_mode", string(previous),
		"source", logsafe.String(settings.ShownSource()), "user", logsafe.String(usernameFromContext(r)))
	recordSettingsAudit(s, r, auditUpdateSettingsChanged, "update",
		before, UpdateSettings{Mode: string(settings.Mode), Source: settings.ShownSource()})
	s.writeUpdateState(w, r, http.StatusOK)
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
	s.saveUpdateRequest(w, r, update.Request{Action: update.ActionInstall})
}

// handleUpdateRollback writes the rollback request the trigger takes. It makes
// no network request, so it does not need the update mode to call out: an
// install that turned updates off can still undo its last update. It never waits
// for a run, which would discard what the run saved.
func (s *Server) handleUpdateRollback(w http.ResponseWriter, r *http.Request) {
	var req UpdateRollbackRequest
	if !decodeJSONStrict(w, r, &req, MaxBodySizeConfig) || !validateStruct(w, r, &req, i18n.FromRequest(r)) {
		return
	}
	point, found, err := update.LoadRollbackPoint(s.updates.dir, version.GetVersion())
	switch {
	case err != nil:
		writeErr(w, r, updateFileError(err, "read"))
	case !found:
		writeErr(w, r, apierr.New(apierr.Conflict,
			"There is no update to roll back.",
			"Seed keeps the release it replaced only after an in-place update."))
	case point.Version != req.Version:
		writeErr(w, r, apierr.New(apierr.Conflict,
			"Another update has run since this page was loaded.",
			"Reload the page to see which version Seed can return to now."))
	case s.updates.runs.Active():
		writeErr(w, r, apierr.New(apierr.Conflict,
			"A test, capture or scan is running.",
			"Wait until it ends, or cancel it, then roll back."))
	default:
		s.saveUpdateRequest(w, r, update.Request{Action: update.ActionRollback, Version: point.Version})
	}
}

// saveUpdateRequest leaves req for the updater and starts it.
func (s *Server) saveUpdateRequest(w http.ResponseWriter, r *http.Request, req update.Request) {
	req.By = usernameFromContext(r)
	if err := s.updates.request(r.Context(), req); err != nil {
		writeErr(w, r, err)
		return
	}
	logging.FromContext(r.Context()).InfoContext(r.Context(), "update requested", "event", "update.requested",
		"action", string(req.Action), "version", req.Version, "user", logsafe.String(req.By))
	s.writeUpdateState(w, r, http.StatusAccepted)
}

// request leaves req for the updater, unless one waits already (it would be lost)
// or nothing would take it, and starts the updater on it. If that fails it
// withdraws the request: the updater's daily run would take one left behind, and a
// rollback then discards everything saved since.
func (u *updater) request(ctx context.Context, req update.Request) error {
	u.requestMu.Lock()
	defer u.requestMu.Unlock()
	switch _, waiting, err := update.PendingRequest(u.dir); {
	case err != nil:
		return updateFileError(err, "read")
	case waiting:
		return apierr.New(apierr.Conflict,
			"An update or roll back is already waiting.",
			"Settings shows how it went once it has run. Then ask again.")
	}
	// A browser that goes away must not stop the start halfway.
	ctx = context.WithoutCancel(ctx)
	log := logging.FromContext(ctx).With("user", logsafe.String(req.By), "action", string(req.Action))
	u.startFailure = nil
	if err := u.starter.Check(ctx); err != nil {
		return updaterDown(ctx, log, err)
	}
	req.Trigger, req.RequestedAt = update.TriggerRequest, time.Now().UTC()
	if err := update.SaveRequest(u.dir, req); err != nil {
		return updateFileError(err, "save")
	}
	err := u.starter.Start(ctx)
	if err == nil {
		return nil
	}
	failed := time.Now()
	_, withdrawn, takeErr := update.TakeRequest(u.dir)
	switch {
	case takeErr != nil:
		err = errors.Join(err, fmt.Errorf("withdraw the update request: %w", takeErr))
		log.ErrorContext(ctx, "the updater did not start", "event", "update.trigger_failed", "error", err)
		return apierr.Wrap(err, apierr.Internal,
			"The updater could not be started, and the request could not be withdrawn.",
			"The updater's daily run may still take it. The service log says why it could not be withdrawn.")
	case !withdrawn:
		log.WarnContext(ctx, "the start of the updater failed, but it has the request",
			"event", "update.start_unclear", "error", err)
		return nil
	}
	if down, ok := errors.AsType[*update.StarterError](err); ok {
		u.startFailure, u.startFailed = down, failed
	}
	return updaterDown(ctx, log, err)
}

// updaterDown words why the updater does not take a request. The page has its own
// texts for UpdateResponse.Updater; these are for who calls the API.
func updaterDown(ctx context.Context, log *slog.Logger, err error) error {
	log.ErrorContext(ctx, "the updater does not start", "event", "update.trigger_failed", "error", err)
	down, ok := errors.AsType[*update.StarterError](err)
	if !ok {
		return apierr.Wrap(err, apierr.Internal,
			"The updater could not be started. Nothing was changed.", "The service log says why.")
	}
	var message, hint string
	switch down.State {
	case update.StarterMissing:
		message = "The updater is missing on this computer (%s). Nothing was changed."
		hint = "Install the newest Seed package again on this computer."
	case update.StarterOff:
		message = "The updater is switched off on this computer (%s). Nothing was changed."
		hint = "To switch it on, run on this computer as administrator: " + down.Fix
	case update.StarterFailed:
		message = "The updater did not start on this computer (%s). Nothing was changed."
		hint = "To see why, run on this computer as administrator: " + down.Log + " Then start it again: " + down.Fix
	}
	return apierr.Wrap(err, apierr.Conflict, fmt.Sprintf(message, down.Name), hint)
}

// state is why the updater would not take a request now, or did not start on the
// last one and has made no attempt since. The host can be slow to answer, so it is
// asked without requestMu.
func (u *updater) state(ctx context.Context, last update.Status) *UpdaterDown {
	down, ok := errors.AsType[*update.StarterError](u.starter.Check(ctx))
	if !ok {
		down = u.failedStart(last)
	}
	if down == nil {
		return nil
	}
	return &UpdaterDown{
		State: string(down.State), Name: down.Name, Fix: down.Fix, Log: down.Log, Shell: string(down.Shell),
	}
}

func (u *updater) failedStart(last update.Status) *update.StarterError {
	u.requestMu.Lock()
	defer u.requestMu.Unlock()
	if last.At.After(u.startFailed) {
		return nil
	}
	return u.startFailure
}

// dropExpiredRollback ends a rollback that nothing on the host took. Only the
// daemon can say so then, and the page would call it requested for good.
func (u *updater) dropExpiredRollback() error {
	u.requestMu.Lock()
	defer u.requestMu.Unlock()
	err := update.DropExpiredRollback(u.dir, version.GetVersion())
	if errors.Is(err, update.ErrRollbackRefused) {
		logging.GetLogger().Warn("a roll back was not started in time, and does not wait",
			"event", "update.rollback_refused", "reason", err)
		return nil
	}
	return err
}

// reraisedBy names the daemon in the log of a request it raises again once the
// run that held the update back has ended.
const reraisedBy = "seed (after the run ended)"

// reraiseRequest raises an install that waited for a run once more, so the
// trigger that watches the file takes it now rather than at its daily run. A
// rollback that a run overtook is dropped, and Settings says so.
func (u *updater) reraiseRequest() {
	log := logging.GetLogger()
	u.requestMu.Lock()
	defer u.requestMu.Unlock()
	waiting, raised, err := update.RaiseRequest(u.dir, u.running)
	switch {
	case errors.Is(err, update.ErrRollbackRefused):
		log.Warn("a roll back was refused and does not wait", "event", "update.rollback_refused", "reason", err)
		return
	case err != nil:
		log.Warn("raise the waiting update request again", "event", "update.reraise_failed", "error", err)
		return
	case !raised:
		return
	}
	log.Info("the run ended; the waiting update request runs now",
		"event", "update.requested", "action", string(waiting.Action), "user", reraisedBy)
	ctx := context.Background()
	if err = u.starter.Check(ctx); err == nil {
		err = u.starter.Start(ctx)
	}
	if err != nil {
		u.withdrawWaiting(err)
	}
}

// withdrawWaiting takes back an install whose updater does not start: it would run
// by surprise once the updater is back. Nobody waits for an answer here, so
// Settings shows it as the last attempt. Callers hold requestMu.
func (u *updater) withdrawWaiting(cause error) {
	log := logging.GetLogger()
	_, withdrawn, err := update.TakeRequest(u.dir)
	if err == nil && !withdrawn {
		log.Warn("the start of the updater failed, but it has the request",
			"event", "update.start_unclear", "error", cause)
		return
	}
	// The cause can hold what the system printed, which is for the log.
	reason := "The updater does not start. The service log says why."
	if down, ok := errors.AsType[*update.StarterError](cause); ok {
		reason = fmt.Sprintf("The updater does not start: %s is %s.", down.Name, down.State)
	}
	message := "the updater did not start; the request is withdrawn"
	if err != nil {
		message = "the updater did not start, and the request could not be withdrawn"
		reason += " The request could not be withdrawn, so the updater's daily run may still take it."
	}
	log.Error(message, "event", "update.trigger_failed", "error", errors.Join(cause, err))
	if err = update.SaveStatus(u.dir, update.Status{
		At: time.Now().UTC(), Outcome: update.OutcomeFailed, From: version.GetVersion(), Error: reason,
	}); err != nil {
		log.Warn("save the failed update attempt", "event", "update.status_not_saved", "error", err)
	}
}

// handleUpdateChangelog answers the notes between the running release and the
// one the last check found, from the cache when it holds that target.
func (s *Server) handleUpdateChangelog(w http.ResponseWriter, r *http.Request) {
	if !s.requireUpdateChecking(w, r) {
		return
	}
	avail, ok := s.updates.checker.Last()
	if !ok || !avail.Available {
		writeErr(w, r, apierr.New(apierr.Conflict,
			"No newer release has been found.",
			"Check for updates first; its notes are shown once a newer release is found."))
		return
	}
	u := s.updates
	u.changelogMu.Lock()
	defer u.changelogMu.Unlock()
	if u.changelog == nil || u.changelog.Target != avail.Latest {
		notes, err := u.checker.Changelog(r.Context(), avail.Latest)
		switch {
		case errors.Is(err, update.ErrCheckOff):
			writeErr(w, r, errUpdateCheckingOff())
			return
		case errors.Is(err, release.ErrNoNotes):
		case err != nil:
			writeErr(w, r, apierr.New(apierr.Unreachable,
				"The release notes could not be fetched.",
				"Try again later, or read them on the release page.").WithCause(err))
			return
		}
		resp := &UpdateChangelogResponse{
			Target:   avail.Latest,
			NotesURL: avail.NotesURL,
			Releases: []UpdateReleaseNotes{},
		}
		for _, n := range notes {
			resp.Releases = append(resp.Releases, UpdateReleaseNotes{
				Tag: n.Tag, Body: n.Body, PublishedAt: n.PublishedAt, Truncated: n.Truncated,
			})
		}
		u.changelog = resp
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK, u.changelog)
}

// handleUpdateUndoneLog answers what the undone release logged last. No
// redaction is certain, so it asks for the role itself: the route's Scope would
// let every role read.
func (s *Server) handleUpdateUndoneLog(w http.ResponseWriter, r *http.Request) {
	if !s.requireRole(w, r, updateInstallRole) {
		return
	}
	lines, err := update.LoadUndoneLog(s.updates.dir, s.updates.running)
	if err != nil {
		writeErr(w, r, updateFileError(err, "read"))
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), http.StatusOK,
		UpdateUndoneLogResponse{Lines: emptyIfNil(lines)})
}

// requireUpdateChecking replies 409 while updates are off, so no action can
// make Seed call out against the operator's choice.
func (s *Server) requireUpdateChecking(w http.ResponseWriter, r *http.Request) bool {
	settings, err := update.LoadSettings(s.updates.dir)
	if err != nil {
		writeErr(w, r, updateFileError(err, "read"))
		return false
	}
	if !settings.CallsOut() {
		writeErr(w, r, errUpdateCheckingOff())
		return false
	}
	return true
}

func (s *Server) writeUpdateState(w http.ResponseWriter, r *http.Request, status int) {
	resp, err := s.updateState(r.Context())
	if err != nil {
		writeErr(w, r, err)
		return
	}
	if !s.mayInstallUpdates(r) {
		resp = resp.withoutDetails()
	}
	apierr.WriteJSON(w, r, logging.FromContext(r.Context()), status, resp)
}

// mayInstallUpdates applies the install route's rule to a read.
func (s *Server) mayInstallUpdates(r *http.Request) bool {
	role, ok := s.callerRole(r)
	return ok && roles.Rank(role) >= roles.Rank(updateInstallRole)
}

// ownSource stands for a source other than GitHub in the answer to who may not
// install.
const ownSource = "own"

// withoutDetails is the state for who may not install. It lists what stays, so a
// new field is left out too.
func (resp UpdateResponse) withoutDetails() UpdateResponse {
	short := UpdateResponse{
		Settings: UpdateSettings{Mode: resp.Settings.Mode, Source: resp.Settings.Source},
		Undone:   resp.Undone, RequestPending: resp.RequestPending, RunActive: resp.RunActive, Rollback: resp.Rollback,
	}
	if short.Settings.Source != update.DefaultSource {
		short.Settings.Source = ownSource
	}
	if a := resp.Availability; a != nil {
		short.Availability = &UpdateAvailability{
			CheckedAt: a.CheckedAt, Running: a.Running, Latest: a.Latest, Available: a.Available,
			NotesURL: a.NotesURL, Failed: a.Failed,
		}
	}
	if a := resp.LastAttempt; a != nil {
		short.LastAttempt = &UpdateAttempt{
			At: a.At, Outcome: a.Outcome, From: a.From, To: a.To, Cause: a.Cause, CutShort: a.CutShort,
			DetailsHidden: a.Error != "" || a.Process != 0,
		}
	}
	return short
}

func (s *Server) updateState(ctx context.Context) (UpdateResponse, error) {
	u := s.updates
	if err := u.dropExpiredRollback(); err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	settings, err := update.LoadSettings(u.dir)
	if err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	resp := UpdateResponse{
		Settings:  UpdateSettings{Mode: string(settings.Mode), Source: settings.ShownSource()},
		RunActive: u.runs.Active(),
	}
	// A check from before checking was turned off is not shown: the notice
	// follows the opt-in, not the last round.
	if avail, ok := u.checker.Last(); ok && settings.CallsOut() {
		resp.Availability = &UpdateAvailability{
			CheckedAt: avail.CheckedAt,
			Running:   avail.Running,
			Latest:    avail.Latest,
			Available: avail.Available,
			NotesURL:  avail.NotesURL,
			Failed:    avail.Error != "",
			Error:     avail.Error,
		}
	}
	st, found, err := update.LoadStatus(u.dir)
	if err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	resp.Updater = u.state(ctx, st)
	if found {
		resp.LastAttempt = &UpdateAttempt{
			At: st.At, Outcome: string(st.Outcome), From: st.From, To: st.To, Error: st.Error,
			Cause: string(st.Cause), Process: st.Process, CutShort: st.CutShort(time.Now()),
		}
	}
	if resp.Undone, err = u.undone(settings.CallsOut()); err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	if _, resp.RequestPending, err = update.PendingRequest(u.dir); err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	point, found, err := update.LoadRollbackPoint(u.dir, version.GetVersion())
	if err != nil {
		return UpdateResponse{}, updateFileError(err, "read")
	}
	if found {
		resp.Rollback = &UpdateRollback{Version: point.Version, ReplacedBy: point.ReplacedBy, At: point.At}
	}
	return resp, nil
}

func (u *updater) undone(updatesOn bool) (*UndoneUpdate, error) {
	undone, found, err := update.LoadUndoneUpdate(u.dir, u.running)
	if err != nil || !found {
		return nil, err
	}
	out := &UndoneUpdate{
		Version: undone.Version, At: undone.At, Cause: string(undone.Cause),
		Held: updatesOn && undone.Held(time.Now()), Room: undone.Room,
	}
	if updatesOn && !undone.Until.IsZero() {
		out.Until = &undone.Until
	}
	return out, nil
}

func errUpdateCheckingOff() *apierr.Error {
	return apierr.New(
		apierr.Conflict,
		"Updates are off.",
		"Choose Check or Automatic under Updates in Settings first. While updates are off Seed makes no update request.",
	)
}

// updateFileError is an update file in the data directory that could not be
// read or written.
func updateFileError(err error, verb string) *apierr.Error {
	return apierr.Wrap(err, apierr.Internal,
		"Seed could not "+verb+" its update settings.",
		"The service log names the file and the cause. To replace a damaged or outdated update.json, "+
			ifapproval.ReplaceUpdateSettings()+".")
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
	// idle runs after the last hold is released; nil while the daemon stops.
	idle func()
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

// onIdle sets what runs once the last run has ended and its lock is free. The
// daemon clears it when it stops: a run its shutdown ended must not start an
// update that would start the service again.
func (l *runLock) onIdle(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.idle = f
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
		release = func() {}
	}
	l.mu.Lock()
	l.active++
	l.mu.Unlock()
	return sync.OnceFunc(func() {
		l.mu.Lock()
		l.active--
		idle := l.idle
		if l.active > 0 {
			idle = nil
		}
		l.mu.Unlock()
		release()
		if idle != nil {
			idle()
		}
	}), nil
}

// Active reports whether a run holds the lock.
func (l *runLock) Active() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.active > 0
}

// whileIdle runs f if no run holds the lock, and no run starts until f is done.
func (l *runLock) whileIdle(f func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active == 0 {
		f()
	}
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
