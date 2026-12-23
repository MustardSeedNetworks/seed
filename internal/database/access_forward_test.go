// SPDX-License-Identifier: BUSL-1.1

package database_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

const forwardRows = `
	INSERT INTO users (id, username, password_hash, role, created_at, updated_at) VALUES
		(11, 'ann', 'hash-ann', 'admin', 't0', 't0'), (12, 'bea', 'hash-bea', 'operator', 't0', 't0'),
		(13, 'cat', 'hash-cat', 'viewer', 't0', 't0');
	INSERT INTO webauthn_credentials (user_id, credential_id, record, created_at) VALUES (12, x'12', x'00', 't0');
	INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, created_at) VALUES
		('t1', 'ann', 'n', 'f1', 'p', 't0'), ('t2', 'ann', 'n', 'f2', 'p', 't0');`

// sinceUpdate is what changed on the newer release before the rollback: a
// role raised, a password changed, an account and a token added.
const sinceUpdate = `UPDATE users SET role = 'operator' WHERE username = 'cat';
	UPDATE users SET password_hash = 'hash-bea2' WHERE username = 'bea';
	INSERT INTO users (id, username, password_hash, role, created_at, updated_at)
		VALUES (14, 'dan', 'hash-dan', 'admin', 't1', 't1');
	INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, created_at)
		VALUES ('t3', 'dan', 'n', 'f3', 'p', 't1');`

const forwardAccounts = `SELECT group_concat(username || ':' || password_hash || ':' || role || ':' || is_active || ':' ||
	totp_enabled || ':' || (SELECT COUNT(*) FROM webauthn_credentials c WHERE c.user_id = u.id), ' ')
	FROM users u WHERE id > 10`

func TestForwardAccess(t *testing.T) {
	t.Parallel()
	const (
		ann = "ann:hash-ann:admin:1:0:0"
		bea = "bea:hash-bea2:operator:1:0:1"
		cat = "cat:hash-cat:operator:1:0:0"
		dan = "dan:hash-dan:admin:1:0:0"
	)
	tests := []struct {
		name, whileOlder string
		want             string
		accounts         []string
		tokens           string
	}{
		{"nothing changed", ``, ann + " " + bea + " " + cat + " " + dan, nil, "t1,t2,t3"},
		{
			"password", `UPDATE users SET password_hash = 'hash-ann3' WHERE username = 'ann'`,
			"ann:hash-ann3:admin:1:0:0 " + bea + " " + cat + " " + dan,
			[]string{"ann"},
			"t1,t2,t3",
		},
		{
			"role raised", `UPDATE users SET role = 'admin' WHERE username = 'cat'`,
			ann + " " + bea + " cat:hash-cat:admin:1:0:0 " + dan,
			[]string{"cat"},
			"t1,t2,t3",
		},
		{
			"deactivated", `UPDATE users SET is_active = 0 WHERE username = 'bea'`,
			ann + " bea:hash-bea2:operator:0:0:1 " + cat + " " + dan,
			[]string{"bea"},
			"t1,t2,t3",
		},
		{
			"deleted", `DELETE FROM users WHERE username = 'cat'`,
			ann + " " + bea + " cat:hash-cat:operator:0:0:0 " + dan,
			[]string{"cat"},
			"t1,t2,t3",
		},
		{
			"two-factor on", `UPDATE users SET totp_enabled = 1, totp_secret = 'S' WHERE username = 'ann'`,
			"ann:hash-ann:admin:1:1:0 " + bea + " " + cat + " " + dan,
			[]string{"ann"},
			"t1,t2,t3",
		},
		{
			"passkey removed", `DELETE FROM webauthn_credentials WHERE user_id = 12`,
			ann + " bea:hash-bea2:operator:1:0:0 " + cat + " " + dan,
			[]string{"bea"},
			"t1,t2,t3",
		},
		{
			"passkey added", `INSERT INTO webauthn_credentials (user_id, credential_id, record, created_at)
				VALUES (11, x'aa', x'00', 't2')`,
			"ann:hash-ann:admin:1:0:1 " + bea + " " + cat + " " + dan,
			[]string{"ann"},
			"t1,t2,t3",
		},
		{
			"token revoked", `UPDATE api_tokens SET revoked_at = 't2' WHERE id = 't1'`,
			ann + " " + bea + " " + cat + " " + dan, nil, "t2,t3",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			pair := newAccessPair(t) // the copy from before the update, and the newer state
			run(t, pair.older, forwardRows)
			run(t, pair.current, forwardRows+sinceUpdate)
			restored := pair.older + ".restored"
			raw, err := os.ReadFile(pair.older)
			require.NoError(t, err)
			require.NoError(t, os.WriteFile(restored, raw, 0o600))
			pair.keep(t, database.KeepAccessOptions{}) // the rollback
			run(t, pair.older, tt.whileOlder+`;`)

			forward := func() database.ForwardChanges {
				changes, forwardErr := database.ForwardAccess(t.Context(), pair.current, database.ForwardAccessOptions{
					Older: pair.older, Restored: restored, Keep: database.KeepAccessOptions{Actor: "test"},
					WorkDir: t.TempDir(),
				})
				require.NoError(t, forwardErr)
				return changes
			}
			changes := forward()
			assert.Equal(t, tt.accounts, changes.Accounts)
			assert.Equal(t, tt.want, one(t, pair.current, forwardAccounts))
			assert.Equal(t, tt.tokens, one(
				t,
				pair.current,
				`SELECT group_concat(id) FROM (SELECT id FROM api_tokens WHERE revoked_at IS NULL AND id IN ('t1','t2','t3') ORDER BY id)`,
			))
			entries := "1"
			if tt.whileOlder == "" {
				entries = "0"
			}
			assert.Equal(t, entries, one(t, pair.current,
				`SELECT COUNT(*) FROM audit_log WHERE action = 'access.changes_kept'`))
			after, err := os.ReadFile(restored)
			require.NoError(t, err)
			assert.Equal(t, raw, after, "the restored copy was changed")
		})
	}
}
