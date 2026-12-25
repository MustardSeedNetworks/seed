// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/fsutil"
	"github.com/MustardSeedNetworks/seed/internal/support"
	"github.com/MustardSeedNetworks/seed/internal/version"
)

const (
	insteadOfBackup = "Stop seed serve and run backup again: a database copied while the daemon is " +
		"writing to it is not a valid backup."
	insteadOfRestore = "Stop seed serve and run restore again: restoring under a live daemon " +
		"replaces files it holds open."
	archiveSuffix = ".tar.gz"
	archiveTime   = "20060102T150405Z"
)

// errNothingToBackUp marks an install with no files yet.
var errNothingToBackUp = errors.New("nothing to back up")

// errRestoreDeclined is a restore nobody confirmed, a script without --yes included.
var errRestoreDeclined = errors.New("restore cancelled; nothing was changed (use --yes to restore without asking)")

func initBackupCmd(state *cliState) {
	backupCmd := &cobra.Command{
		Use:   "backup",
		Short: "Archive the install's config, database and certificates",
		Long: `Archive everything needed to rebuild this install: the config file, the
credential keyring, the database, and the TLS certificate and key.

The archive holds the install's secrets (the keyring that decrypts stored
SNMP credentials, the TLS private key). Keep it as private as the install
itself; only you and the system's administrators can open it.

The license activation is not included: it is bound to this device and lives
in your home directory, so re-activate it on a rebuilt host.

On Windows, run it from an administrator's console: only the service itself can
read its TLS private key otherwise.

backup refuses to run while seed serve is running, because a database file
copied under a writing daemon is not a valid backup.`,
		Example: `  # Write seed-backup-<timestamp>.tar.gz in the current directory
  seed backup

  # Choose the output file
  seed backup -o /var/backups/seed.tar.gz`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cmd.SilenceUsage = true
			return runBackup(cmd, state)
		},
	}
	backupCmd.Flags().StringP("output", "o", "", "output archive (default: seed-backup-<timestamp>.tar.gz)")
	addWorkDirFlag(backupCmd)
	state.rootCmd.AddCommand(backupCmd)
}

func runBackup(cmd *cobra.Command, state *cliState) error {
	output, err := cmd.Flags().GetString("output")
	if err != nil {
		return err
	}
	l, err := resolveLayout(state, cmd)
	if err != nil {
		return err
	}
	release, err := l.hold(insteadOfBackup)
	if err != nil {
		return err
	}
	defer release()
	if err = checkState(l.DBPath); err != nil {
		return err
	}
	if err = database.RefuseNewer(cmd.Context(), l.DBPath); err != nil {
		return err
	}
	now := time.Now().UTC()
	output, members, err := writeBackup(l, output, "seed-backup-"+now.Format(archiveTime), now)
	if err != nil {
		return err
	}
	missing, err := l.missingHalf()
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if _, err = fmt.Fprintf(out, "Backed up %d files to %s\n", len(members), output); err != nil {
		return err
	}
	if missing != "" {
		_, err = fmt.Fprintf(out, "The TLS certificate and key are not in it, because %s is missing.\n", missing)
		if err != nil {
			return err
		}
	}
	if secrets := secretsIn(members); secrets != "" {
		_, err = fmt.Fprintf(out, "The archive holds %s, so keep it safe.\n", secrets)
	}
	return err
}

// secretsIn names the keys a backup of members holds, or is empty for none.
func secretsIn(members []support.Member) string {
	var held []string
	for _, secret := range []struct{ entry, name string }{
		{support.EntryKey, "the TLS private key"},
		{support.EntryKeyring, "the credential keyring"},
	} {
		if slices.ContainsFunc(members, func(m support.Member) bool { return m.Entry == secret.entry }) {
			held = append(held, secret.name)
		}
	}
	return strings.Join(held, " and ")
}

// writeBackup archives the install's existing files to output, or without one to
// a new archive named stem. It returns the archive's path and those files.
func writeBackup(l layout, output, stem string, now time.Time) (string, []support.Member, error) {
	members, err := l.stateMembers()
	if err != nil {
		return "", nil, err
	}
	if len(members) == 0 {
		return "", nil, fmt.Errorf("%w: no config, database or certificate under %s or %s",
			errNothingToBackUp, filepath.Dir(l.ConfigPath), l.WorkDir)
	}
	output, err = writeArchive(output, stem, func(w io.Writer) error {
		return support.Backup(w, members, support.Origin{SeedVersion: version.GetVersion()}, now)
	})
	return output, members, err
}

