// SPDX-License-Identifier: BUSL-1.1

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/support"
)

// exec runs statements on the install's database.
func (in *opsInstall) exec(statements string) {
	in.t.Helper()
	db, err := database.Open(in.dbPath)
	require.NoError(in.t, err)
	_, err = db.Exec(in.t.Context(), statements)
	require.NoError(in.t, err)
	require.NoError(in.t, db.Close())
}

// backedUp is an install with an administrator, ann, an operator, bob, and an
// API token of each, backed up to the returned archive.
func backedUp(t *testing.T, mutate func(doc map[string]any)) (*opsInstall, string) {
	t.Helper()
	in := newOpsInstall(t, mutate)
	in.plantDatabase("ann")
	in.exec(`INSERT INTO users (username, password_hash, role, created_at, updated_at)
			VALUES ('bob', 'hash-bob', 'operator', 't0', 't0');
		INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, created_at)
			VALUES ('t1', 'ann', 'ci', 'h1', 'p', 't0'), ('t2', 'bob', 'ci', 'h2', 'p', 't0')`)
	archive := filepath.Join(t.TempDir(), "seed-backup.tar.gz")
	code, _, stderr := in.run("backup", "-o", archive)
	require.Zero(t, code, stderr)
	return in, archive
}

func TestRestoreKeepsTheStricterAccess(t *testing.T) {
	in, archive := backedUp(t, nil)
	in.exec(`UPDATE users SET is_active = 0 WHERE username = 'bob';
		INSERT INTO audit_log (action, user, timestamp) VALUES ('user.deactivated', 'ann', 't1');
		UPDATE users SET password_hash = 'hash-new' WHERE username = 'ann'`)

	code, stdout, stderr := in.run("restore", "--yes", archive)
	require.Zero(t, code, stderr)
	assert.Equal(t, "ann:hash-new:true bob:hash-bob:false", in.accounts())
	for _, want := range []string{
		"API tokens are not restored. Create new ones.",
		"stay deactivated: bob", "current password, not the backup's: ann", "  ann (admin)",
	} {
		assert.Contains(t, stdout, want)
	}
	assert.NotContains(t, stdout, "hash-")
	assert.Contains(t, stdout, "The audit log since the backup is kept.")
	assert.Equal(t, []string{"user.deactivated", "access.current_kept"}, in.auditActions())

	db, err := database.Open(in.dbPath)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var tokens int
	require.NoError(t, db.QueryRow(t.Context(), `SELECT COUNT(*) FROM api_tokens`).Scan(&tokens))
	assert.Zero(t, tokens)
	var actor string
	require.NoError(t, db.QueryRow(t.Context(),
		`SELECT user FROM audit_log WHERE action = 'access.current_kept'`).Scan(&actor))
	assert.Equal(t, "seed restore", actor)
}

// TestRestoreAsksFirst: without a yes nothing changes and no copy is made.
func TestRestoreAsksFirst(t *testing.T) {
	in, archive := backedUp(t, nil)
	in.exec(`UPDATE users SET password_hash = 'hash-new' WHERE username = 'ann'`)
	before, _ := in.read(in.dbPath)

	code, stdout, stderr := in.run("restore", archive) // no input is a no
	assert.Equal(t, 1, code)
	assert.Contains(t, stdout, "Restore this backup? [y/N]")
	assert.Contains(t, stderr, "nothing was changed")
	after, _ := in.read(in.dbPath)
	assert.Equal(t, before, after)
	left, err := filepath.Glob(filepath.Join(restoreWorkDir(layout{DBPath: in.dbPath}, archive), "*restore*"))
	require.NoError(t, err)
	assert.Empty(t, left)
}

// crash leaves the install's database as a killed Seed does: what statements
// changed is only in the log beside it.
func (in *opsInstall) crash(statements string) {
	in.t.Helper()
	db, err := database.Open(in.dbPath)
	require.NoError(in.t, err)
	_, err = db.Exec(in.t.Context(), statements)
	require.NoError(in.t, err)
	left := map[string]string{}
	for _, suffix := range []string{"", "-wal"} {
		left[suffix], _ = in.read(in.dbPath + suffix)
	}
	require.NoError(in.t, db.Close())
	require.NotEmpty(in.t, left["-wal"])
	for suffix, content := range left {
		in.writeFile(in.dbPath+suffix, content)
	}
}

