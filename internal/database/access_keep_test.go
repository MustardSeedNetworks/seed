// SPDX-License-Identifier: BUSL-1.1

package database_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

// accessPair is an older copy of a database and the current one, which starts
// the same: root and alice are administrators, bob is an operator with TOTP on,
// and each has an API token and a passkey.
type accessPair struct{ older, current string }

const accessRows = `
	INSERT INTO users (id, username, password_hash, role, totp_secret, totp_enabled, created_at, updated_at) VALUES
		(1, 'root', 'hash-root', 'admin', NULL, 0, 't0', 't0'),
		(2, 'alice', 'hash-alice', 'admin', NULL, 0, 't0', 't0'),
		(3, 'bob', 'hash-bob', 'operator', 'SECRETBOB', 1, 't0', 't0');
	INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, created_at) VALUES
		('t-root', 'root', 'ci', 'h1', 'p', 't0'), ('t-alice', 'alice', 'ci', 'h2', 'p', 't0'),
		('t-bob', 'bob', 'ci', 'h3', 'p', 't0');
	INSERT INTO webauthn_credentials (user_id, credential_id, record, created_at) VALUES
		(1, x'01', x'aa', 't0'), (2, x'02', x'aa', 't0'), (3, x'03', x'aa', 't0');`

func newAccessPair(t *testing.T) accessPair {
	t.Helper()
	pair := accessPair{older: dbtest.Path(t), current: dbtest.Path(t)}
	run(t, pair.older, accessRows)
	run(t, pair.current, accessRows)
	return pair
}

func run(t *testing.T, path, statements string) {
	t.Helper()
	db, err := database.Open(path)
	require.NoError(t, err)
	_, err = db.Exec(t.Context(), statements)
	require.NoError(t, err)
	require.NoError(t, db.Close())
}

// one reads a single value as text.
func one(t *testing.T, path, query string) string {
	t.Helper()
	db, err := database.Open(path)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	var v *string
	require.NoError(t, db.QueryRow(t.Context(), query).Scan(&v))
	if v == nil {
		return "NULL"
	}
	return *v
}

func (p accessPair) keep(t *testing.T, opts database.KeepAccessOptions) database.AccessChanges {
	t.Helper()
	state, err := database.ReadAccessState(t.Context(), p.current, t.TempDir())
	require.NoError(t, err)
	opts.Actor = "test"
	changes, err := database.KeepAccess(t.Context(), p.older, state, opts)
	require.NoError(t, err)
	return changes
}

