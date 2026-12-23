package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// A file 0.304.0 wrote still loads, and gives up what its checks never used.
func TestLoadDropsUnusedCheckSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"version":2,"healthChecks":{
		"fhir_endpoints":[{"name":"f","base_url":"https://e","auth_type":"bearer","bearer_token":"t","client_id":"c",
			"client_secret":"s","token_url":"https://t","enabled":true}],
		"sql_endpoints":[{"name":"s","driver":"mysql","host":"h","port":1,"database":"d","username":"u","password":"p",
			"ssl_mode":"disable","test_query":"q","enabled":true},
			{"name":"l","driver":"sqlite","host":"h","port":1,"database":"/x.db","enabled":true}],
		"fileshare_endpoints":[{"name":"n","protocol":"nfs","host":"h","share":"s","path":"p","username":"u","password":"p",
			"domain":"d","test_read_performance":true,"test_write_performance":true,"test_file_size_mb":1,"enabled":true}],
		"ldap_endpoints":[{"name":"d","host":"h","port":389,"use_tls":false,"start_tls":true,"base_dn":"b","bind_dn":"b",
			"bind_password":"p","search_filter":"f","enabled":true}],
		"lti_endpoints":[{"name":"l","launch_url":"https://l","consumer_key":"k","consumer_secret":"s","lti_version":"1.1",
			"client_id":"c","deployment_id":"d","platform_url":"https://p","enabled":true}],
		"opcua_endpoints":[{"name":"o","endpoint_url":"opc.tcp://o","security_mode":"None","security_policy":"None",
			"username":"u","password":"p","cert_path":"c","key_path":"k","enabled":true}]}}`), 0o600))

	cfg, err := config.Load(path)
	require.NoError(t, err)
	checks := cfg.HealthChecks
	require.Equal(t, []config.FHIREndpoint{
		{Name: "f", BaseURL: "https://e", AuthType: "bearer", BearerToken: "t", Enabled: true},
	}, checks.FHIREndpoints)
	require.Empty(t, checks.SQLEndpoints[0].Database)
	require.Equal(t, "/x.db", checks.SQLEndpoints[1].Database)

	require.NoError(t, cfg.DropCheckCredentials(path))
	file, err := os.ReadFile(path)
	require.NoError(t, err)
	for _, gone := range []string{"bearer_token", "client_secret", "bind_password", "consumer_secret", "test_query"} {
		require.NotContains(t, string(file), `"`+gone+`"`)
	}
	require.Empty(t, cfg.HealthChecks.FHIREndpoints[0].BearerToken)

	before, err := os.Stat(path)
	require.NoError(t, err)
	require.NoError(t, cfg.DropCheckCredentials(path))
	after, err := os.Stat(path)
	require.NoError(t, err)
	require.True(t, os.SameFile(before, after), "a file with nothing to remove is not rewritten")
}
