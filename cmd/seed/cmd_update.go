// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/release"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const (
	updateModeFlag      = "mode"
	updateSourceFlag    = "source"
	updateScheduledFlag = "scheduled"
)

// errUpdateNotPrivileged is the verb run without root or an elevated token.
var errUpdateNotPrivileged = errors.New(
	"run this as root (an elevated Administrator prompt on Windows): " +
		"an update replaces the installed package and restarts the service")

func initUpdateCmd(state *cliState) {
	updateCmd := &cobra.Command{
		Use:   "update",
		Short: "Check for, configure and install Seed updates",
		Long: `Install the newest Seed release in place, or choose how Seed updates.

The update mode is one of:
  off        neither the service nor this command makes any update request,
             which is what an air-gapped install wants
  check      the service looks for a newer release and shows it in the web UI,
             where an administrator installs it (the default; first-run setup
             chooses check or off)
  automatic  the update timer also installs a newer release unattended

Every release is verified offline against its signature, checksum and build
provenance before anything is touched; no check can be skipped. The running
version's release is verified too, so a failed update rolls back without the
network: the database directory is copied first and restored with the previous
version if the new one does not report itself healthy within 60 seconds. Only a
newer version is ever installed, and never while a measurement, capture, scan
or device change is running.

Sources:
  github                  the GitHub releases of Seed (default)
  https://mirror/seed     a mirror laid out as <base>/vX.Y.Z/<asset>, naming
                          its newest tag in <base>/latest
  /srv/seed-releases      an air-gapped directory with the same layout

Run it as root (an elevated Administrator prompt on Windows).`,
		Example: `  # Install updates automatically
  sudo seed update --mode automatic

  # Check only: the web UI shows a newer release and an Install button
  sudo seed update --mode check

  # Install the newest release now, from the saved source
  sudo seed update

  # Update from an air-gapped directory, and keep it as the source
  sudo seed update --mode check --source /srv/seed-releases

  # What the update timer and the Install button's trigger run
  sudo seed update --scheduled`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return runUpdateCommand(cmd, state)
		},
	}
	flags := updateCmd.Flags()
	flags.String(updateModeFlag, "", `how Seed updates: "off", "check" or "automatic"`)
	flags.String(updateSourceFlag, "",
		`where releases come from: "github", an https:// mirror or an absolute directory; `+
			"saved with --mode, otherwise used for this install only")
	flags.Bool(updateScheduledFlag, false,
		"run as the update timer does: act only when an Install or Roll back request, or an automatic install, is due")
	addWorkDirFlag(updateCmd)
	state.rootCmd.AddCommand(updateCmd)
}

// updateRequest is the verb's flags, parsed and checked.
type updateRequest struct {
	mode      update.Mode
	source    string
	scheduled bool
}

func (r updateRequest) configures() bool { return r.mode != "" }

func parseUpdateFlags(cmd *cobra.Command) (updateRequest, error) {
	flags := cmd.Flags()
	var req updateRequest
	var err error
	if flags.Changed(updateModeFlag) {
		mode, modeErr := flags.GetString(updateModeFlag)
		if modeErr != nil {
			return req, modeErr
		}
		req.mode = update.Mode(mode)
		if err = (update.Settings{Mode: req.mode}).Validate(); err != nil {
			return req, fmt.Errorf("--%s: %w", updateModeFlag, err)
		}
	}
	if req.source, err = flags.GetString(updateSourceFlag); err != nil {
		return req, err
	}
	if req.scheduled, err = flags.GetBool(updateScheduledFlag); err != nil {
		return req, err
	}
	if req.scheduled && (req.configures() || flags.Changed(updateSourceFlag)) {
		return req, errors.New("--scheduled takes no other update flag: it installs from the saved source")
	}
	if flags.Changed(updateSourceFlag) {
		if _, err = release.ParseSource(req.source, api.UpdateProduct().Repository, http.DefaultClient); err != nil {
			return req, err
		}
	}
	return req, nil
}

func runUpdateCommand(cmd *cobra.Command, state *cliState) error {
	req, err := parseUpdateFlags(cmd)
	if err != nil {
		return err
	}
	if !update.Privileged() {
		return withExitCode(exitRefused, errUpdateNotPrivileged)
	}
	l, err := resolveLayout(state, cmd)
	if err != nil {
		return err
	}
	u := &updateRun{
		layout:        l,
		dir:           filepath.Dir(l.DBPath),
		setupComplete: setupComplete(l.ConfigPath),
		out:           cmd.OutOrStdout(),
		log:           slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil)),
	}
	switch {
	case req.configures():
		return u.configure(req)
	case req.scheduled:
		return u.scheduled(cmd.Context())
	default:
		source := req.source
		if source == "" {
			settings, loadErr := u.settings()
			if loadErr != nil {
				return loadErr
			}
			source = settings.SourceSpec()
		}
		// Run from the shell, the verb is an administrator's Install: it
		// installs a release an earlier Roll back held back.
		if err = u.request(update.ActionInstall); err != nil {
			return err
		}
		return u.install(cmd.Context(), source, false)
	}
}

