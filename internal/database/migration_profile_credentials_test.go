package database_test

// migration_profile_credentials_test.go pins 00052: no profile keeps a
// credential, active or not, whichever version wrote it, and the rest of each
// document stays as it was.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/database"
)

func TestMigration00052RemovesProfileCredentials(t *testing.T) {
	t.Parallel()

	db := migrateTo(t, 51)
	ctx := t.Context()
	rows := map[string]string{
		// As 0.304.0 writes it.
		"active": `{"healthChecks":{"sql_endpoints":[{"name":"s","port":5432,"username":"gone","password":"gone"},` +
			`{"name":"t","password":"gone"}],"ldap_endpoints":[{"bind_dn":"gone","bind_password":"gone"}],` +
			`"fhir_endpoints":[{"auth_type":"oauth2","bearer_token":"gone","client_id":"gone","client_secret":"gone"}],` +
			`"lti_endpoints":[{"consumer_key":"gone","consumer_secret":"gone"}],"run_iperf":true},` +
			`"alerts":{"email":{"username":"kept","password":"enc:v1:kept"}}}`,
		// As versions before 0.214.37 wrote it.
		"inactive": `{"snmp":{"communities":["gone"],"v3_credentials":[{"name":"v","username":"gone",` +
			`"auth_password":"gone","priv_password":"gone"}],"port":161}}`,
		"web app": `{"settings":{"snmp":{"v3Credentials":[{"authPassword":"gone"}],"retries":2}}}`,
		"clean":   `{ "dns": {"servers": []} }`,
		"broken":  `{"dns":`,
	}
	for name, doc := range rows {
		_, err := db.ExecContext(ctx, `INSERT INTO profiles (id, name, config_json, is_default, created_at, updated_at)
			VALUES (?, ?, ?, 0, '2026-12-22T00:00:00Z', '2026-12-22T00:00:00Z')`, name, name, doc)
		require.NoError(t, err)
	}

	upTo(t, db, 52)

	doc := func(id string) string {
		return queryStrings(t, db, `SELECT config_json FROM profiles WHERE id = '`+id+`'`)[0]
	}
	require.JSONEq(t, `{"healthChecks":{"sql_endpoints":[{"name":"s","port":5432},{"name":"t"}],"ldap_endpoints":[{}],
		"fhir_endpoints":[{"auth_type":"oauth2"}],"lti_endpoints":[{}],"run_iperf":true},
		"alerts":{"email":{"username":"kept","password":"enc:v1:kept"}}}`, doc("active"))
	require.JSONEq(t, `{"snmp":{"port":161}}`, doc("inactive"))
	require.JSONEq(t, `{"settings":{"snmp":{"retries":2}}}`, doc("web app"))
	require.Equal(t, rows["clean"], doc("clean"))
	require.Equal(t, rows["broken"], doc("broken"))
	require.Equal(t, []string{"active", "inactive", "web app"},
		queryStrings(t, db, `SELECT id FROM profiles WHERE row_version = 2 ORDER BY id`),
		"an edit based on the old document is refused")
}

func TestOpenOverwritesTheRemovedProfileCredentials(t *testing.T) {
	t.Parallel()

	raw := migrateTo(t, 51)
	path := queryStrings(t, raw, `SELECT file FROM pragma_database_list WHERE name = 'main'`)[0]
	_, err := raw.ExecContext(
		t.Context(),
		`INSERT INTO profiles (id, name, config_json, is_default, created_at, updated_at)
		VALUES ('p', 'p', '{"snmp":{"communities":["old-community"]}}', 0, '2026-12-22T00:00:00Z', '2026-12-22T00:00:00Z')`,
	)
	require.NoError(t, err)
	require.NoError(t, raw.Close())
	before, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Contains(t, string(before), "old-community")

	db, err := database.Open(path)
	require.NoError(t, err)
	require.NoError(t, db.Close())

	files, err := filepath.Glob(path + "*")
	require.NoError(t, err)
	for _, name := range files {
		if strings.Contains(name, ".before-upgrade-") {
			continue // the way back keeps the database as it was
		}
		after, readErr := os.ReadFile(name)
		require.NoError(t, readErr)
		require.NotContains(t, string(after), "old-community", name)
	}
}
