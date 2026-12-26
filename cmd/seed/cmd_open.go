// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"os"
	"runtime"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// openHost is where `seed open` looks for the service and sends the browser.
const openHost = "localhost"

func initOpenCmd(state *cliState) {
	state.rootCmd.AddCommand(&cobra.Command{
		Use:   "open",
		Short: "Open the running Seed in the default browser",
		Long: `Find the Seed service running on this computer and open its page in the
default browser, on whichever port it bound (8443, or the next free port up
to 8452). Before the admin account exists the page is the first-run setup.

Seed's entry in the app menu, Start Menu or Applications folder runs this.

Run from a terminal, it reports what it found. Run from a menu or Finder,
where nothing would show printed output, it always opens the browser: at the
running service, or at Seed's default address when it cannot find one, so the
browser shows that the page cannot be reached or that its certificate is not
trusted.

Exit status:
  0  opened, or printed the address when there is no browser to open it in
  1  Seed is not running
  2  could not tell: a service answered with a certificate this computer does
     not trust, or the check or the browser failed`,
		Example: `  seed open`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			interactive := term.IsTerminal(int(os.Stdout.Fd()))
			return openExit(fleet.Launch(cmd.Context(), fleet.Seed, openHost, cmd.OutOrStdout(), interactive,
				openHints(runtime.GOOS)))
		},
	})
}

// openHints is what an operator does about the two outcomes they can fix.
func openHints(goos string) fleet.Hints {
	return fleet.Hints{
		Start:     "Start " + serviceStartHint(goos) + ", then run `seed open` again.",
		InstallCA: "Trust Seed's certificate with " + installCAHint(goos) + ", then run `seed open` again.",
	}
}

// openExit gives a failed launch its documented exit status.
func openExit(err error) error {
	if errors.Is(err, fleet.ErrNotRunning) {
		return withExitCode(exitStatusDown, err)
	}
	return withExitCode(exitStatusUnknown, err)
}

// installCAHint is how an operator trusts the installed service's certificate
// on goos.
func installCAHint(goos string) string {
	if goos == windowsOS {
		return "`seed install-ca` in a terminal opened as administrator"
	}
	return "`sudo seed install-ca`"
}
