// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/ifaddress/addresshelper"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
)

// addressCommands are `seed interface reset` and what the units of the address
// helper run.
func addressCommands() []*cobra.Command {
	return []*cobra.Command{
		resetAddressCmd(),
		unitCmd("serve-address", cobra.NoArgs, func(cmd *cobra.Command, _ []string, logger *slog.Logger) error {
			// Stdout is the connection: the journal line goes to stderr.
			return addresshelper.Answer(cmd.Context(), os.Stdin, logger)
		}),
		unitCmd(
			"revert-address",
			cobra.ExactArgs(1),
			func(cmd *cobra.Command, args []string, logger *slog.Logger) error {
				if err := ifapproval.CheckLinuxName(args[0]); err != nil {
					return err
				}
				if went, err := addresshelper.New().Back(cmd.Context(), args[0]); err != nil || !went {
					return err
				}
				logger.InfoContext(cmd.Context(), "The time to keep an address is over",
					"event", "interface.address_trial_over", "interface", args[0])
				return nil
			},
		),
		unitCmd("check-addresses", cobra.NoArgs, func(cmd *cobra.Command, _ []string, logger *slog.Logger) error {
			removed, unread, err := addresshelper.New().Check(cmd.Context())
			if unread != nil {
				logger.WarnContext(cmd.Context(), "Files that could be Seed's were left alone",
					"event", "interface.address_unread", "reason", unread)
			}
			for _, gone := range removed {
				logger.WarnContext(cmd.Context(), "An address set in Seed was removed",
					"event", "interface.address_removed", "interface", gone.Interface, "reason", gone.Reason)
			}
			return err
		}),
	}
}

func unitCmd(
	use string, args cobra.PositionalArgs, run func(*cobra.Command, []string, *slog.Logger) error,
) *cobra.Command {
	return &cobra.Command{
		Use:     use,
		Short:   "Part of the Linux package's address helper",
		Long:    "Run by a systemd unit of the Linux package as root, not by hand.",
		Example: "  ExecStart=/usr/bin/seed interface " + use,
		Hidden:  true,
		Args:    args,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return run(cmd, args, slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil)))
		},
	}
}

func resetAddressCmd() *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "reset INTERFACE",
		Short: "Take back the address that Seed set on an interface (run as root)",
		Long: `Remove what Seed set on INTERFACE, on trial or kept, and apply the system's own
configuration again. A connection over that address ends. It works without the
seed service, and for an interface that is gone.`,
		Example: "  sudo seed interface reset eth1",
		Args: func(cmd *cobra.Command, args []string) error {
			if all {
				return cobra.NoArgs(cmd, args)
			}
			return cobra.ExactArgs(1)(cmd, args)
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if os.Geteuid() != 0 {
				return withExitCode(exitRefused, errors.New("only root may do this; run it again with sudo"))
			}
			return resetAddresses(cmd.Context(), addresshelper.New(), args, cmd.OutOrStdout())
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "every interface with an address from Seed")
	return cmd
}

// resetAddresses resets the named interface, or without a name all of them.
func resetAddresses(ctx context.Context, helper addresshelper.Helper, names []string, out io.Writer) error {
	var failed error
	if len(names) == 0 {
		names, failed = helper.Interfaces()
	} else if err := ifapproval.CheckLinuxName(names[0]); err != nil {
		return err
	}
	for _, name := range names {
		_, _ = fmt.Fprintf(out, "%s goes back to the system's own network settings. "+
			"A connection over the address from Seed ends now.\n", name)
		err := helper.Reset(ctx, name)
		if errors.Is(err, ifaddress.ErrNoAddress) {
			err = errors.New("the system's own settings apply again, but give the interface no address")
		}
		if err != nil {
			failed = errors.Join(failed, fmt.Errorf("%s: %w", name, err))
		}
	}
	return failed
}