// TestRestoreWithALogBeside: SQLite would apply a log to whatever database has
// its name, so the replaced one's never stays beside the restored database, and
// what is in the backup's own is restored: written back into the database when
// the audit log is carried over to it, or as the log it was.
func TestRestoreWithALogBeside(t *testing.T) {
	const later = `INSERT INTO users (username, password_hash, role, is_active, created_at, updated_at)
		VALUES ('eve', 'hash-eve', 'viewer', 1, 't1', 't1');`
	for name, tc := range map[string]struct{ inBackup, damaged bool }{
		"only the replaced database":     {},
		"the backup too":                 {inBackup: true},
		"the backup, over a damaged one": {inBackup: true, damaged: true},
	} {
		t.Run(name, func(t *testing.T) {
			in, archive := backedUp(t, nil)
			want := "ann:hash-ann:true bob:hash-bob:false"
			if tc.inBackup {
				in.crash(`INSERT INTO users (username, password_hash, role, created_at, updated_at)
					VALUES ('cat', 'hash-cat', 'viewer', 't0', 't0')`)
				archive = filepath.Join(t.TempDir(), "with-log.tar.gz")
				code, _, stderr := in.run("backup", "-o", archive)
				require.Zero(t, code, stderr)
				require.Contains(t, readTarGz(t, archive), support.EntryDatabaseWAL)
				want += " cat:hash-cat:true"
			}
			in.crash(later + `UPDATE users SET is_active = 0 WHERE username = 'bob'`)
			if tc.damaged {
				in.writeFile(in.dbPath, strings.Repeat("damaged ", 1000))
				want = "ann:hash-ann:true bob:hash-bob:true cat:hash-cat:true"
			}

			code, _, stderr := in.run("restore", "--yes", archive)
			require.Zero(t, code, stderr)
			_, logged := in.read(in.dbPath + "-wal")
			assert.Equal(t, tc.damaged, logged)
			_, indexed := in.read(in.dbPath + "-shm")
			assert.False(t, indexed)
			assert.Equal(t, want, in.accounts())
		})
	}
}

// TestRestoreOverAnUnreadableDatabase is what a restore is often for: it goes
// ahead with the backup's accounts and says they need checking.
func TestRestoreOverAnUnreadableDatabase(t *testing.T) {
	in, archive := backedUp(t, nil)
	in.writeFile(in.dbPath, strings.Repeat("damaged ", 1000))

	code, stdout, stderr := in.run("restore", "--yes", archive)
	require.Zero(t, code, stderr)
	assert.Contains(t, stdout, "WARNING: the current database cannot be read")
	assert.Contains(t, stdout, "Check every account")
	assert.Equal(t, "ann:hash-ann:true bob:hash-bob:true", in.accounts())
}

// TestSaveCurrentStateSaysWhatToDo when it cannot be saved.
func TestSaveCurrentStateSaysWhatToDo(t *testing.T) {
	in, _ := backedUp(t, nil)
	missing := filepath.Join(t.TempDir(), "no-such-disk")
	l := layout{ConfigPath: in.configPath, DBPath: filepath.Join(missing, "seed.db")}
	_, err := saveCurrentState(l, filepath.Join(missing, "backup.tar.gz"), missing)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Nothing was changed")
	assert.Contains(t, err.Error(), "make room and run this again")
}

func TestRestoreRefusesABackupWhoseDatabaseIsDamaged(t *testing.T) {
	in, _ := backedUp(t, nil)
	good, _ := in.read(in.dbPath)
	in.writeFile(in.dbPath, strings.Repeat("damaged ", 1000))
	bad := filepath.Join(t.TempDir(), "bad.tar.gz")
	code, _, stderr := in.run("backup", "-o", bad)
	require.Zero(t, code, stderr)
	in.writeFile(in.dbPath, good)

	code, _, stderr = in.run("restore", "--yes", bad)
	assert.Equal(t, 1, code)
	assert.Contains(t, stderr, "nothing was changed")
	after, _ := in.read(in.dbPath)
	assert.Equal(t, good, after)
}

func TestRestoreNamesTheSignOnProviders(t *testing.T) {
	in, archive := backedUp(t, func(doc map[string]any) {
		setPath(doc, "auth.sso.providers", []map[string]any{
			{"id": "corp", "display_name": "Corp", "enabled": true, "issuer": "https://idp.example.test/"},
			{"id": "old", "display_name": "Old", "enabled": false, "issuer": "https://old.example.test/"},
		})
	})
	code, stdout, stderr := in.run("restore", "--yes", archive)
	require.Zero(t, code, stderr)
	assert.Contains(t, stdout, "Corp (https://idp.example.test/)")
	assert.NotContains(t, stdout, "old.example.test")
}