// TestKeepAccessKeepsTheStricterState: each decision made since the copy still
// holds in it, and the other accounts are as they were.
func TestKeepAccessKeepsTheStricterState(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		since string // what happened in the current database since the copy
		query string // read from the copy afterwards
		want  string
		check func(t *testing.T, c database.AccessChanges)
	}{
		{
			"revoked API token",
			`UPDATE api_tokens SET revoked_at = 't1' WHERE id = 't-alice'`,
			`SELECT group_concat(id) FROM (SELECT id FROM api_tokens WHERE revoked_at IS NULL ORDER BY id)`,
			"t-bob,t-root",
			func(t *testing.T, c database.AccessChanges) { t.Helper(); assert.Equal(t, 1, c.TokensRevoked) },
		},
		{
			"deactivated account",
			`UPDATE users SET is_active = 0 WHERE username = 'bob'`,
			`SELECT is_active || (SELECT revoked_at IS NOT NULL FROM api_tokens WHERE id = 't-bob') FROM users WHERE id = 3`,
			"01",
			func(t *testing.T, c database.AccessChanges) {
				t.Helper()
				assert.Equal(t, []string{"bob"}, c.Deactivated)
			},
		},
		{
			"deleted account",
			`DELETE FROM users WHERE username = 'bob'`,
			`SELECT is_active || (SELECT revoked_at IS NOT NULL FROM api_tokens WHERE id = 't-bob') FROM users WHERE id = 3`,
			"01",
			func(t *testing.T, c database.AccessChanges) {
				t.Helper()
				assert.Equal(t, []string{"bob"}, c.Deactivated)
			},
		},
		{
			"account made again under the same name", `DELETE FROM users WHERE username = 'bob';
				INSERT INTO users (id, username, password_hash, role, created_at, updated_at)
				VALUES (9, 'bob', 'other', 'viewer', 't1', 't1')`,
			`SELECT is_active FROM users WHERE username = 'bob'`, "0", nil,
		},
		{
			"changed password", `UPDATE users SET password_hash = 'hash-new' WHERE username = 'bob'`,
			`SELECT password_hash FROM users WHERE username = 'bob'`, "hash-new",
			func(t *testing.T, c database.AccessChanges) {
				t.Helper()
				assert.Equal(t, []string{"bob"}, c.PasswordsKept)
			},
		},
		{
			"lowered role", `UPDATE users SET role = 'viewer' WHERE username = 'alice'`,
			`SELECT role FROM users WHERE username = 'alice'`, "viewer",
			func(t *testing.T, c database.AccessChanges) {
				t.Helper()
				assert.Equal(t, []database.RoleChange{{Username: "alice", From: "admin", To: "viewer"}}, c.RolesLowered)
			},
		},
		{
			"raised role stays low", `UPDATE users SET role = 'admin' WHERE username = 'bob'`,
			`SELECT role FROM users WHERE username = 'bob'`, "operator", nil,
		},
		{
			"removed passkey", `DELETE FROM webauthn_credentials WHERE user_id = 2`,
			`SELECT group_concat(user_id) FROM (SELECT user_id FROM webauthn_credentials ORDER BY user_id)`, "1,3",
			func(t *testing.T, c database.AccessChanges) {
				t.Helper()
				assert.Equal(t, []string{"alice"}, c.PasskeysRemoved)
			},
		},
		{
			"two-factor turned off", `UPDATE users SET totp_enabled = 0, totp_secret = NULL WHERE username = 'bob'`,
			`SELECT totp_enabled || ifnull(totp_secret, '-') FROM users WHERE username = 'bob'`, "0-",
			func(t *testing.T, c database.AccessChanges) {
				t.Helper()
				assert.Equal(t, []string{"bob"}, c.TwoFactorKept)
			},
		},
		{
			"two-factor turned on", `UPDATE users SET totp_enabled = 1, totp_secret = 'NEW' WHERE username = 'alice'`,
			`SELECT totp_enabled || totp_secret FROM users WHERE username = 'alice'`, "1NEW", nil,
		},
		{
			"two-factor moved to another app", `UPDATE users SET totp_secret = 'NEW' WHERE username = 'bob'`,
			`SELECT totp_enabled || totp_secret FROM users WHERE username = 'bob'`, "1NEW", nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pair := newAccessPair(t)
			run(t, pair.current, tt.since)
			changes := pair.keep(t, database.KeepAccessOptions{})
			assert.Equal(t, tt.want, one(t, pair.older, tt.query))
			assert.Equal(t, "hash-root", one(t, pair.older, `SELECT password_hash FROM users WHERE id = 1`))
			assert.False(t, changes.NoActiveAdmin())
			if tt.check != nil {
				tt.check(t, changes)
			}
		})
	}
}

func TestKeepAccessDropsARemovedSignOnLink(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	link := `UPDATE users SET oidc_issuer = 'https://idp.example.test', external_id = 'sub-1' WHERE username = 'alice'`
	run(t, pair.older, link)

	changes := pair.keep(t, database.KeepAccessOptions{})
	assert.Equal(t, []string{"alice"}, changes.SignOnLinksRemoved)
	assert.Equal(t, "NULL", one(t, pair.older, `SELECT external_id FROM users WHERE username = 'alice'`))
	assert.Equal(t, "1", one(t, pair.older, `SELECT is_active FROM users WHERE username = 'alice'`))
}

// TestKeepAccessWithNothingNew leaves the copy as it was: no session ends, no
// audit entry is written.
func TestKeepAccessWithNothingNew(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	pair.keep(t, database.KeepAccessOptions{})
	assert.Equal(t, "3", one(t, pair.older, `SELECT SUM(token_version) FROM users`))
	assert.Equal(t, "0", one(t, pair.older, `SELECT COUNT(*) FROM audit_log`))
}

