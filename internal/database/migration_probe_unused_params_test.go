package database_test

// migration_probe_unused_params_test.go pins 00054: a check keeps the settings
// it uses and loses the rest and its plain text credentials.

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestMigration00054DropsUnusedCheckSettings(t *testing.T) {
	t.Parallel()

	db := migrateTo(t, 53)
	for id, row := range map[string]struct{ kind, params, want string }{
		"sql": {
			"sql", `{"driver":"mssql","port":1433,"database":"d","username":"u","password":"p","ssl_mode":"require","test_query":"q"}`,
			`{"driver":"sqlserver","port":1433}`,
		},
		"sqlite": {"sql", `{"driver":"sqlite","database":"/x.db","password":"p"}`, `{"driver":"sqlite","database":"/x.db"}`},
		"share": {
			"fileshare", `{"protocol":"smb","share":"s","path":"p","username":"u","password":"p","domain":"d",` +
				`"test_read_performance":true,"test_write_performance":true,"test_file_size_mb":10}`, `{"protocol":"smb"}`,
		},
		"ldap": {
			"ldap", `{"port":636,"use_tls":true,"start_tls":true,"base_dn":"b","bind_dn":"b","bind_password":"p","search_filter":"f"}`,
			`{"port":636,"use_tls":true}`,
		},
		"lti": {
			"lti", `{"launch_url":"https://l","consumer_key":"k","consumer_secret":"s","lti_version":"1.3","client_id":"c",` +
				`"deployment_id":"d","platform_url":"p"}`, `{"launch_url":"https://l"}`,
		},
		"opcua": {
			"opcua", `{"endpoint_url":"opc.tcp://o","security_mode":"Sign","security_policy":"None","username":"u",` +
				`"password":"p","cert_path":"c","key_path":"k"}`, `{"endpoint_url":"opc.tcp://o"}`,
		},
		"oauth": {
			"fhir", `{"auth_type":"OAuth2","username":"u","password":"p","bearer_token":"t","client_id":"c","client_secret":"s","token_url":"u"}`,
			`{"auth_type":"bearer"}`,
		},
		"basic":  {"fhir", `{"auth_type":" Basic ","username":"u","password":"p"}`, `{"auth_type":"basic"}`},
		"modbus": {"modbus", `{"port":502,"unit_id":1}`, `{"port":502,"unit_id":1}`},
	} {
		_, err := db.ExecContext(
			t.Context(),
			`INSERT INTO probes (id, client_id, kind, display_name, target, params_json,
			interval_seconds, enabled, created_at, updated_at) VALUES (?, 'default', ?, ?, 'h', ?, 60, 1,
			'2026-12-22T00:00:00Z', '2026-12-22T00:00:00Z')`,
			id,
			row.kind,
			row.want,
			row.params,
		)
		require.NoError(t, err)
	}
	_, err := db.ExecContext(
		t.Context(),
		`INSERT INTO probes (id, client_id, kind, display_name, target, interval_seconds,
		enabled, created_at, updated_at) VALUES ('bare', 'default', 'sql', '', 'h', 60, 1,
		'2026-12-22T00:00:00Z', '2026-12-22T00:00:00Z')`,
	)
	require.NoError(t, err)

	upTo(t, db, 54)

	// Each row's name is the document it should be left with.
	got := queryStrings(t, db, `SELECT params_json FROM probes WHERE id <> 'bare' ORDER BY id`)
	want := queryStrings(t, db, `SELECT display_name FROM probes WHERE id <> 'bare' ORDER BY id`)
	for i := range want {
		require.JSONEq(t, want[i], got[i])
	}
}
