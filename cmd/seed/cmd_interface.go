// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/wifi/radio"
)

// recordApprovalAction is the root helper's entry point, which
// seed-interface-approve@.service runs for one connection on its socket.
const recordApprovalAction = "record-approval"

// initInterfaceCmd adds `seed interface`: list, approve and withdraw the host
// interfaces Seed may send and capture on (D-SEED-128). The web UI approves
// from the interface selector; this edits the same file on a host with no
// browser at hand.
func initInterfaceCmd(state *cliState) {
	interfaceCmd := &cobra.Command{
		Use:   "interface",
		Short: "List, approve or withdraw the interfaces Seed may send and capture on",
		Long: fmt.Sprintf(`Seed sends and captures only on host interfaces an administrator approved:
packet capture, active discovery, the DHCP test and renewal, TFTP, VLAN
sub-interfaces and AutoTest. The approvals are one interface per line in
%s, on Windows by the adapter's GUID, so it
stays approved under a new name. Only the administrator account may write the
file, so approve and remove run with sudo (an elevated prompt on Windows). The running daemon reads
the file on every check: a change applies at once, with no restart. In the web
UI, an administrator choosing an interface that is not approved confirms with
the password and approves it there.`, ifapproval.DefaultPath()),
		Example: `  # The approved interfaces
  seed interface list

  # Approve eth1
  sudo seed interface approve eth1

  # Withdraw it
  sudo seed interface remove eth1`,
	}

	interfaceCmd.AddCommand(
		&cobra.Command{
			Use:   "list",
			Short: "List the approved interfaces",
			Long: `Print the approved interfaces, one per line, from the approvals file the
installed daemon reads. Any account may list them.`,
			Example: "  seed interface list",
			Args:    cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				cmd.SilenceUsage = true
				return listApprovals(state.interfaceStore(), cmd.OutOrStdout())
			},
		},
		&cobra.Command{
			Use:   "approve INTERFACE",
			Short: "Approve an interface (run as root)",
			Long: `Approve INTERFACE, which must exist on this host, so Seed may send and
capture on it. Only the administrator account may change the approvals file;
the running daemon applies the approval at once.`,
			Example: "  sudo seed interface approve eth1",
			Args:    cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cmd.SilenceUsage = true
				return approveInterface(cmd.Context(), state.interfaceStore(), args[0], cmd.OutOrStdout())
			},
		},
		&cobra.Command{
			Use:   "remove INTERFACE",
			Short: "Withdraw an interface's approval (run as root)",
			Long: `Withdraw INTERFACE's approval; INTERFACE is what "seed interface list" shows,
on Windows also the GUID of an adapter that is gone. Comments and every other approval in the file
are kept; the next gated action on INTERFACE needs a new approval.`,
			Example: "  sudo seed interface remove eth1",
			Args:    cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cmd.SilenceUsage = true
				return removeInterface(state.interfaceStore(), args[0], cmd.OutOrStdout())
			},
		},
		newRestoreWiFiCmd(),
		&cobra.Command{
			Use:   recordApprovalAction,
			Short: "Record one approval for the Linux package's approval helper",
			Long: `Serve one connection on the approval helper's socket, which systemd passes as
standard input and output. seed-interface-approve@.service runs it as root;
it is not run by hand.`,
			Example: "  ExecStart=/usr/bin/seed interface record-approval",
			Hidden:  true,
			Args:    cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				cmd.SilenceUsage = true
				// Stdout is the connection: the journal line goes to stderr.
				return ifapproval.RecordFromSocket(os.Stdin, os.Stdout,
					slog.New(slog.NewTextHandler(cmd.ErrOrStderr(), nil)))
			},
		},
	)
	interfaceCmd.AddCommand(addressCommands()...)
	state.rootCmd.AddCommand(interfaceCmd)
}

// interfacePolicyFileUsage is the help text for the daemon's
// --interface-policy-file flag.
const interfacePolicyFileUsage = "interface approvals file this daemon owns, for a daemon run by hand " +
	"(default: the installed, root-owned file `seed interface list` names)"