// updateRun is one run of the verb against one install.
type updateRun struct {
	layout layout
	// dir holds the database, the update files and the run lock.
	dir string
	out io.Writer
	log *slog.Logger
	// setupComplete reads the config on every call: a claim the daemon makes
	// after the verb starts opens the update gate.
	setupComplete func() (bool, error)
	// notice is what an administrator must know after an older state was put
	// back; it is shown with the outcome.
	notice string
}

// settings reads the update choice; a data directory not created yet holds
// none, which is the default.
func (u *updateRun) settings() (update.Settings, error) {
	if _, err := os.Stat(u.dir); errors.Is(err, fs.ErrNotExist) {
		return update.DefaultSettings(), nil
	}
	settings, err := update.LoadSettings(u.dir)
	if err != nil {
		return update.Settings{}, fmt.Errorf("%w\nTo replace it, %s", err, ifapproval.ReplaceUpdateSettings())
	}
	return settings, nil
}

// configure saves the update mode and, when given, the source.
func (u *updateRun) configure(req updateRequest) error {
	if err := u.ensureDir(); err != nil {
		return err
	}
	// A file that does not load (damaged, or written before update modes) is
	// replaced rather than kept: this command is how an administrator repairs
	// it. Its source is kept only when it loads.
	settings, err := update.LoadSettings(u.dir)
	if err != nil {
		u.log.Warn("replacing update settings that could not be read", "event", "update.settings_replaced",
			"error", err)
		settings = update.DefaultSettings()
	}
	previous := settings.Mode
	settings.Mode = req.mode
	if req.source != "" {
		settings.Source = req.source
	}
	if err = update.SaveSettings(u.dir, settings); err != nil {
		return err
	}
	u.log.Info("update settings changed", "event", "update.settings_changed",
		"mode", string(settings.Mode), "previous_mode", string(previous),
		"source", settings.SourceSpec(), "user", "cli")
	_, err = fmt.Fprintf(u.out, "Update mode: %s\nSource: %s\n", settings.Mode, settings.SourceSpec())
	return err
}

// request records an administrator's request for the updater to take.
func (u *updateRun) request(action update.Action) error {
	if err := u.ensureDir(); err != nil {
		return err
	}
	return update.SaveRequest(
		u.dir,
		update.Request{Action: action, Trigger: update.TriggerRequest, RequestedAt: time.Now().UTC(), By: "cli"},
	)
}

// ensureDir creates the data directory when the service has not yet, owned
// like its parent so the service can still create its database there.
func (u *updateRun) ensureDir() error {
	if _, err := os.Stat(u.dir); !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(u.dir, 0o750); err != nil {
		return err
	}
	return update.ShareWithDataDir(u.dir, filepath.Dir(u.dir))
}

// scheduled is what the timer and the Install trigger run. It decides from the
// data directory alone and returns before any network call unless an Install
// request or automatic install is due. A Roll back request is due whatever the
// update mode: it makes no network request.
func (u *updateRun) scheduled(ctx context.Context) error {
	if _, err := os.Stat(u.dir); errors.Is(err, fs.ErrNotExist) {
		u.log.InfoContext(ctx, "no update is due: Seed has no data yet", "event", "update.skipped", "reason", "not_due")
		return nil
	}
	trigger, settings, dropped, err := update.Due(u.dir, u.setupComplete)
	if err != nil {
		return err
	}
	if dropped {
		u.log.InfoContext(ctx, "install request dropped: updates are off or setup is not complete",
			"event", "update.skipped", "reason", "request_dropped")
	}
	if trigger == update.TriggerNone {
		u.log.InfoContext(ctx, "no update is due", "event", "update.skipped", "reason", "not_due")
		return nil
	}
	u.log.InfoContext(ctx, "update due", "event", "update.due", "trigger", string(trigger))
	return u.install(ctx, settings.SourceSpec(), true)
}