func initRestoreCmd(state *cliState) {
	restoreCmd := &cobra.Command{
		Use:   "restore <archive>",
		Short: "Restore the install from a seed backup",
		Long: `Restore the config, credential keyring, database and certificates from an
archive written by 'seed backup'.

restore refuses to run while seed serve is running or an update still has to be
finished, and refuses an archive
that is not a seed backup. The whole archive is read and checked before any
file is touched: an entry that is not one of the backup's known files, a link,
a name that climbs out of the install, a duplicate or a truncated archive is
refused and leaves the install exactly as it was.

Access follows the stricter of the backup and this machine. An account
deactivated here since the backup stays deactivated, a password changed here
stays changed, a lowered role stays lowered, and removed passkeys and single
sign-on links stay removed. API tokens are never restored; create new ones.
Everyone is signed out. restore first shows who can sign in afterwards and
asks before it goes on; --yes skips the question.

Before replacing anything, restore writes a pre-restore backup of what is
there now, beside the archive, as <archive>.pre-restore-<timestamp>.tar.gz.
Restoring that archive undoes the restore.

The database and certificates go where the restored config has Seed look for
them; restore prints the database's path. When this machine's config keeps them
somewhere else, restore changes nothing until --paths says which to use:
"backup", or "machine" to keep this machine's locations in the restored config.

Files are written owner-only (the certificate world-readable) and take the
owner of the directory they land in, so a restore run with sudo on a system
install leaves files the daemon can read. A file or directory there that
belongs to another account is refused.

The TLS certificate and key come from the archive too, so a rebuilt host keeps
the certificate browsers already trust. On Windows, run restore from an
administrator's console; the restored key opens for the service alone.`,
		Example: `  # Restore, with the daemon stopped
  seed restore seed-backup-20261121T120000Z.tar.gz

  # Restore from a script, without the question
  seed restore --yes seed-backup-20261121T120000Z.tar.gz

  # Put back what was there before the restore
  seed restore seed-backup-20261121T120000Z.pre-restore-20261121T121500Z.tar.gz`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return runRestore(cmd, state, args[0])
		},
	}
	restoreCmd.Flags().String(restorePathsFlag, "", `whose file locations to keep when the backup and this machine `+
		`differ: "backup" or "machine"`)
	restoreCmd.Flags().BoolP("yes", "y", false, "restore without asking, for scripts")
	addWorkDirFlag(restoreCmd)
	state.rootCmd.AddCommand(restoreCmd)
}

func runRestore(cmd *cobra.Command, state *cliState, archive string) error {
	assumeYes, err := cmd.Flags().GetBool("yes")
	if err != nil {
		return err
	}
	choice, err := cmd.Flags().GetString(restorePathsFlag)
	if err != nil {
		return err
	}
	if err = restorePaths(choice).validate(); err != nil {
		return err
	}
	l, err := resolveLayout(state, cmd)
	if err != nil {
		return err
	}
	release, err := l.hold(insteadOfRestore)
	if err != nil {
		return err
	}
	defer release()
	if err = checkSettled(l.DBPath); err != nil {
		return err
	}

	root, base, err := fsutil.RootAt(archive)
	if err != nil {
		return fmt.Errorf("open %s: %w", archive, err)
	}
	defer func() { _ = root.Close() }()
	file, err := root.Open(base)
	if err != nil {
		return fmt.Errorf("open %s: %w", archive, err)
	}
	defer func() { _ = file.Close() }()

	plan, err := planRestore(cmd.Context(), l, archive, file, restorePaths(choice))
	if err != nil {
		return nothingChanged(err)
	}
	defer plan.close()
	if err = plan.approve(cmd.InOrStdin(), cmd.OutOrStdout(), assumeYes); err != nil {
		return err
	}
	// An update may have started while the question waited.
	if err = checkSettled(l.DBPath); err != nil {
		return err
	}
	return plan.install(archive, file, cmd.OutOrStdout())
}

// nothingChanged says so for an archive that was refused before any change.
func nothingChanged(err error) error {
	if errors.Is(err, supportbundle.ErrArchive) || errors.Is(err, supportbundle.ErrUnsafeTarget) {
		return fmt.Errorf("%w; nothing was changed", err)
	}
	return err
}
