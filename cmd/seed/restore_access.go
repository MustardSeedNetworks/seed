// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/support"
)

// restorePlan is a backup made ready to install: its database already carries
// the access decisions made on this machine since the backup (ADR-0038).
type restorePlan struct {
	dir string
	// removeEmpty takes back the folders the restore made and left empty.
	removeEmpty []func()
	targets     []support.Target
	// from is where this install keeps its files now, to where the restored
	// config will have Seed look for them.
	from, to layout
	// configFrom is the config to install when it is not the backup's as it is.
	configFrom string
	// hasDatabase is false for a backup without one, which changes no account.
	hasDatabase bool
	// current is what is known of the database being replaced.
	current    currentDatabase
	currentErr error
	changes    database.AccessChanges
	// beforeUpgrade says the archive is the copy from before an update, which is
	// restored to go back to the previous version.
	beforeUpgrade bool
	// auditErr is why the audit log since the backup is not carried over.
	auditErr error
	// setAside names the backup's settings files that were set aside.
	setAside []string
	// providers names the single sign-on providers the backup's config turns on.
	providers []string
}

type currentDatabase int

const (
	noCurrentDatabase currentDatabase = iota
	currentRead
	currentUnreadable
)

const restoreDirPrefix = ".seed-restore-"

// restoreDirName is what [os.MkdirTemp] makes of restoreDirPrefix.
var restoreDirName = regexp.MustCompile("^" + regexp.QuoteMeta(restoreDirPrefix) + "[0-9]+$")

// removeRestoreLeftovers removes from dir the working directories of restores that
// were killed, and returns their names. One holds a whole database, so it must not
// stay. The caller holds the instance lock, or it could be a restore's that runs.
func removeRestoreLeftovers(dir string) ([]string, error) {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	var removed []string
	var problems []error
	for _, entry := range entries {
		if !entry.IsDir() || !restoreDirName.MatchString(entry.Name()) {
			continue
		}
		if err = root.RemoveAll(entry.Name()); err != nil {
			problems = append(problems, err)
			continue
		}
		removed = append(removed, entry.Name())
	}
	return removed, errors.Join(problems...)
}

// restoreWorkDir is where a restore of archive keeps its own files: beside the
// database, where the install's owner can write. On Windows, where the command
// keeps the administrator's rights, it is beside the archive, since the service
// starts on no data directory with a file that another account can open.
func restoreWorkDir(l layout, archive string) string {
	if runtime.GOOS == windowsOS {
		return filepath.Dir(archive)
	}
	return filepath.Dir(l.DBPath)
}

// planRestore extracts the archive into a private directory under workDir and
// prepares the backup's database there. Nothing of the install changes.
func planRestore(
	ctx context.Context, l layout, workDir string, file io.ReadSeeker, choice restorePaths,
) (*restorePlan, error) {
	removeEmpty, err := makeDirs(workDir)
	if err != nil {
		removeEmpty()
		return nil, fmt.Errorf("create the data directory: %w", err)
	}
	if _, err = removeRestoreLeftovers(workDir); err != nil {
		return nil, fmt.Errorf("remove what an interrupted restore left: %w", err)
	}
	dir, err := os.MkdirTemp(workDir, restoreDirPrefix)
	if err != nil {
		removeEmpty()
		return nil, err
	}
	plan := &restorePlan{dir: dir, removeEmpty: []func(){removeEmpty}, from: l, to: l}
	if err = plan.prepare(ctx, file, choice); err != nil {
		plan.close()
		return nil, err
	}
	return plan, nil
}

func (p *restorePlan) close() {
	_ = os.RemoveAll(p.dir)
	for _, remove := range p.removeEmpty {
		remove()
	}
}

