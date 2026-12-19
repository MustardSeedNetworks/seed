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
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const (
	updateCheckFlag     = "check"
	updateAutomaticFlag = "automatic"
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
		Long: `Install the newest Seed release in place, or turn the update opt-ins on or off.

Updates are off until an operator turns them on. "Check for updates" lets the
service look for a newer release and show it in the web UI; "install updates
automatically" also lets the update timer install it, and needs checking on.
While both are off neither the service nor this command makes any update
request, which is what an air-gapped install wants.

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
		Example: `  # Turn checking and automatic install on
  sudo seed update --check on --automatic on

  # Check only: the web UI shows a newer release and an Install button
  sudo seed update --check on --automatic off

  # Install the newest release now, from the saved source
  sudo seed update

  # Update from an air-gapped directory, and keep it as the source
  sudo seed update --check on --source /srv/seed-releases

  # What the update timer and the Install button's trigger run
  sudo seed update --scheduled`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return runUpdateCommand(cmd, state)
		},
	}
	flags := updateCmd.Flags()
	flags.String(updateCheckFlag, "", `turn checking for updates "on" or "off"`)
	flags.String(updateAutomaticFlag, "", `turn installing updates automatically "on" or "off" (needs checking on)`)
	flags.String(updateSourceFlag, "",
		`where releases come from: "github", an https:// mirror or an absolute directory; `+
			"saved with --check or --automatic, otherwise used for this install only")
	flags.Bool(updateScheduledFlag, false,
		"run as the update timer does: install only when an Install request or automatic install is due")
	addWorkDirFlag(updateCmd)
	state.rootCmd.AddCommand(updateCmd)
}

// updateRequest is the verb's flags, parsed and checked.
type updateRequest struct {
	check, automatic *bool
	source           string
	scheduled        bool
}

func (r updateRequest) configures() bool { return r.check != nil || r.automatic != nil }

func parseUpdateFlags(cmd *cobra.Command) (updateRequest, error) {
	flags := cmd.Flags()
	var req updateRequest
	var err error
	if req.check, err = onOffFlag(cmd, updateCheckFlag); err != nil {
		return req, err
	}
	if req.automatic, err = onOffFlag(cmd, updateAutomaticFlag); err != nil {
		return req, err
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

// onOffFlag reads an "on"/"off" flag; nil when it was not given.
func onOffFlag(cmd *cobra.Command, name string) (*bool, error) {
	value, err := cmd.Flags().GetString(name)
	if err != nil || !cmd.Flags().Changed(name) {
		return nil, err
	}
	switch value {
	case "on":
		return new(true), nil
	case "off":
		return new(false), nil
	default:
		return nil, fmt.Errorf(`--%s takes "on" or "off", not %q`, name, value)
	}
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
		layout: l,
		dir:    filepath.Dir(l.DBPath),
		setupComplete: func() (bool, error) {
			cfg, loadErr := config.Load(l.ConfigPath)
			if loadErr != nil {
				return false, fmt.Errorf("read the setup state from %s: %w", l.ConfigPath, loadErr)
			}
			return !auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash), nil
		},
		out: cmd.OutOrStdout(),
		log: slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil)),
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
}

// settings reads the opt-in; a data directory not created yet is the default.
func (u *updateRun) settings() (update.Settings, error) {
	if _, err := os.Stat(u.dir); errors.Is(err, fs.ErrNotExist) {
		return update.Settings{}, nil
	}
	return update.LoadSettings(u.dir)
}

// configure saves the opt-in. The rule every writer keeps: automatic install
// needs checking on.
func (u *updateRun) configure(req updateRequest) error {
	if err := u.ensureDir(); err != nil {
		return err
	}
	settings, err := update.LoadSettings(u.dir)
	if err != nil {
		return err
	}
	previous := settings
	if req.check != nil {
		settings.Check = *req.check
	}
	if req.automatic != nil {
		settings.Automatic = *req.automatic
	}
	if req.source != "" {
		settings.Source = req.source
	}
	if settings.Automatic && !settings.Check {
		return errors.New("installing updates automatically needs checking on: add --check on, or --automatic off")
	}
	if err = update.SaveSettings(u.dir, settings); err != nil {
		return err
	}
	u.log.Info("update settings changed", "event", "update.settings_changed",
		"check", settings.Check, "automatic", settings.Automatic,
		"previous_check", previous.Check, "previous_automatic", previous.Automatic,
		"source", settings.SourceSpec(), "user", "cli")
	_, err = fmt.Fprintf(u.out, "Checking for updates: %s\nInstalling automatically: %s\nSource: %s\n",
		onOff(settings.Check), onOff(settings.Automatic), settings.SourceSpec())
	return err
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
// request or automatic install is due.
func (u *updateRun) scheduled(ctx context.Context) error {
	if _, err := os.Stat(u.dir); errors.Is(err, fs.ErrNotExist) {
		u.log.InfoContext(ctx, "updates are off", "event", "update.skipped", "reason", "off")
		return nil
	}
	trigger, settings, dropped, err := update.Due(u.dir, u.setupComplete)
	if err != nil {
		return err
	}
	if dropped {
		u.log.InfoContext(ctx, "install request dropped: checking for updates is off",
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
	if saveErr := u.saveStatus(update.StatusFor(time.Now(), running, installed, err)); saveErr != nil {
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

func onOff(on bool) string {
	if on {
		return "on"
	}
	return "off"
}
