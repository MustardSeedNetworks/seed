package database_test

// migration_users_oidc_test.go pins what 00044 does to existing rows: local
// accounts and everything hanging off them survive the users rebuild, and an
// account from the removed google/microsoft/github providers is deleted along
// with its children rather than left orphaned.

import (
	"database/sql"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration00044DropsFixedProviderAccounts(t *testing.T) {
	t.Parallel()

	db := migrateTo(t, 43)
	ctx := t.Context()

	for _, stmt := range []string{
		`INSERT INTO users (username, password_hash, role, created_at, updated_at)
		 VALUES ('admin', 'hash', 'admin', '2026-12-14T00:00:00Z', '2026-12-14T00:00:00Z')`,
		`INSERT INTO users (username, password_hash, role, auth_provider, external_id, created_at, updated_at)
		 VALUES ('github:42', '!sso-no-password', 'viewer', 'github', '42', '2026-12-14T00:00:00Z', '2026-12-14T00:00:00Z')`,
		`INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, scope, created_at)
		 VALUES ('tok-admin', 'admin', 'ci', 'aa', 'seed_ci', 'admin', '2026-12-14T00:00:00Z')`,
		`INSERT INTO api_tokens (id, owner_username, name, token_hash, prefix, scope, created_at)
		 VALUES ('tok-gh', 'github:42', 'ci', 'bb', 'seed_gh', 'viewer', '2026-12-14T00:00:00Z')`,
	} {
		_, err := db.ExecContext(ctx, stmt)
		require.NoError(t, err)
	}

	upTo(t, db, 44)

	require.Equal(t, []string{"admin"}, queryStrings(t, db, `SELECT username FROM users ORDER BY username`))
	require.Equal(t, []string{"tok-admin"}, queryStrings(t, db, `SELECT id FROM api_tokens ORDER BY id`),
		"the local token survives; the removed account's goes with it")
	require.Empty(t, queryStrings(t, db, `SELECT "table" FROM pragma_foreign_key_check`),
		"no orphaned rows after the rebuild")

	_, err := db.ExecContext(
		ctx,
		`INSERT INTO users (username, password_hash, role, auth_provider, created_at, updated_at)
		VALUES ('oidc-x', '!sso-no-password', 'viewer', 'oidc', '2026-12-14T00:00:00Z', '2026-12-14T00:00:00Z')`,
	)
	require.Error(t, err, "an oidc account without an identity is refused")
}

// queryStrings returns the first column of every row q selects.
func queryStrings(t *testing.T, db *sql.DB, q string) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), q)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var v string
		require.NoError(t, rows.Scan(&v))
		out = append(out, v)
	}
	require.NoError(t, rows.Err())
	return out
}