// TestKeepAccessTwice: the step can run again on its own result.
func TestKeepAccessTwice(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.current, `UPDATE users SET password_hash = 'new' WHERE id = 2;
		UPDATE users SET is_active = 0 WHERE id = 3; UPDATE api_tokens SET revoked_at = 't1' WHERE id = 't-root'`)
	pair.keep(t, database.KeepAccessOptions{})
	dump := `SELECT group_concat(username || password_hash || is_active || token_version) FROM users`
	first := one(t, pair.older, dump)

	again := pair.keep(t, database.KeepAccessOptions{})
	assert.Equal(t, first, one(t, pair.older, dump))
	assert.Zero(t, again.TokensRevoked)
	assert.Equal(t, "1", one(t, pair.older, `SELECT COUNT(*) FROM audit_log`))
}

// TestKeepAccessCarriesAdmins: when no administrator of the copy may stay, the
// current ones come along with their password and second factors.
func TestKeepAccessCarriesAdmins(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.current, `UPDATE users SET is_active = 0 WHERE role = 'admin';
		INSERT INTO users (id, username, password_hash, role, totp_secret, totp_enabled, created_at, updated_at)
			VALUES (7, 'carol', 'hash-carol', 'admin', 'SECRETCAROL', 1, 't1', 't1');
		INSERT INTO webauthn_credentials (user_id, credential_id, record, created_at) VALUES (7, x'07', x'bb', 't1')`)

	changes := pair.keep(t, database.KeepAccessOptions{})
	require.NoError(t, changes.AdminErr)
	assert.Equal(t, []string{"carol"}, changes.AdminsCarried)
	assert.False(t, changes.NoActiveAdmin())
	assert.Equal(
		t,
		"7hash-carolSECRETCAROL1",
		one(
			t,
			pair.older,
			`SELECT id || password_hash || totp_secret || is_active FROM users WHERE username = 'carol'`,
		),
	)
	assert.Equal(t, "1", one(t, pair.older, `SELECT COUNT(*) FROM webauthn_credentials WHERE user_id = 7`))
	assert.Equal(t, "0", one(t, pair.older, `SELECT SUM(is_active) FROM users WHERE username IN ('root', 'alice')`))
}

// TestKeepAccessOnAnOlderSchema: a copy from before passkeys had names keeps
// its schema and still takes the administrator with their passkey.
func TestKeepAccessOnAnOlderSchema(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.current, `UPDATE users SET is_active = 0 WHERE role = 'admin';
		INSERT INTO users (id, username, password_hash, role, created_at, updated_at)
			VALUES (7, 'carol', 'hash-carol', 'admin', 't1', 't1');
		INSERT INTO webauthn_credentials (user_id, credential_id, name, record, created_at)
			VALUES (7, x'07', 'Desk key', x'bb', 't1')`)
	state, err := database.ReadAccessState(t.Context(), pair.current, t.TempDir())
	require.NoError(t, err)
	raw, err := sql.Open("sqlite", pair.older)
	require.NoError(t, err)
	_, err = raw.ExecContext(t.Context(), `ALTER TABLE webauthn_credentials DROP COLUMN name`)
	require.NoError(t, err)
	require.NoError(t, raw.Close())

	changes, err := database.KeepAccess(t.Context(), pair.older, state, database.KeepAccessOptions{Actor: "test"})
	require.NoError(t, err)
	require.NoError(t, changes.AdminErr)
	assert.Equal(t, []string{"carol"}, changes.AdminsCarried)

	raw, err = sql.Open("sqlite", pair.older)
	require.NoError(t, err)
	defer func() { _ = raw.Close() }()
	var passkeys, nameColumns int
	require.NoError(t, raw.QueryRowContext(t.Context(), `SELECT
		(SELECT COUNT(*) FROM webauthn_credentials WHERE user_id = 7),
		(SELECT COUNT(*) FROM pragma_table_info('webauthn_credentials') WHERE name = 'name')`).
		Scan(&passkeys, &nameColumns))
	assert.Equal(t, 1, passkeys)
	assert.Zero(t, nameColumns, "the copy was migrated")
}

