// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/paths"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const (
	updateModeFlag       = "mode"
	updateSourceFlag     = "source"
	updateScheduledFlag  = "scheduled"
	updateSettleFlag     = "settle"
	updateUnfinishedFlag = "unfinished"
)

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
or device change is running: an update that is due then waits for it to end.

A power failure can cut an update off. Two minutes after the next boot Seed
finishes or undoes it by itself, in any mode; "seed update" does the same first.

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
  sudo seed update --scheduled

  # What runs after a boot: finish an update that a power failure cut off
  sudo seed update --settle`,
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
	flags.Bool(updateSettleFlag, false,
		"finish an update or rollback that was cut off, and do nothing else; it needs no network")
	flags.Bool(
		updateUnfinishedFlag,
		false,
		"only say whether an update or a rollback was cut off: exit 3 when one has to be finished, 4 when that cannot be told, 0 when none has",
	)
	addWorkDirFlag(updateCmd)
	state.rootCmd.AddCommand(updateCmd)
}

func updateArgs(cmd *cobra.Command) (update.Args, error) {
	flags := cmd.Flags()
	mode, modeErr := flags.GetString(updateModeFlag)
	source, sourceErr := flags.GetString(updateSourceFlag)
	scheduled, scheduledErr := flags.GetBool(updateScheduledFlag)
	settle, settleErr := flags.GetBool(updateSettleFlag)
	unfinished, unfinishedErr := flags.GetBool(updateUnfinishedFlag)
	return update.Args{
		Mode:       update.Mode(mode),
		ModeSet:    flags.Changed(updateModeFlag),
		Source:     source,
		SourceSet:  flags.Changed(updateSourceFlag),
		Scheduled:  scheduled,
		Settle:     settle,
		Unfinished: unfinished,
	}, errors.Join(modeErr, sourceErr, scheduledErr, settleErr, unfinishedErr)
}

func runUpdateCommand(cmd *cobra.Command, state *cliState) error {
	args, err := updateArgs(cmd)
	if err != nil {
		return err
	}
	// Without privilege the layout cannot be read. Run refuses on the flags or
	// the privilege before it uses either.
	var l layout
	if update.Privileged() {
		if l, err = resolveLayout(state, cmd); err != nil {
			if args.Unfinished { // without the config it is not known where to look
				err = fmt.Errorf("%w: %w; repair that file or restore it from a backup, then try again",
					update.ErrCannotTell, err)
			}
			return updateStatus(err)
		}
	}
	cli := updateCLI(l, cmd.OutOrStdout(), cmd.ErrOrStderr())
	cli.Extend = (&updateAccess{layout: l, log: cli.Log}).extend
	err = cli.Run(cmd.Context(), args)
	return updateStatus(err)
}

// updateStatus gives the errors scripts tell apart their exit status. The
// package scripts refuse a removal on an unfinished update, and when that cannot be
// told.
func updateStatus(err error) error {
	switch {
	case errors.Is(err, update.ErrNotPrivileged):
		return withExitCode(exitRefused, err)
	case errors.Is(err, update.ErrUnfinished):
		return withExitCode(update.ExitUnfinished, err)
	case errors.Is(err, update.ErrCannotTell):
		return withExitCode(update.ExitCannotTell, err)
	default:
		return err
	}
}

// updateCLI is Seed's update verb over the install at l: roots runs it, Seed
// supplies where its data lives, its setup state, its health check and its
// words.
func updateCLI(l layout, out, logTo io.Writer) update.CLI {
	return update.CLI{
		Product: api.UpdateProduct(),
		Running: version.GetVersion(),
		// The directory that holds the database, the update files and the run
		// lock.
		DataDir:      filepath.Dir(l.DBPath),
		DataDirTrust: paths.ServiceTrust(filepath.Dir(l.DBPath)),
		// The whole tree that prepareServiceDirs verifies, not only the data in it.
		// Set on Windows alone, where the service has one.
		ServiceDirs:   []string{paths.Resolve(paths.ModeSystem).Root},
		SetupComplete: setupComplete(l.ConfigPath),
		DaemonHealth:  l.updateHealth,
		Log:           slog.New(slog.NewTextHandler(logTo, nil)),
		Out:           out,
		Messages: update.Messages{
			RunActive: "a measurement, capture, scan or device change is running; " +
				"wait for it to end, or cancel it in the web UI, and run the update again",
			ReplaceSettings: ifapproval.ReplaceUpdateSettings(),
			Describe: func(settings update.Settings) string {
				return fmt.Sprintf("Update mode: %s\nSource: %s", settings.Mode, settings.ShownSource())
			},
		},
	}
}

// updateHealth asks the restarted service what it is: it must answer
// /__version with the expected version and its web UI embedded. While it says that
// it is still starting, the update waits for it.
func (l layout) updateHealth(ctx context.Context, want string) error {
	status, err := l.queryDaemon(ctx)
	if err != nil {
		return err
	}
	return checkDaemonBuild(status, want)
}

func checkDaemonBuild(status daemonStatus, want string) error {
	switch {
	case !status.Running:
		return errors.New("the service is not running")
	case status.Starting != "":
		return &update.StartingError{Starting: status.starting}
	case status.Error != "":
		return errors.New(status.Error)
	}
	return update.CheckBuild(want, status.Version, status.UIBuildHash)
}
