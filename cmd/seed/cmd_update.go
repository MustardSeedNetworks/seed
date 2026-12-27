// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/MustardSeedNetworks/roots/pkg/winservice"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/logging"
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

A power failure can cut an update off. Within five minutes, on Windows at the next
boot, Seed finishes or undoes it by itself, in any mode; "seed update" does the
same first.
Neither needs a valid config, but a new release is installed only with one.

Sources:
  github                  the GitHub releases of Seed (default)
  https://mirror/seed     a mirror laid out as <base>/vX.Y.Z/<asset>, naming
                          its newest tag in <base>/latest
  /srv/seed-releases      an air-gapped directory with the same layout,
                          on Windows for example C:\seed-releases

It needs an administrator.`,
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
	var (
		in      foundInstall
		blocked error
	)
	if update.Privileged() {
		blocked = readServiceSettings(state)
		if in, err = findUpdated(state, cmd, blocked); err != nil {
			if args.Unfinished {
				err = fmt.Errorf("%w: %w", update.ErrCannotTell, err)
			}
			return updateStatus(err)
		}
	}
	cli := updateCLI(in.layout, cmd.OutOrStdout(), cmd.ErrOrStderr())
	cli.Blocked = blocked
	// Blocked, the config found may not be the service's, and Run says so.
	if in.problem != nil && blocked == nil {
		unfinished := update.Unfinished(cli.Product, cli.DataDir, cli.DataDirTrust)
		if err = in.updateAnyway(args, unfinished); err != nil {
			if args.Settle { // Seed says itself why it does not start
				cli.Log.Error("no update was finished after the start of this machine",
					"event", "update.settle_skipped", "error", err)
				return nil
			}
			return updateStatus(err)
		}
		cli.Log.Warn("this version of Seed does not start with these settings",
			"event", "update.settings_unusable", "error", in.problem)
		if !args.Unfinished { // finish what was cut off, and install nothing new
			args = update.Args{Settle: true}
		}
	}
	cli.Extend = (&updateAccess{layout: in.layout, log: cli.Log}).extend
	err = cli.Run(cmd.Context(), args)
	return updateStatus(err)
}

// findUpdated is [findInstall] for the update verb, which may be blocked.
func findUpdated(state *cliState, cmd *cobra.Command, blocked error) (foundInstall, error) {
	in, err := findInstall(state, cmd)
	if err != nil {
		return in, errors.Join(blocked, err)
	}
	return in, in.unsaved(blocked)
}

// unsaved is the answer of a verb that is blocked while the config does not say
// where the data is. Run would save its outcome in a directory that is a guess.
func (in foundInstall) unsaved(blocked error) error {
	if blocked == nil || in.databaseNamed {
		return nil
	}
	return errors.Join(blocked, in.problem)
}

// updateAnyway is nil when the update verb runs although the config has a
// problem. Finishing or undoing an update that was cut off needs only the data
// directory. A new one is refused: Seed would not start after it. Where the
// config does not say where the data is, finding nothing in the default place
// means nothing.
func (in foundInstall) updateAnyway(args update.Args, unfinished bool) error {
	switch {
	case unfinished && !args.ModeSet, args.Unfinished && in.databaseNamed:
		return nil
	case in.databaseNamed || args.ModeSet:
		return in.problem
	default:
		return fmt.Errorf(
			"%w: %w; the data may not be in %s, so repair that file or restore it from a backup, then try again",
			update.ErrCannotTell, in.problem, filepath.Dir(in.DBPath))
	}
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
	product := api.UpdateProduct()
	// Seed writes its log itself, where launchd does not know of it.
	product.ServiceLog = l.LogFile
	return update.CLI{
		Product: product,
		Running: version.GetVersion(),
		// The directory that holds the database, the update files and the run
		// lock.
		DataDir:      filepath.Dir(l.DBPath),
		DataDirTrust: l.dataTrust(),
		LockDir:      l.lockDir(),
		// The whole tree that prepareServiceDirs verifies, not only the data in it.
		// Set on Windows alone, where the service has one.
		ServiceDirs:   []string{paths.Resolve(paths.ModeSystem).Root},
		SetupComplete: setupComplete(l.ConfigPath),
		DaemonHealth:  update.ServiceHealth(l.lockDir(), l.servedPin),
		Log:           slog.New(slog.NewTextHandler(logTo, nil)),
		Out:           out,
		Redact:        logging.NewRedactor(),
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

// maxCertBytes bounds the certificate file servedPin reads as root.
const maxCertBytes = 1 << 20

// servedPin is the fingerprint of the certificate the configuration names, for a
// release that does not publish the one it serves. The file may be in the
// service's own directory.
func (l layout) servedPin() (string, error) {
	cert, err := config.ReadForCommand(l.CertFile, maxCertBytes)
	if err != nil {
		return "", err
	}
	return httpserver.FingerprintPEM(cert)
}

// readServiceSettings makes this command read the configuration file that a
// Windows service was given for itself, in its SEED_CONFIG_PATH. Windows passes
// that to the service's process alone.
func readServiceSettings(state *cliState) error {
	if state.cfgFile != "" || os.Getenv("SEED_CONFIG_PATH") != "" {
		return nil
	}
	env, err := winservice.InstalledEnvironment(paths.WindowsServiceName)
	state.cfgFile = winservice.Setting(env, "SEED_CONFIG_PATH")
	return err
}