// TestKeepAccessCarriesAReactivatedAdmin: an administrator the copy has as
// inactive comes back when they are the only one left.
func TestKeepAccessCarriesAReactivatedAdmin(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.older, `UPDATE users SET is_active = 0, token_version = 9 WHERE id = 2`)
	run(
		t,
		pair.current,
		`UPDATE users SET is_active = 0 WHERE id = 1; UPDATE users SET password_hash = 'new' WHERE id = 2`,
	)

	changes := pair.keep(t, database.KeepAccessOptions{})
	assert.Equal(t, []string{"alice"}, changes.AdminsCarried)
	assert.Equal(
		t,
		"1new10",
		one(t, pair.older, `SELECT is_active || password_hash || token_version FROM users WHERE id = 2`),
		"a session of either database would be valid",
	)
}

// TestKeepAccessReportsAnAdminItCannotCarry: the older schema refuses the row,
// so nothing of it is kept and the caller can point at file recovery.
func TestKeepAccessReportsAnAdminItCannotCarry(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.older, `CREATE TRIGGER no_new_users BEFORE INSERT ON users BEGIN SELECT RAISE(ABORT, 'refused'); END`)
	run(t, pair.current, `UPDATE users SET is_active = 0;
		INSERT INTO users (id, username, password_hash, role, created_at, updated_at)
			VALUES (7, 'carol', 'hash-carol', 'admin', 't1', 't1')`)

	changes := pair.keep(t, database.KeepAccessOptions{})
	require.Error(t, changes.AdminErr)
	assert.True(t, changes.NoActiveAdmin())
	assert.Empty(t, changes.AdminsCarried)
	assert.Equal(t, "3", one(t, pair.older, `SELECT COUNT(*) FROM users`))
}

// TestKeepAccessWithoutACurrentState revokes every API token and leaves the
// accounts as the copy has them.
func TestKeepAccessWithoutACurrentState(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	changes, err := database.KeepAccess(t.Context(), pair.older, nil, database.KeepAccessOptions{Actor: "test"})
	require.NoError(t, err)
	assert.True(t, changes.CurrentUnreadable)
	assert.Equal(t, 3, changes.TokensRevoked)
	assert.Equal(t, "0", one(t, pair.older, `SELECT COUNT(*) FROM api_tokens WHERE revoked_at IS NULL`))
	assert.Equal(t, "3", one(t, pair.older, `SELECT SUM(is_active) FROM users`))
	assert.Equal(t, "2", one(t, pair.older, `SELECT MIN(token_version) FROM users`), "a session outlives it")
}

func TestKeepAccessCanDropEveryToken(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	pair.keep(t, database.KeepAccessOptions{DropTokens: true})
	assert.Equal(t, "0", one(t, pair.older, `SELECT COUNT(*) FROM api_tokens`))
}

// TestKeepAccessConvertsTheTOTPSecret: the caller chooses the stored form. An
// account whose secret cannot be converted must not open without one.
func TestKeepAccessConvertsTheTOTPSecret(t *testing.T) {
	t.Parallel()
	convert := func(current, _ string) (string, error) {
		if current == "BROKEN" {
			return "", errors.New("cannot open it")
		}
		return "form:" + current, nil
	}
	pair := newAccessPair(t)
	run(t, pair.current, `UPDATE users SET totp_enabled = 1, totp_secret = 'BROKEN' WHERE id = 2;
		UPDATE users SET totp_secret = 'NEW' WHERE id = 3`)

	changes := pair.keep(t, database.KeepAccessOptions{TOTPSecret: convert})
	assert.Equal(t, "form:NEW", one(t, pair.older, `SELECT totp_secret FROM users WHERE id = 3`))
	assert.Equal(t, []string{"alice"}, changes.TwoFactorUnreadable)
	assert.Equal(t, "0", one(t, pair.older, `SELECT is_active FROM users WHERE id = 2`))
}

