// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

const insteadOfResetDatabase = "Stop seed serve and run reset-database again: moving a database " +
	"the daemon has open loses what it writes next."

func initResetDatabaseCmd(state *cliState) {
	resetCmd := &cobra.Command{
		Use:   "reset-database",
		Short: "Move the database aside so that Seed starts with an empty one",
		Long: `Move the database aside so that Seed starts with an empty one.

This is the last resort when Seed refuses to start because its database is
damaged and there is no backup to restore. Prefer 'seed restore FILE'.

The database, its write-ahead log and the files beside them are renamed
together to seed.db.set-aside-<timestamp>. Nothing is deleted and an earlier
copy is never replaced. If a file cannot be moved, everything stays where it
was.

The next start creates an empty database: users, history, stored device
credentials and settings kept in the database are gone from the running
product. The administrator from the config file can sign in with the password
recorded there, without a second factor or passkeys; with none recorded, Seed
opens first-run setup.

reset-database refuses to run while seed serve is running.`,
		Example: `  # Move the database aside after a confirmation prompt
  seed reset-database

  # The same, without the prompt
  seed reset-database --force`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return runResetDatabase(cmd, state)
		},
	}
	resetCmd.Flags().BoolP("force", "f", false, "Skip confirmation prompt")
	addWorkDirFlag(resetCmd)
	state.rootCmd.AddCommand(resetCmd)
}

func runResetDatabase(cmd *cobra.Command, state *cliState) error {
	force, err := cmd.Flags().GetBool("force")
	if err != nil {
		return err
	}
	l, err := resolveLayout(state, cmd)
	if err != nil {
		return err
	}
	if err = l.refuseWhileRunning(insteadOfResetDatabase); err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if !force {
		confirmed, confirmErr := confirmResetDatabase(cmd.InOrStdin(), out, l.DBPath)
		if confirmErr != nil {
			return confirmErr
		}
		if !confirmed {
			_, err = fmt.Fprintln(out, "Aborted. Nothing was changed.")
			return err
		}
	}
	aside, err := database.SetAside(l.DBPath, time.Now())
	if err != nil {
		return fmt.Errorf("set the database aside: %w", err)
	}
	_, err = fmt.Fprintf(out, "Moved the database to %s\nSeed creates an empty database on its next start.\n", aside)
	return err
}

func confirmResetDatabase(in io.Reader, out io.Writer, dbPath string) (bool, error) {
	if _, err := fmt.Fprintf(out, "This moves the database aside:\n  %s\n\n"+
		"Seed will start with no users, history or stored device credentials.\n"+
		"Continue? [y/N]: ", dbPath); err != nil {
		return false, err
	}
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read the answer: %w", err)
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}