func (p *restorePlan) prepare(ctx context.Context, file io.ReadSeeker, choice restorePaths) error {
	extracted, err := support.Extract(file, p.dir)
	if err != nil {
		return err
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("rewind archive: %w", err)
	}
	p.beforeUpgrade, p.setAside = extracted.BeforeUpgrade, extracted.SetAside
	if configPath, found := extracted.Files[support.EntryConfig]; found {
		if err = p.useBackupConfig(configPath, choice); err != nil {
			return err
		}
	}
	p.targets = p.to.restoreTargets()
	for i := range p.targets {
		if p.targets[i].Entry == support.EntryConfig {
			p.targets[i].From = p.configFrom
		}
	}
	dbPath, ok := extracted.Files[support.EntryDatabase]
	if !ok {
		return nil
	}
	p.hasDatabase = true
	state, err := p.readCurrent(ctx, p.from.DBPath)
	if err != nil {
		return err
	}
	if state != nil {
		_, p.auditErr = database.CarryAuditLog(ctx, dbPath, p.from.DBPath, p.dir)
	}
	p.changes, err = database.KeepAccess(ctx, dbPath, state, database.KeepAccessOptions{
		Actor:      "seed restore",
		DropTokens: true,
		NoCurrent:  p.current == noCurrentDatabase,
		TOTPSecret: resealTOTPSecret(p.from.credentialKeyPath(), extracted.Files[support.EntryKeyring]),
	})
	if _, newer := errors.AsType[*database.NewerSchemaError](err); newer {
		return fmt.Errorf("the backup's database cannot be used: %w; nothing was changed. "+
			"Install the version that made the backup, or a later one, and restore it with that", err)
	}
	if err != nil {
		return fmt.Errorf("the backup's database cannot be used: %w; nothing was changed", err)
	}
	if err = database.RequireRoomToRestore(dbPath, filepath.Dir(p.to.DBPath)); err != nil {
		return fmt.Errorf("%w; nothing was changed", err)
	}
	return p.installPrepared(dbPath)
}

// installPrepared has the restore install the database as it was prepared. A log
// that came with it has some of the backup's rows and the access changes, so the
// two go together. The replaced database's log goes in every case.
func (p *restorePlan) installPrepared(dbPath string) error {
	logged, err := fileExists(dbPath + "-wal")
	if err != nil {
		return err
	}
	for i := range p.targets {
		switch p.targets[i].Entry {
		case support.EntryDatabase:
			p.targets[i].From = dbPath
		case support.EntryDatabaseWAL:
			p.targets[i].From, p.targets[i].Skip = dbPath+"-wal", !logged
		case support.EntryDatabaseSHM:
			p.targets[i].Skip = true
		}
	}
	return nil
}

// readCurrent reads who the database being replaced lets in. One that cannot be
// read is reported rather than refused: a damaged database is what a restore is
// often for.
func (p *restorePlan) readCurrent(ctx context.Context, path string) (*database.AccessState, error) {
	exists, err := fileExists(path)
	if err != nil || !exists {
		return nil, err
	}
	var state *database.AccessState
	state, p.currentErr = database.ReadAccessState(ctx, path, p.dir)
	if noRoom, ok := errors.AsType[*database.NoRoomError](p.currentErr); ok {
		return nil, fmt.Errorf("%w, or move the backup to a disk with room and restore it from there", noRoom)
	}
	if p.currentErr != nil {
		p.current = currentUnreadable
	} else {
		p.current = currentRead
	}
	return state, nil
}

// approve shows what the restore will do and, when it replaces a database, asks
// for a yes.
func (p *restorePlan) approve(in io.Reader, out io.Writer, assumeYes bool) error {
	if err := p.describe(out); err != nil {
		return err
	}
	if p.current == noCurrentDatabase || assumeYes {
		return nil
	}
	confirmed, err := confirm(in, out, "\nRestore this backup?")
	if err != nil {
		return err
	}
	if !confirmed {
		return errRestoreDeclined
	}
	return nil
}

const savedHoldsSecrets = "It holds this install's secrets, such as the TLS private key and the key that opens " +
	"stored passwords: keep it safe, and delete it when you no longer need it."

// install saves the current state and puts the backup in place.
func (p *restorePlan) install(archive string, file io.ReadSeeker, out io.Writer) error {
	if p.hasDatabase {
		removeEmpty, err := makeDirs(filepath.Dir(p.to.DBPath))
		p.removeEmpty = append(p.removeEmpty, removeEmpty)
		if err != nil {
			return fmt.Errorf("create the database's directory: %w", err)
		}
	}
	saved, staged := "", false
	restored, err := support.Restore(file, p.targets, p.to.keyTrust(), func() error {
		staged = true
		var saveErr error
		saved, saveErr = saveCurrentState(p.from, archive, p.dir)
		return saveErr
	})
	if err != nil {
		if staged {
			err = nothingChanged(err)
		} else {
			err = fmt.Errorf("%w; nothing was changed", err)
		}
		if saved != "" {
			err = fmt.Errorf("%w\nThe state before the restore was saved in %s. %s", err, saved, savedHoldsSecrets)
		}
		return err
	}
	if saved != "" {
		if _, err = fmt.Fprintf(out, "Kept the previous state in %s. %s\n", saved, savedHoldsSecrets); err != nil {
			return err
		}
	}
	if _, err = fmt.Fprintf(out, "Restored %d files from %s\n", len(restored), archive); err != nil {
		return err
	}
	if err = p.sayNotRestored(out, restored); err != nil {
		return err
	}
	if p.hasDatabase {
		_, err = fmt.Fprintf(out, "The database is %s\n", p.to.DBPath)
	}
	return err
}

