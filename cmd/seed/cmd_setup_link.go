package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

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
		Program:       binaryName,
		Port:          config.DefaultHTTPSPort,
		Dir:           func() (string, error) { return api.SetupCodeDir(system.DataDir), nil },
		Claimed:       setupComplete(system.ConfigFile),
		RestoreAccess: func() ([]string, error) { return restoreServiceFiles(system) },
	}
}

// restoreServiceFiles repairs the files that commands of an earlier release left
// open to the administrator who ran them, which the service refuses: the license,
// and any archive written into the data directory. Each file goes on its own,
// because securedir changes none of those it is given when it refuses one.
func restoreServiceFiles(system *paths.Paths) ([]string, error) {
	restored, err := securedir.RestoreAccess(
		system.ConfigDir, []string{license.Policy().LicenseFileName}, securedir.Options{})
	archives, listErr := archivesIn(system.DataDir)
	err = errors.Join(err, listErr)
	for _, name := range archives {
		names, refused := securedir.RestoreAccess(system.DataDir, []string{name}, securedir.Options{})
		restored = append(restored, names...)
		// setupcode adds the advice for the first refusal only.
		if advice := securedir.RepairAdvice(refused); err != nil && advice != "" {
			refused = fmt.Errorf("%w\n%s", refused, advice)
		}
		err = errors.Join(err, refused)
	}
	return restored, err
}

// archivesIn names the archives directly in dir.
func archivesIn(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(strings.ToLower(entry.Name()), archiveSuffix) {
			names = append(names, entry.Name())
		}
	}
	return names, nil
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
license file and of archives in the data directory, which a command of an
earlier release could leave open to the account that ran it.`,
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