// TestKeepAccessAudit names what was kept and holds no secret.
func TestKeepAccessAudit(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.current, `UPDATE users SET password_hash = 'hash-new', totp_secret = 'NEW' WHERE id = 3`)
	pair.keep(t, database.KeepAccessOptions{})
	entry := one(t, pair.older, `SELECT action || ' ' || user || ' ' || new_value_json FROM audit_log`)
	assert.Equal(t, `access.current_kept test {"currentPasswordKept":["bob"],"currentTwoFactorKept":["bob"]}`, entry)
	assert.Equal(t, []string{"access.current_kept"}, auditActions(t, pair.older))
}

// auditActions reads the whole log as Seed does, and checks that a release from
// before 0.308 can read it too: none of its columns may be NULL.
func auditActions(t *testing.T, path string) []string {
	t.Helper()
	assert.Equal(t, "0", one(t, path, auditNulls))
	db, err := database.Open(path)
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	entries, err := db.GetAuditLogs(t.Context(), database.AuditLogOptions{})
	require.NoError(t, err)
	actions := make([]string, 0, len(entries))
	for _, entry := range entries {
		actions = append(actions, entry.Action)
	}
	return actions
}

const auditNulls = `SELECT COUNT(*) FROM audit_log WHERE user IS NULL OR resource_type IS NULL OR resource_id IS NULL
	OR old_value_json IS NULL OR new_value_json IS NULL OR ip_address IS NULL OR user_agent IS NULL`

// TestGetAuditLogsReadsNull: releases 0.306 and 0.307 left columns NULL.
func TestGetAuditLogsReadsNull(t *testing.T) {
	t.Parallel()
	db, err := database.Open(dbtest.Path(t))
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	_, err = db.Exec(t.Context(), `INSERT INTO audit_log (action, timestamp) VALUES ('n', '2026-12-24T00:00:00Z')`)
	require.NoError(t, err)
	entries, err := db.GetAuditLogs(t.Context(), database.AuditLogOptions{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	at := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
	assert.Equal(t, database.AuditLogEntry{ID: entries[0].ID, Action: "n", Timestamp: at}, *entries[0])
}

// TestKeepAccessFillsTheAuditLog: what 0.306 and 0.307 left NULL is repaired in
// the copy, even when nothing else changes in it.
func TestKeepAccessFillsTheAuditLog(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.older, `DELETE FROM audit_log; INSERT INTO audit_log (action, timestamp) VALUES ('n', 't1')`)
	pair.keep(t, database.KeepAccessOptions{})
	assert.Equal(t, []string{"n"}, auditActions(t, pair.older))
}

// TestReadAccessStateWritesNothing: the current database is only read, a
// journal left to replay included.
func TestReadAccessStateWritesNothing(t *testing.T) {
	t.Parallel()
	path := dbtest.Path(t)
	run(t, path, accessRows)
	db, err := database.Open(path)
	require.NoError(t, err)
	_, err = db.Exec(t.Context(), `UPDATE users SET is_active = 0 WHERE id = 1`)
	require.NoError(t, err)

	// What a killed process leaves: the change is only in the -wal file.
	left := filepath.Join(t.TempDir(), "data", "seed.db")
	require.NoError(t, os.MkdirAll(filepath.Dir(left), 0o700))
	for _, suffix := range []string{"", "-wal"} {
		raw, readErr := os.ReadFile(path + suffix)
		require.NoError(t, readErr)
		require.NoError(t, os.WriteFile(left+suffix, raw, 0o600))
	}
	require.NoError(t, db.Close())
	before := listing(t, filepath.Dir(left))

	state, err := database.ReadAccessState(t.Context(), left, t.TempDir())
	require.NoError(t, err)
	assert.Equal(t, before, listing(t, filepath.Dir(left)))
	siblings, err := os.ReadDir(filepath.Dir(filepath.Dir(left)))
	require.NoError(t, err)
	assert.Len(t, siblings, 1, "the private copy was left behind")

	older := dbtest.Path(t)
	run(t, older, accessRows)
	changes, err := database.KeepAccess(t.Context(), older, state, database.KeepAccessOptions{Actor: "test"})
	require.NoError(t, err)
	assert.Equal(t, []string{"root"}, changes.Deactivated, "the change in the journal was missed")
}

func listing(t *testing.T, dir string) string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	var b strings.Builder
	for _, e := range entries {
		raw, readErr := os.ReadFile(filepath.Join(dir, e.Name()))
		require.NoError(t, readErr)
		b.WriteString(e.Name() + "=" + string(raw) + "\n")
	}
	return b.String()
}