// saveCurrentState backs the install up into [restoreWorkDir], named after
// archive, and returns where, or "" for a new machine with nothing to keep. The
// archive is written in scratch and gets its name once it is whole: with one that a
// killed restore left, an operator goes back.
func saveCurrentState(l layout, archive, scratch string) (string, error) {
	now := time.Now().UTC()
	name := strings.TrimSuffix(filepath.Base(archive), archiveSuffix)
	stem := filepath.Join(restoreWorkDir(l, archive), name+".pre-restore-"+now.Format(archiveTime))
	saved := freeArchive(stem)
	file, err := createOperatorFile(filepath.Join(scratch, "previous"+archiveSuffix), "")
	if err == nil {
		if _, err = writeBackup(l, file, now); err == nil {
			err = file.Sync()
		}
		err = file.finish(err)
	}
	if err == nil {
		err = os.Rename(file.path, saved)
	}
	if err == nil { // its name must not get lost once the files are replaced
		if err = database.SyncDir(filepath.Dir(saved)); err != nil {
			err = fmt.Errorf("it is in %s, but a power cut could lose that file: %w", saved, err)
		}
	}
	switch {
	case errors.Is(err, errNothingToBackUp):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("save the current state: %w. Nothing was changed. If the disk is full, "+
			"make room and run this again", err)
	}
	return saved, nil
}

// freeArchive is the first name after stem that nothing has: two restores within
// the second that stem names would share one.
func freeArchive(stem string) string {
	path := stem + archiveSuffix
	for number := 2; ; number++ {
		if _, err := os.Lstat(path); err != nil {
			return path
		}
		path = fmt.Sprintf("%s-%d%s", stem, number, archiveSuffix)
	}
}

// describe says who can sign in after the restore, and with what.
func (p *restorePlan) describe(out io.Writer) error {
	if !p.hasDatabase {
		_, err := fmt.Fprintln(out, "The backup holds no database. Accounts and API tokens stay as they are.")
		return err
	}
	var b strings.Builder
	fmt.Fprintln(&b, "API tokens are not restored. Create new ones.")
	fmt.Fprintln(&b, "Everyone is signed out.")
	switch p.current {
	case noCurrentDatabase:
		fmt.Fprintln(&b, "Accounts, passwords and second factors are the backup's.")
	case currentUnreadable:
		fmt.Fprintf(&b, "WARNING: the current database cannot be read (%v).\n"+
			"Accounts, passwords and second factors are the backup's: an account deactivated or a password\n"+
			"changed since then is not taken into account. Check every account after the restore.\n", p.currentErr)
	case currentRead:
		fmt.Fprintln(&b, "Accounts are the backup's, except where this machine is stricter now:")
		p.describeKept(&b)
		if p.auditErr != nil {
			fmt.Fprintf(&b, "WARNING: the audit log since the backup cannot be carried over (%v).\n", p.auditErr)
		} else {
			fmt.Fprintln(&b, "The audit log since the backup is kept.")
		}
	}
	fmt.Fprintln(&b, "\nAccounts that can sign in after the restore:")
	for _, a := range p.changes.Active {
		signOn := ""
		if a.SingleSignOn {
			signOn = ", single sign-on"
		}
		fmt.Fprintf(&b, "  %s (%s%s)\n", a.Username, a.Role, signOn)
	}
	if p.changes.NoActiveAdmin() {
		fmt.Fprintln(&b, "WARNING: none of them is an administrator. After the restore, start Seed and use "+
			"\"Forgot password?\" on the sign-in page to recover the administrator account from this machine.")
	}
	if p.from.DBPath != p.to.DBPath && p.current != noCurrentDatabase {
		fmt.Fprintf(
			&b,
			"The database goes to %s, where the backup's config has it. The one in %s stays there, unused.\n",
			p.to.DBPath,
			p.from.DBPath,
		)
	}
	if len(p.providers) > 0 {
		fmt.Fprintln(&b, "Single sign-on providers the backup turns on:")
		for _, name := range p.providers {
			fmt.Fprintf(&b, "  %s\n", name)
		}
	}
	if p.beforeUpgrade {
		fmt.Fprintln(&b, "This is the copy from before an update. Install the previous version before you start Seed: "+
			"this one would update the database again.")
	}
	_, err := io.WriteString(out, b.String())
	return err
}

