// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"runtime"
	"strconv"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/MustardSeedNetworks/roots/pkg/openurl"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// The app-menu shortcuts run `seed open`; these are the two things it needs
// from the machine, passed in so tests replace them.
type (
	findInstance func(ctx context.Context, product, host string) (fleet.Instance, error)
	openBrowser  func(ctx context.Context, rawURL string) error
)

func initOpenCmd(state *cliState) {
	state.rootCmd.AddCommand(&cobra.Command{
		Use:   "open",
		Short: "Open the running Seed in the default browser",
		Long: `Find the Seed service running on this computer and open its page in the
default browser, on whichever port it bound (8443, or the next free port up
to 8452). Before the admin account exists the page is the first-run setup.

The Seed entry in the app menu, Start Menu or Applications folder runs this.

Run from a terminal, it reports what it found. Run from a menu or Finder,
where nothing would show printed output, it always opens the browser: at the
running service, or at Seed's default address when it cannot find one, so the
browser shows that the page cannot be reached or that its certificate is not
trusted.

Exit status:
  0  opened, or printed the address when there is no browser to open it in
  1  Seed is not running
  2  could not tell: a service answered with a certificate this computer does
     not trust, or the check failed`,
		Example: `  seed open`,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			interactive := term.IsTerminal(int(os.Stdout.Fd()))
			return runOpen(cmd.Context(), cmd.OutOrStdout(), fleet.Find, openurl.Open, runtime.GOOS, interactive)
		},
	})
}

// runOpen opens Seed's page; it is the interim copy of roots fleet.Launch
// (support plan F-85), which replaces it once roots ships it. Outside a terminal (interactive false) printed
// output would go unseen, so every outcome opens the browser: a service it
// cannot find gets Seed's canonical port, where the browser itself shows the
// page cannot be reached or the certificate is not trusted.
func runOpen(
	ctx context.Context,
	w io.Writer,
	find findInstance,
	open openBrowser,
	goos string,
	interactive bool,
) error {
	inst, err := find(ctx, fleet.Seed, "localhost")
	if err != nil && !interactive {
		product, _ := fleet.Lookup(fleet.Seed)
		inst, err = fleet.Instance{Port: product.Port}, nil
	}
	switch {
	case errors.Is(err, fleet.ErrNotRunning):
		if _, printErr := fmt.Fprintf(
			w,
			"Seed is not running. Start %s, then run `seed open` again.\n",
			serviceStartHint(goos),
		); printErr != nil {
			return printErr
		}
		return reportedExit(exitStatusDown)
	case errors.Is(err, fleet.ErrUnverified):
		return withExitCode(exitStatusUnknown, fmt.Errorf(
			"a service on Seed's ports presented a certificate this computer does not trust; trust Seed's certificate with %s, then run `seed open` again",
			installCAHint(goos),
		))
	case err != nil:
		return withExitCode(exitStatusUnknown, err)
	}

	page := (&url.URL{Scheme: "https", Host: net.JoinHostPort("localhost", strconv.Itoa(int(inst.Port))), Path: "/"}).String()
	err = open(ctx, page)
	switch {
	case err == nil:
		_, err = fmt.Fprintf(w, "Opened Seed at %s\n", page)
		return err
	case errors.Is(err, openurl.ErrUnsupported), errors.Is(err, openurl.ErrNoConsoleUser):
		// No browser to open it in (root on Linux, a headless host): the
		// address is what the operator needs.
		_, err = fmt.Fprintf(w, "Seed is running at %s\n", page)
		return err
	default:
		return withExitCode(exitFailure, err)
	}
}

// installCAHint is how an operator trusts the installed service's certificate
// on goos.
func installCAHint(goos string) string {
	if goos == "windows" {
		return "`seed install-ca` in an elevated prompt"
	}
	return "`sudo seed install-ca`"
}
