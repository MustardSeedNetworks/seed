package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestStripProfileCredentials(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ in, want string }{
		"every check credential": {
			in: `{"healthChecks":{"fhir_endpoints":[{"name":"f","base_url":"https://ehr","auth_type":"basic",` +
				`"username":"u","password":"p","bearer_token":"b","client_id":"c","client_secret":"s","token_url":"https://t"}],` +
				`"ldap_endpoints":[{"host":"dc","bind_dn":"cn=x","bind_password":"p"}],` +
				`"lti_endpoints":[{"consumer_key":"k","consumer_secret":"s","enabled":true}]}}`,
			want: `{"healthChecks":{"fhir_endpoints":[{"auth_type":"basic","base_url":"https://ehr","name":"f",` +
				`"token_url":"https://t"}],"ldap_endpoints":[{"host":"dc"}],"lti_endpoints":[{"enabled":true}]}}`,
		},
		"SNMP from before the vault": {
			in:   `{"snmp":{"port":161,"communities":["c"],"v3_credentials":[{"auth_password":"a"}]}}`,
			want: `{"snmp":{"port":161}}`,
		},
		"the web app's spelling, at any depth": {
			in:   `{"settings":{"snmp":{"Communities":["c"],"v3Credentials":[]},"x":[{"bindPassword":"p"}]}}`,
			want: `{"settings":{"snmp":{},"x":[{}]}}`,
		},
		"receiver secrets stay":      {in: `{"alerts":{"email":{"password":"enc:v1:x"}}}`, want: `{"alerts":{"email":{"password":"enc:v1:x"}}}`},
		"nothing to remove, as sent": {in: `{ "z": 1.0, "a": 12345678901234567890 }`, want: `{ "z": 1.0, "a": 12345678901234567890 }`},
		"numbers keep their digits":  {in: `{"n":12345678901234567890,"password":"p"}`, want: `{"n":12345678901234567890}`},
		"null":                       {in: "null", want: "null"},
		"empty":                      {in: "", want: ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if name == "numbers keep their digits" {
				tc.in, tc.want = `{"s":`+tc.in+`}`, `{"s":`+tc.want+`}`
			}
			got, err := config.StripProfileCredentials(tc.in)
			require.NoError(t, err)
			require.Equal(t, tc.want, got)
		})
	}
	for _, bad := range []string{`{"snmp":`, `["password"]`} {
		_, err := config.StripProfileCredentials(bad)
		require.Error(t, err, bad)
	}
}

func TestProfileForReader(t *testing.T) {
	t.Parallel()
	got, err := config.ProfileForReader(
		`{"dns":{"x":1},"alerts":{"webhook":{"url":"https://hooks.example/T0/token?k=v","secret":"enc:v1:a"},` +
			`"email":{"host":"mail","username":"u","password":"enc:v1:b"},"trap":{"host":"nms","community":"enc:v1:c"}}}`,
	)
	require.NoError(t, err)
	require.JSONEq(t, `{"dns":{"x":1},"alerts":{"webhook":{"url":"https://hooks.example","secret":""},
		"email":{"host":"mail","port":0,"tls":"","username":"u","password":"","from":""},
		"syslog":{"host":"","port":0,"transport":""},"trap":{"host":"nms","port":0,"community":""}}}`, got)

	_, err = config.ProfileForReader(`{"alerts":"x"}`)
	require.Error(t, err)
}

func TestWebhookHost(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"":                                   "",
		"https://hooks.example:8443/a/b?t=1": "https://hooks.example:8443",
		"http://u:p@hooks.example/x":         "http://hooks.example",
		"://bad":                             "",
	} {
		require.Equal(t, want, config.WebhookHost(in), in)
	}
}