// TestRestoreKeepsASealedTOTPSecret: no kind of copy gets the secret in
// plaintext, and the command never shows it.
func TestRestoreKeepsASealedTOTPSecret(t *testing.T) {
	for _, beforeUpgrade := range []bool{false, true} {
		t.Run(fmt.Sprintf("before an update %v", beforeUpgrade), func(t *testing.T) {
			in := newOpsInstall(t, nil)
			keyring, err := config.LoadOrCreateKeyring(filepath.Dir(in.configPath))
			require.NoError(t, err)
			sealed, err := keyring.EncryptValue("SECRET")
			require.NoError(t, err)
			in.plantDatabase("ann")
			archive := filepath.Join(t.TempDir(), "copy.tar.gz")
			file, err := os.Create(archive)
			require.NoError(t, err)
			require.NoError(t, support.Backup(file, []support.Member{{Entry: support.EntryDatabase, Path: in.dbPath}},
				support.Origin{SeedVersion: "9.9.9", BeforeUpgrade: beforeUpgrade}, time.Now()))
			require.NoError(t, file.Close())
			in.exec(`UPDATE users SET totp_enabled = 1, totp_secret = '` + sealed + `' WHERE username = 'ann'`)

			code, stdout, stderr := in.run("restore", "--yes", archive)
			require.Zero(t, code, stderr)
			assert.Equal(t, beforeUpgrade, strings.Contains(stdout, "Install the previous version"))
			assert.NotContains(t, stdout, "SECRET")
			db, err := database.Open(in.dbPath)
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			stored, enabled, err := db.GetTOTP(t.Context(), "ann")
			require.NoError(t, err)
			assert.True(t, enabled)
			opened, err := keyring.DecryptValue(stored)
			require.NoError(t, err)
			assert.Equal(t, "SECRET", opened)
		})
	}
}

// TestResealTOTPSecret: a restore also replaces the credential key, so the
// secret must open with the key that will be there afterwards.
func TestResealTOTPSecret(t *testing.T) {
	t.Setenv(keyringEnv, "")
	key := func() (string, *config.Keyring) {
		dir := t.TempDir()
		keyring, err := config.LoadOrCreateKeyring(dir)
		require.NoError(t, err)
		return filepath.Join(dir, config.KeyringFileName), keyring
	}
	currentPath, current := key()
	restoredPath, restored := key()
	sealed, err := current.EncryptValue("SECRET")
	require.NoError(t, err)
	convert := resealTOTPSecret(currentPath, restoredPath)

	got, err := convert(sealed, "")
	require.NoError(t, err)
	opened, err := restored.DecryptValue(got)
	require.NoError(t, err)
	assert.Equal(t, "SECRET", opened)

	same, err := convert(sealed, got)
	require.NoError(t, err)
	assert.Equal(t, got, same, "the same secret was reported as a change")

	plain, err := convert("PLAIN", "")
	require.NoError(t, err)
	assert.Equal(t, "PLAIN", plain, "a secret this version stores unsealed changed")

	_, err = resealTOTPSecret(filepath.Join(t.TempDir(), config.KeyringFileName), restoredPath)(sealed, "")
	assert.Error(t, err, "a missing key must not be created")
}

// TestRestoreWithoutAConfigUsesTheBackups: on a machine whose config is gone the
// database must land where the restored config says, not in the default place.
func TestRestoreWithoutAConfigUsesTheBackups(t *testing.T) {
	custom := filepath.Join(t.TempDir(), "elsewhere", "seed.db")
	in := newOpsInstall(t, func(doc map[string]any) { setPath(doc, "database.path", custom) })
	in.dbPath = custom
	in.plantDatabase("ann")
	archive := filepath.Join(t.TempDir(), "seed-backup.tar.gz")
	code, _, stderr := in.run("backup", "-o", archive)
	require.Zero(t, code, stderr)
	require.NoError(t, os.Remove(in.configPath))
	require.NoError(t, os.Remove(custom))

	code, stdout, stderr := in.run("restore", "--yes", archive)
	require.Zero(t, code, stderr)
	require.FileExists(t, custom, "the database went to the default place:\n"+stdout)
	assert.Equal(t, "ann:hash-ann:true", in.accounts())
	assert.Contains(t, stdout, custom)
}