// interfaceStore is the installed, root-owned approvals file, or the file
// --interface-policy-file names. The flag is how a daemon run by hand (the
// browser suites, a developer's foreground daemon) gets a file it can record
// approvals in. It is a flag and not an environment variable on purpose: a
// variable can be inherited from somewhere the operator never looked.
func (s *cliState) interfaceStore() ifapproval.Store {
	if s.interfacePolicyFile == "" {
		return ifapproval.Installed()
	}
	return ifapproval.Own(s.interfacePolicyFile)
}

// requireWritable refuses a change this account may not make, naming the
// command that may.
func requireWritable(store ifapproval.Store, action, name string) error {
	if store.Writable() {
		return nil
	}
	// Without a command for this name, it is said in words.
	next := "run this again as the administrator"
	if action == "approve" {
		next = "approve the interface on Seed's page, or rename it first"
	}
	if command := ifapproval.Command(action, name); command != "" {
		next = "run `" + command + "`"
	}
	return withExitCode(exitRefused, fmt.Errorf("only the administrator account may change %s; %s", store.Path(), next))
}

func listApprovals(store ifapproval.Store, out io.Writer) error {
	approvals, err := store.Approvals()
	if err != nil {
		return err
	}
	if len(approvals) == 0 {
		_, _ = fmt.Fprintf(out, "No interface is approved (%s).\n", store.Path())
		return nil
	}
	for _, a := range approvals {
		switch a.State {
		case ifapproval.Approved:
			_, _ = fmt.Fprintln(out, a.Name)
		case ifapproval.NotPresent:
			_, _ = fmt.Fprintf(out, "%s (not present, approved under this name, %s)\n", a.Name, a.GUID)
		case ifapproval.SameName:
			_, _ = fmt.Fprintf(
				out,
				"%s (not approved: several adapters have this name; rename one, %s)\n",
				a.Name,
				a.GUID,
			)
		case ifapproval.NameOnly:
			_, _ = fmt.Fprintf(out, "%s (not approved: the file has only the name; approve it again)\n", a.Name)
		}
	}
	return nil
}

func approveInterface(ctx context.Context, store ifapproval.Store, name string, out io.Writer) error {
	if err := requireWritable(store, "approve", name); err != nil {
		return err
	}
	host, err := ifpolicy.HostInterfaces()
	if err != nil {
		return fmt.Errorf("list this host's interfaces: %w", err)
	}
	if !slices.Contains(host, name) {
		return fmt.Errorf("interface %s does not exist on this host", name)
	}
	outcome, err := store.Approve(ctx, name)
	if err != nil {
		return err
	}
	if outcome == ifpolicy.Present {
		_, _ = fmt.Fprintf(out, "%s was already approved.\n", name)
		return nil
	}
	_, _ = fmt.Fprintf(out, "Approved %s: Seed may send and capture on it now.\n", name)
	return nil
}

func removeInterface(store ifapproval.Store, name string, out io.Writer) error {
	if err := requireWritable(store, "remove", name); err != nil {
		return err
	}
	if _, err := store.Remove(name); err != nil {
		if errors.Is(err, ifpolicy.ErrAbsent) {
			return fmt.Errorf("%s is not approved", name)
		}
		if errors.Is(err, ifapproval.ErrSeveral) {
			return fmt.Errorf("%w; name one of these instead", err)
		}
		return err
	}
	_, _ = fmt.Fprintf(out, "Withdrew %s: using it again needs a new approval.\n", name)
	return nil
}

func newRestoreWiFiCmd() *cobra.Command {
	var abandoned bool
	cmd := &cobra.Command{
		Use:   "restore-wifi",
		Short: "Give back a Wi-Fi card that Seed's capture still holds (run as root)",
		Long: `Put a Wi-Fi card back on its network after a capture that did not end
cleanly: remove Seed's monitor interface, resume Wi-Fi Direct and bring the
card's link up. Only what Seed changed is undone, and nothing happens when there
is nothing to undo. It ends a capture that is still running, unless --abandoned
is given. The Linux service runs it like that whenever it stops.`,
		Example: "  " + radio.RestoreCommand,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			if abandoned {
				return radio.New().RestoreAbandoned(cmd.Context())
			}
			return radio.New().Restore(cmd.Context())
		},
	}
	cmd.Flags().BoolVar(&abandoned, "abandoned", false, "leave the capture of a Seed that still runs alone")
	return cmd
}