// install updates to the newest release from source and records the outcome
// for the web UI.
func (u *updateRun) install(ctx context.Context, source string, scheduled bool) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	running := version.GetVersion()
	installed, err := u.update(ctx, source)
	st := update.StatusFor(time.Now(), running, installed, err)
	if u.notice != "" && (st.Outcome == update.OutcomeReverted || st.Outcome == update.OutcomeRolledBack) {
		// First, so that a long error cannot push it past the status's cap.
		st.Error = joinSentences(u.notice, st.Error)
	}
	if saveErr := u.saveStatus(st); saveErr != nil {
		u.log.WarnContext(ctx, "could not record the update outcome", "event", "update.status_failed", "error", saveErr)
	}
	switch {
	case errors.Is(err, update.ErrNotNewer):
		_, err = fmt.Fprintf(u.out, "Already up to date: %v\n", err)
		return err
	case scheduled && errors.Is(err, update.ErrRunActive):
		u.log.InfoContext(ctx, "a run is active; the next scheduled run tries again",
			"event", "update.skipped", "reason", "run_active")
		return nil
	case err != nil:
		return err
	}
	if update.Newer(running, installed) {
		_, err = fmt.Fprintf(u.out, "Rolled back to %s.\n", installed)
		return err
	}
	_, err = fmt.Fprintf(u.out, "Updated to %s.\n", installed)
	return err
}

func (u *updateRun) saveStatus(st update.Status) error {
	if err := u.ensureDir(); err != nil {
		return err
	}
	return update.SaveStatus(u.dir, st)
}

// update runs the updater, which takes the install request once it holds the
// run lock. A failure before that point takes the request too, so a request
// still causes at most one attempt.
func (u *updateRun) update(ctx context.Context, source string) (string, error) {
	if err := u.ensureDir(); err != nil {
		return "", err
	}
	updater, err := u.newUpdater(ctx, source)
	if err != nil {
		_, _, takeErr := update.TakeRequest(u.dir)
		return "", errors.Join(err, takeErr)
	}
	return updater.Run(ctx)
}

func (u *updateRun) newUpdater(ctx context.Context, source string) (*update.Updater, error) {
	product := api.UpdateProduct()
	exe, err := os.Executable()
	if err == nil {
		exe, err = filepath.EvalSymlinks(exe)
	}
	if err != nil {
		return nil, fmt.Errorf("locate this binary: %w", err)
	}
	method, err := update.Detect(ctx, update.ExecRunner, product, runtime.GOOS, exe)
	if err != nil {
		return nil, err
	}
	gate, err := update.CalloutGate(u.dir, u.setupComplete)
	if err != nil {
		return nil, err
	}
	src, err := release.ParseSource(source, product.Repository, &http.Client{Transport: gate.Transport(nil)})
	if err != nil {
		return nil, err
	}
	verifier, err := release.NewVerifier(product.Policy())
	if err != nil {
		return nil, err
	}
	health := u.daemonHealth
	if runtime.GOOS == "windows" && !update.HasService(method) {
		health = binaryHealth(exe)
	}
	return &update.Updater{
		Product:  product,
		Verifier: verifier,
		Source:   src,
		Method:   method,
		DataDir:  u.dir,
		Running:  version.GetVersion(),
		GOARCH:   runtime.GOARCH,
		Health:   health,
		Log:      u.log,

		AfterRestore: u.keepAccess,
	}, nil
}

// daemonHealth asks the restarted service what it is: it must answer
// /__version with the expected version and its web UI embedded.
func (u *updateRun) daemonHealth(ctx context.Context, want string) error {
	status, err := u.layout.queryDaemon(ctx)
	if err != nil {
		return err
	}
	return checkBuild(status, want)
}

func checkBuild(status daemonStatus, want string) error {
	switch {
	case !status.Running:
		return errors.New("the service is not running")
	case status.Error != "":
		return errors.New(status.Error)
	case strings.TrimPrefix(status.Version, "v") != want:
		return fmt.Errorf("the service reports version %q", status.Version)
	case status.UIBuildHash == "":
		return errors.New("the service reports no uiBuildHash: its web UI is not embedded")
	}
	return nil
}

// binaryHealth reads the installed binary's own version. A Windows install
// with no service has no daemon to ask.
func binaryHealth(exe string) func(context.Context, string) error {
	return func(ctx context.Context, want string) error {
		out, err := update.ExecRunner(ctx, exe, "version", "--json")
		if err != nil {
			return err
		}
		var info struct {
			Version     string `json:"version"`
			UIBuildHash string `json:"uiBuildHash"`
		}
		if err = json.Unmarshal(out, &info); err != nil {
			return fmt.Errorf("read the installed binary's version: %w", err)
		}
		return checkBuild(daemonStatus{Running: true, Version: info.Version, UIBuildHash: info.UIBuildHash}, want)
	}
}