// TestRestorePathsThatDiffer: the restored config is what Seed reads afterwards,
// so the database must be where that config has it, whichever is chosen.
func TestRestorePathsThatDiffer(t *testing.T) {
	setUp := func(t *testing.T) (*opsInstall, string, string) {
		t.Helper()
		in, archive := backedUp(t, nil)
		backupPath := in.dbPath
		in.exec(`UPDATE users SET password_hash = 'hash-new' WHERE username = 'ann'`)
		moved := filepath.Join(filepath.Dir(in.dbPath), "moved", "seed.db")
		require.NoError(t, os.MkdirAll(filepath.Dir(moved), 0o700))
		require.NoError(t, os.Rename(in.dbPath, moved))
		raw, _ := in.read(in.configPath)
		var doc map[string]any
		require.NoError(t, json.Unmarshal([]byte(raw), &doc))
		setPath(doc, "database.path", moved)
		in.writeConfig(doc)
		in.dbPath = moved
		return in, archive, backupPath
	}
	configured := func(t *testing.T, in *opsInstall) string {
		t.Helper()
		cfg, err := config.Load(in.configPath)
		require.NoError(t, err)
		return cfg.Database.Path
	}

	t.Run("not chosen", func(t *testing.T) {
		in, archive, backupPath := setUp(t)
		code, _, stderr := in.run("restore", "--yes", archive)
		assert.Equal(t, 1, code)
		for _, want := range []string{backupPath, in.dbPath, "--paths backup", "--paths machine", "Nothing was changed"} {
			assert.Contains(t, stderr, want)
		}
		assert.NoFileExists(t, backupPath)
	})
	t.Run("backup", func(t *testing.T) {
		in, archive, backupPath := setUp(t)
		code, stdout, stderr := in.run("restore", "--yes", "--paths", "backup", archive)
		require.Zero(t, code, stderr)
		assert.Contains(t, stdout, "stays there, unused")
		assert.Equal(t, backupPath, configured(t, in))
		in.dbPath = backupPath
		assert.Equal(t, "ann:hash-new:true bob:hash-bob:true", in.accounts(), "the moved database was not compared")
	})
	t.Run("machine", func(t *testing.T) {
		in, archive, backupPath := setUp(t)
		code, _, stderr := in.run("restore", "--yes", "--paths", "machine", archive)
		require.Zero(t, code, stderr)
		assert.Equal(t, in.dbPath, configured(t, in))
		assert.NoFileExists(t, backupPath)
		assert.Equal(t, "ann:hash-new:true bob:hash-bob:true", in.accounts())
	})
	t.Run("neither", func(t *testing.T) {
		in, archive, _ := setUp(t)
		code, _, stderr := in.run("restore", "--yes", "--paths", "both", archive)
		assert.Equal(t, 1, code)
		assert.Contains(t, stderr, `must be "backup" or "machine"`)
	})
}

// TestRestoreRemovesWhatAKilledOneLeft: it holds a whole database.
func TestRestoreRemovesWhatAKilledOneLeft(t *testing.T) {
	in, archive := backedUp(t, nil)
	left := filepath.Join(restoreWorkDir(layout{DBPath: in.dbPath}, archive), restoreDirPrefix+"1")
	in.writeFile(filepath.Join(left, "seed.db"), "everything")
	code, _, stderr := in.run("restore", "--yes", archive)
	require.Zero(t, code, stderr)
	assert.NoDirExists(t, left)
}

// TestStartRemovesWhatAKilledRestoreLeft: only the folders a restore makes, and
// nothing through a link.
func TestStartRemovesWhatAKilledRestoreLeft(t *testing.T) {
	in := newOpsInstall(t, nil)
	dir, outside := filepath.Dir(in.dbPath), t.TempDir()
	elsewhere := filepath.Join(outside, "seed.db")
	in.writeFile(elsewhere, "another database")
	left := filepath.Join(dir, restoreDirPrefix+"2847190")
	in.writeFile(filepath.Join(left, "seed.db"), "everything")
	kept := []string{
		filepath.Join(dir, "seed.db"),
		filepath.Join(dir, restoreDirPrefix+"mine", "file"),
		filepath.Join(dir, restoreDirPrefix+"12x", "file"),
		filepath.Join(dir, "kept"+restoreDirPrefix+"12", "file"),
		filepath.Join(dir, "folder", restoreDirPrefix+"12", "file"),
		filepath.Join(dir, restoreDirPrefix+"13"), // a file
		elsewhere,
	}
	for _, path := range kept[:len(kept)-1] {
		in.writeFile(path, "kept")
	}
	links := os.Symlink(outside, filepath.Join(dir, restoreDirPrefix+"14")) == nil &&
		os.Symlink(outside, filepath.Join(left, "link")) == nil
	require.True(t, links || runtime.GOOS == windowsOS)

	removed, err := removeRestoreLeftovers(dir)
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Base(left)}, removed)
	assert.NoDirExists(t, left)
	for _, path := range kept {
		assert.FileExists(t, path)
	}
	removed, err = removeRestoreLeftovers(filepath.Join(dir, "none"))
	require.NoError(t, err)
	assert.Empty(t, removed)
}
