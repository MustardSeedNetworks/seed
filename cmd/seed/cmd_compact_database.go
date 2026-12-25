// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

const insteadOfCompactDatabase = "Stop seed serve and run compact-database again: compacting replaces " +
	"the file the daemon has open."

func initCompactDatabaseCmd(state *cliState) {
	compactCmd := &cobra.Command{
		Use:   "compact-database",
		Short: "Give unused space inside the database back to the disk",
		Long: `Give unused space inside the database back to the disk.

Seed reuses the space that old data leaves inside its database, so the file
does not shrink by itself. Run this once after an update that stores data in
less room, or after shortening the retention, if the disk needs the space.

A smaller copy is written beside the database and replaces it when it is
complete, so the disk needs free space for that copy. The command checks first
and stops when there is not enough. A large database takes many minutes.

compact-database refuses to run while seed serve is running.`,
		Example: `  sudo systemctl stop seed
  sudo -u seed seed compact-database
  sudo systemctl start seed`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return runCompactDatabase(cmd, state)
		},
	}
	addWorkDirFlag(compactCmd)
	state.rootCmd.AddCommand(compactCmd)
}

func runCompactDatabase(cmd *cobra.Command, state *cliState) error {
	l, err := resolveLayout(state, cmd)
	if err != nil {
		return err
	}
	release, err := l.hold(insteadOfCompactDatabase)
	if err != nil {
		return err
	}
	defer release()
	if err = checkSettled(l.DBPath); err != nil {
		return err
	}
	if err = database.RefuseNewer(cmd.Context(), l.DBPath); err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if _, err = fmt.Fprintf(out, "Compacting %s\n", l.DBPath); err != nil {
		return err
	}
	size, err := database.Compact(cmd.Context(), l.DBPath)
	if err != nil {
		return fmt.Errorf("compact the database: %w", err)
	}
	const megabyte = 1 << 20
	_, err = fmt.Fprintf(out, "Done: %d MB before, %d MB now.\n", size.Before/megabyte, size.After/megabyte)
	return err
}