func (p *restorePlan) describeKept(b *strings.Builder) {
	kept := false
	line := func(label string, names []string) {
		if len(names) > 0 {
			kept = true
			fmt.Fprintf(b, "  %s: %s\n", label, strings.Join(names, ", "))
		}
	}
	c := p.changes
	line("deactivated or deleted here, so they stay deactivated", c.Deactivated)
	line("use their current password, not the backup's", c.PasswordsKept)
	lowered := make([]string, 0, len(c.RolesLowered))
	for _, r := range c.RolesLowered {
		lowered = append(lowered, r.Username+" ("+r.To+", was "+r.From+")")
	}
	line("keep their lower role", lowered)
	line("keep their current authenticator app setting", c.TwoFactorKept)
	line("lose passkeys removed here", c.PasskeysRemoved)
	line("lose a single sign-on link removed here", c.SignOnLinksRemoved)
	line("closed because their second factor cannot be read", c.TwoFactorUnreadable)
	line("administrators added from this machine, since no other would be left", c.AdminsCarried)
	if !kept {
		fmt.Fprintln(b, "  nothing is; the backup's accounts apply as they are")
	}
}

// signOnProviders names the providers cfg turns on.
func signOnProviders(cfg *config.Config) []string {
	var names []string
	for _, p := range cfg.Auth.SSO.Providers {
		if p.Enabled {
			names = append(names, firstSet(p.DisplayName, p.ID)+" ("+p.Issuer+")")
		}
	}
	return names
}

// resealTOTPSecret returns the conversion for a restore, which also replaces
// the credential key: a secret sealed under the current key is sealed again
// under the restored one. A backup without a key leaves the current one.
func resealTOTPSecret(currentKey, restoredKey string) func(current, older string) (string, error) {
	return func(current, older string) (string, error) {
		if !config.IsEncrypted(current) {
			return current, nil
		}
		plain, err := openSecret(currentKey, current)
		if err != nil {
			return "", err
		}
		key := firstSet(restoredKey, currentKey)
		if config.IsEncrypted(older) {
			if olderPlain, olderErr := openSecret(key, older); olderErr == nil && olderPlain == plain {
				return older, nil
			}
		}
		keyring, err := loadKeyring(key)
		if err != nil {
			return "", err
		}
		return keyring.EncryptValue(plain)
	}
}

// loadKeyring reads the credential key at path. Unlike a start of Seed it never
// creates one: a new key opens nothing.
func loadKeyring(path string) (*config.Keyring, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return config.LoadOrCreateKeyring(filepath.Dir(path))
}

func openSecret(keyPath, sealed string) (string, error) {
	keyring, err := loadKeyring(keyPath)
	if err != nil {
		return "", err
	}
	return keyring.DecryptValue(sealed)
}

// confirm asks a yes-or-no question. No answer is a no.
func confirm(in io.Reader, out io.Writer, question string) (bool, error) {
	if _, err := fmt.Fprint(out, question+" [y/N]: "); err != nil {
		return false, err
	}
	answer, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return false, fmt.Errorf("read the answer: %w", err)
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}

// sayNotRestored names the settings files whose names are taken here. One of them can be
// the unfinished file of a restore that was cut off.
func (p *restorePlan) sayNotRestored(out io.Writer, restored []string) error {
	var taken []string
	for _, entry := range p.setAside {
		if !slices.Contains(restored, entry) {
			taken = append(taken, p.to.ConfigPath+strings.TrimPrefix(entry, support.EntryConfig))
		}
	}
	if len(taken) == 0 {
		return nil
	}
	_, err := fmt.Fprintf(out, "Not restored, because there are files with these names already: %s. "+
		"To get the backup's, move them away and restore again.\n", strings.Join(taken, ", "))
	return err
}
