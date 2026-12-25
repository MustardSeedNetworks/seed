package main

import (
	"errors"
	"fmt"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
	"github.com/MustardSeedNetworks/roots/pkg/setupcode"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/auth"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/paths"
)

// setupComplete reports whether the install whose config is at configPath has
// its admin. The claim is recorded in the config, so every call reads it
// afresh and sees a claim the daemon made after the caller started. A config
// the daemon has not written yet is an unclaimed install.
func setupComplete(configPath string) func() (bool, error) {
	return func() (bool, error) {
		cfg, err := config.Load(configPath)
		if err != nil {
			return false, fmt.Errorf("read the setup state from %s: %w", configPath, err)
		}
		return !auth.IsDefaultPasswordHash(cfg.Auth.DefaultPasswordHash), nil
	}
}

// installerSetupCLI is roots' installer side of first run over the installed
// service: its setup-code directory and its config, on the system layout
// whoever runs the verb. The MSI runs `setup reset` before it registers the
// service, when the detected layout would still be LocalSystem's profile.
func installerSetupCLI() setupcode.CLI {
	system := paths.Resolve(paths.ModeSystem)
	return setupcode.CLI{
		Program: binaryName,
		Port:    config.DefaultHTTPSPort,
		Dir:     func() (string, error) { return api.SetupCodeDir(system.DataDir), nil },
		Claimed: setupComplete(system.ConfigFile),
		// `seed license` of an earlier release left its file open to the
		// administrator who ran it, and the service refuses that. So did
		// `seed restore`, with the state it saved beside an archive in the data
		// directory.
		RestoreAccess: func() ([]string, error) {
			files := []string{license.Policy().LicenseFileName}
			restored, err := securedir.RestoreAccess(system.ConfigDir, files, securedir.Options{})
			saved, savedErr := savedStates(system.DataDir)
			if savedErr != nil {
				return restored, errors.Join(err, savedErr)
			}
			more, savedErr := securedir.RestoreAccess(system.DataDir, saved, securedir.Options{})
			return append(restored, more...), errors.Join(err, savedErr)
		},
	}
}

// addSetupInstallerCommands registers `seed setup link` and `seed setup
// reset`, which the packages run as root or LocalSystem (FR-F3). The flags are
// roots' own, so cobra passes the arguments through unparsed.
func addSetupInstallerCommands(setup *cobra.Command) {
	setup.AddCommand(&cobra.Command{
		Use:   "link [--open] [--wait DURATION] [--host HOST] [--port PORT]",
		Short: "Print or open the first-run link for the installed service",
		Long: `Print the first-run link, https://localhost:8443/setup#code=<code>, for the
installed service, reading its one-time setup code so the operator never has
to. With --open it shows the page in the browser of the user at the console
instead and prints no code. --wait gives a service that has just started time
to write its code. Run it as the account that can read the code: root, or an
elevated prompt on Windows.

Exit status: 0 done, 2 bad command line, 3 the admin account already exists
(nothing to open), 4 no current code (the service is not running or its code
expired), 5 nobody is signed in at the console.`,
		Example: `  sudo seed setup link --wait 30s
  seed setup link --open --wait 60s   # elevated prompt on Windows`,
		DisableFlagParsing: true,
		// A failure here is a status the installers key on, not a misuse.
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			err := installerSetupCLI().Link(cmd.Context(), cmd.OutOrStdout(), args)
			return withExitCode(setupcode.ExitCode(err), err)
		},
	})
	setup.AddCommand(&cobra.Command{
		Use:   "reset",
		Short: "Remove the installed service's setup-code directory",
		Long: `Remove the installed service's setup-code directory, so the service creates it
afresh, under its own account, when it next starts. The packages run it before
starting the service, which repairs a directory an earlier manual run left with
the wrong owner. The directory holds only the one-time setup code, which the
service replaces when it starts. On Windows it also restores the access of the
license file, which a command of an earlier release could leave open to the
account that ran it.`,
		Example:            `  sudo seed setup reset`,
		DisableFlagParsing: true,
		// A failure here is a status the installers key on, not a misuse.
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			err := installerSetupCLI().Reset(cmd.Context(), cmd.OutOrStdout(), args)
			return withExitCode(setupcode.ExitCode(err), err)
		},
	})
}
