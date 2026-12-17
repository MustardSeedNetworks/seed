package database_test

// migration_users_username_rule_test.go pins 00046: the users rebuild keeps
// existing accounts and their children, and the CHECK now admits any 1 to 64
// character name, as credstore.ValidateUsername does.

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration00046AdmitsFoundationUsernames(t *testing.T) {
	t.Parallel()

	db := migrateTo(t, 45)
	ctx := t.Context()

	for _, stmt := range []string{
		`INSERT INTO users (username, password_hash, role, created_at, updated_at)
		 VALUES ('admin', 'hash', 'admin', '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`,
		`INSERT INTO users (username, password_hash, role, auth_provider, oidc_issuer, external_id,
		 created_at, updated_at)
		 VALUES ('sso-user', '!sso-no-password', 'viewer', 'oidc', 'https://idp.example', 'sub-1',
		 '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`,
		`INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, scope, created_at)
		 VALUES ('tok-admin', 'admin', 'ci', 'aa', 'seed_ci', 'admin', '2026-12-17T00:00:00Z')`,
	} {
		_, err := db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}
	_, err := db.ExecContext(ctx, `INSERT INTO users (username, password_hash, role, created_at, updated_at)
		VALUES ('x', 'hash', 'viewer', '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`)
	require.Error(t, err, "00045's CHECK refuses a one-character name")

	upTo(t, db, 46)

	require.Equal(t, []string{"admin", "sso-user"}, queryStrings(t, db, `SELECT username FROM users ORDER BY username`))
	require.Equal(t, []string{"https://idp.example"},
		queryStrings(t, db, `SELECT oidc_issuer FROM users WHERE external_id = 'sub-1'`),
		"the linked identity survives the rebuild")
	require.Equal(t, []string{"tok-admin"}, queryStrings(t, db, `SELECT id FROM api_tokens ORDER BY id`))
	require.Empty(t, queryStrings(t, db, `SELECT "table" FROM pragma_foreign_key_check`),
		"no orphaned rows after the rebuild")

	for _, name := range []string{"x", "ops@example.com"} {
		_, err = db.ExecContext(ctx, `INSERT INTO users (username, password_hash, role, created_at, updated_at)
			VALUES (?, 'hash', 'viewer', '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`, name)
		require.NoError(t, err, name)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO users (username, password_hash, role, created_at, updated_at)
		VALUES ('', 'hash', 'viewer', '2026-12-17T00:00:00Z', '2026-12-17T00:00:00Z')`)
	require.Error(t, err, "an empty name is still refused")
}
