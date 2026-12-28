// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"
	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/fsutil"
	"github.com/MustardSeedNetworks/seed/internal/license"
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
itself; only you and the system's administrators can open it. It also holds
settings files that were set aside (seed.json.unread-<time>), of any version,
and these can contain passwords.

The license activation is not included: it is bound to this device and lives
in your home directory, so re-activate it on a rebuilt host.

On Windows, run it from an administrator's console: only the service itself can
read its TLS private key otherwise.

backup refuses to run while seed serve is running, because a database file
copied under a writing daemon is not a valid backup.`,
		Example: `  # Write seed-backup-<timestamp>.tar.gz in the current directory
  seed backup

  # Choose the output file
  seed backup -o seed.tar.gz`,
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
	if err = l.refuseWhileRunning(insteadOfBackup); err != nil {
		return err
	}
	if err = l.refuseBackup(); err != nil {
		return err
	}
	now := time.Now().UTC()
	file, err := createOperatorFile(output, "seed-backup-"+now.Format(archiveTime))
	if err != nil {
		return err
	}
	members, err := backUpHeld(cmd.Context(), l, file, now)
	if err = file.finish(err); err != nil {
		return err
	}
	missing, err := l.missingHalf()
	if err != nil {
		return err
	}
	out := cmd.OutOrStdout()
	if _, err = fmt.Fprintf(out, "Backed up %d files to %s\n", len(members), file.path); err != nil {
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

// refuseBackup makes the refusals that can be known before the archive exists.
// Once the process is the service's account it may not remove that file. The checks
// that count come later, with its rights.
//
// checkFinished opens the updater's lock and records. They are in a folder that only
// root can change; beside the data, where older versions kept them, it opens only a
// folder of root's own that nobody else can use, and follows no link to it.
func (l layout) refuseBackup() error {
	// An update that only has to be finished keeps no backup away, unless it left
	// the data half replaced.
	if err := l.checkFinished(); errors.Is(err, update.ErrDataInUse) {
		return err
	}
	if err := checkState(l.DBPath); errors.Is(err, update.ErrStateMixed) {
		return err
	}
	present := func(paths ...string) bool {
		return !slices.ContainsFunc(paths, func(path string) bool {
			_, statErr := os.Lstat(path)
			return errors.Is(statErr, fs.ErrNotExist)
		})
	}
	if present(l.ConfigPath) || present(l.credentialKeyPath()) || present(l.DBPath) || present(l.CertFile, l.KeyFile) {
		return nil
	}
	return l.nothingToBackUp()
}

func (l layout) nothingToBackUp() error {
	return fmt.Errorf("%w: no config, database or certificate under %s or %s",
		errNothingToBackUp, filepath.Dir(l.ConfigPath), l.WorkDir)
}

func backUpHeld(ctx context.Context, l layout, w io.Writer, now time.Time) ([]support.Member, error) {
	release, err := l.hold(insteadOfBackup, toRead)
	if err != nil {
		return nil, err
	}
	defer release()
	if err = database.RefuseNewer(ctx, l.DBPath); err != nil {
		return nil, err
	}
	return writeBackup(l, w, now)
}

// writeBackup archives the install's existing files to w and returns them.
func writeBackup(l layout, w io.Writer, now time.Time) ([]support.Member, error) {
	members, err := l.stateMembers()
	if err != nil {
		return nil, err
	}
	if len(members) == 0 {
		return nil, l.nothingToBackUp()
	}
	return members, support.Backup(w, members, support.Origin{SeedVersion: version.GetVersion()}, now)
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
The license on this machine stays; a backup holds none.
Everyone is signed out. restore first shows who can sign in afterwards and
asks before it goes on; --yes skips the question.

Before replacing anything, restore writes a pre-restore backup of what is
there now, in the database's directory (on Windows, beside the archive), as
<archive>.pre-restore-<timestamp>.tar.gz. Restoring that archive undoes the
restore. Delete it when you no longer need it.

The database and certificates go where the restored config has Seed look for
them; restore prints the database's path. When this machine's config keeps them
somewhere else, restore changes nothing until --paths says which to use:
"backup", or "machine" to keep this machine's locations in the restored config.

Files are written owner-only (the certificate world-readable). On a Linux
package install, a restore run as root works as the service's account, so the
daemon can read them, and it can write nowhere that account cannot. A file or directory
there that belongs to another account is refused.

Settings files that were set aside (seed.json.unread-<time>) come back beside
the config, never in its place or over a file that is there. They can be of a
later version and contain passwords; delete them when you no longer need them.

The TLS certificate and key come from the archive too, so a rebuilt host keeps
the certificate browsers already trust. On Windows, run restore in a
terminal opened as administrator; the restored key opens for the service alone.`,
		Example: `  # Restore, with the daemon stopped
  seed restore seed-backup-20261121T120000Z.tar.gz

  # Restore from a script, without the question
  seed restore --yes seed-backup-20261121T120000Z.tar.gz

  # Put back what was there before the restore, from the file it named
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

	release, err := l.hold(insteadOfRestore, toChange)
	if err != nil {
		return err
	}
	defer release()

	plan, err := planRestore(cmd.Context(), l, restoreWorkDir(l, archive), file, restorePaths(choice))
	if err != nil {
		return nothingChanged(err)
	}
	defer plan.close()
	if err = plan.approve(cmd.InOrStdin(), cmd.OutOrStdout(), assumeYes); err != nil {
		return err
	}
	if err = plan.install(archive, file, cmd.OutOrStdout()); err != nil {
		return err
	}
	if m, licenseErr := license.NewManager(); licenseErr == nil {
		nameMissingLicense(cmd.OutOrStdout(), m)
	}
	return nil
}

// nameMissingLicense says when this computer holds no license after a restore, which puts
// none in place. The restore is done by then, so nothing here can fail it.
func nameMissingLicense(out io.Writer, m *license.Manager) {
	if license.Known(m) && m.GetState() == nil {
		_, _ = fmt.Fprintln(out, "This computer has no license, and a backup never holds one. "+
			"If you have a license key, enter it in Settings > License.")
	}
}

// nothingChanged says so for an archive that was refused before any change.
func nothingChanged(err error) error {
	if errors.Is(err, supportbundle.ErrArchive) || errors.Is(err, supportbundle.ErrUnsafeTarget) {
		return fmt.Errorf("%w; nothing was changed", err)
	}
	return err
}