func TestAccessStateOfAnUnusableDatabase(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	garbage := filepath.Join(dir, "seed.db")
	require.NoError(t, os.WriteFile(garbage, []byte(strings.Repeat("not a database ", 100)), 0o600))
	for _, path := range []string{garbage, filepath.Join(dir, "missing.db")} {
		_, err := database.ReadAccessState(context.Background(), path, t.TempDir())
		require.Error(t, err, path)
		_, err = database.KeepAccess(context.Background(), path, nil, database.KeepAccessOptions{})
		require.Error(t, err, path)
	}
	assert.NoFileExists(t, filepath.Join(dir, "missing.db"))
}

// TestKeepAccessAfterASecretWasErased: undoing an update that erased a secret
// gives the older version its own back, and never turns the factor off.
func TestKeepAccessAfterASecretWasErased(t *testing.T) {
	t.Parallel()
	pair := newAccessPair(t)
	run(t, pair.current, `UPDATE users SET totp_secret = NULL WHERE username = 'bob';
		UPDATE users SET totp_enabled = 1 WHERE username = 'alice'`)
	changes := pair.keep(t, database.KeepAccessOptions{})
	assert.Equal(t, []string{"alice"}, changes.TwoFactorKept)
	const factor = `SELECT totp_enabled || ':' || COALESCE(totp_secret, '') FROM users WHERE username = `
	assert.Equal(t, "1:SECRETBOB", one(t, pair.older, factor+`'bob'`))
	assert.Equal(t, "1:", one(t, pair.older, factor+`'alice'`))
}

// TestAccessFollowsNoLink: the service account could put a link where root then
// works, on the database or on a file SQLite keeps beside it.
func TestAccessFollowsNoLink(t *testing.T) {
	t.Parallel()
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		t.Run("database"+suffix, func(t *testing.T) {
			t.Parallel()
			pair := newAccessPair(t)
			target := filepath.Join(t.TempDir(), "elsewhere")
			linked := pair.older + suffix
			if suffix == "" {
				require.NoError(t, os.Rename(pair.older, target))
			} else {
				_ = os.Remove(linked)
				require.NoError(t, os.WriteFile(target, []byte("not Seed's"), 0o600))
			}
			if err := os.Symlink(target, linked); err != nil {
				t.Skipf("no links here: %v", err)
			}
			before, err := os.ReadFile(target)
			require.NoError(t, err)

			_, err = database.KeepAccess(t.Context(), pair.older, nil, database.KeepAccessOptions{})
			require.ErrorIs(t, err, database.ErrLinkedDatabase)
			_, err = database.CarryAuditLog(t.Context(), pair.older, pair.current, t.TempDir())
			require.ErrorIs(t, err, database.ErrLinkedDatabase)
			_, err = database.CarryAuditLog(t.Context(), pair.current, pair.older, t.TempDir())
			require.ErrorIs(t, err, database.ErrLinkedDatabase)
			_, err = database.ReadAccessState(t.Context(), pair.older, t.TempDir())
			require.ErrorIs(t, err, database.ErrLinkedDatabase)
			after, err := os.ReadFile(target)
			require.NoError(t, err)
			assert.Equal(t, before, after)
		})
	}
}

// TestRestoreSignsEveryoneOut: also an account in which nothing changes. A
// rollback leaves that one signed in.
func TestRestoreSignsEveryoneOut(t *testing.T) {
	t.Parallel()
	const versions = `SELECT group_concat(username || ':' || token_version, ' ') FROM (SELECT username, token_version FROM users ORDER BY id)`
	for _, restore := range []bool{true, false} {
		pair := newAccessPair(t)
		run(t, pair.current, `UPDATE users SET password_hash = 'hash-new' WHERE username = 'bob'`)
		pair.keep(t, database.KeepAccessOptions{DropTokens: restore})
		want := "root:1 alice:1 bob:2"
		if restore {
			want = "root:2 alice:2 bob:3"
		}
		assert.Equal(t, want, one(t, pair.older, versions))
	}
}
