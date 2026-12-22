package main

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// TestRedactSecrets fills every place the config can hold a secret, so a
// setting the export forgets fails here.
func TestRedactSecrets(t *testing.T) {
	t.Parallel()
	const secret = "export-secret"
	cfg := &config.Config{Version: 2}
	cfg.Server.Port = 8443
	cfg.Interface.Default = "eth0"
	cfg.Auth.DefaultUsername = "admin"
	cfg.Auth.DefaultPasswordHash = secret
	cfg.Auth.SSO.Providers = []config.SSOProviderConfig{{ID: "idp", ClientSecret: secret}}
	cfg.Security.VulnerabilityScanning.NVDAPIKey = secret
	cfg.Lifecycle.EoXFeed.ClientSecret = secret
	cfg.Integrations.Meraki.APIKey = secret
	cfg.Integrations.PaloAlto.APIKey = secret
	cfg.Alerts.Webhook = config.AlertWebhookConfig{URL: "https://hooks.example/" + secret, Secret: secret}
	cfg.Alerts.Email.Password = secret
	cfg.Alerts.Trap.Community = secret
	cfg.HealthChecks = config.HealthChecksConfig{
		FHIREndpoints: []config.FHIREndpoint{
			{Name: "ehr", BaseURL: "https://ehr.example", Password: secret, BearerToken: secret, ClientSecret: secret},
		},
		SQLEndpoints:       []config.SQLEndpoint{{Password: secret}},
		FileShareEndpoints: []config.FileShareEndpoint{{Password: secret}},
		LDAPEndpoints:      []config.LDAPEndpoint{{BindPassword: secret}},
		LTIEndpoints:       []config.LTIEndpoint{{ConsumerKey: secret, ConsumerSecret: secret}},
		OPCUAEndpoints:     []config.OPCUAEndpoint{{Password: secret}},
	}
	document, err := cfg.Marshal()
	require.NoError(t, err)

	exported, err := redactSecrets(document)

	require.NoError(t, err)
	require.NotContains(t, string(exported), secret)
	var got config.Config
	require.NoError(t, json.Unmarshal(exported, &got))
	require.Equal(t, 2, got.Version)
	require.Equal(t, 8443, got.Server.Port)
	require.Equal(t, "eth0", got.Interface.Default)
	require.Equal(t, "admin", got.Auth.DefaultUsername)
	require.Equal(t, "https://ehr.example", got.HealthChecks.FHIREndpoints[0].BaseURL)
	require.Equal(t, "[REDACTED]", got.Auth.DefaultPasswordHash)
}
