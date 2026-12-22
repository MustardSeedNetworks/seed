// SPDX-License-Identifier: BUSL-1.1

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/polling"
)

// TestUnreadableSecretsAskToBeEnteredAgain covers every page a stored secret
// is used from. After the key is lost, as on every Windows install before
// #4384, each must say so instead of looking configured.
func TestUnreadableSecretsAskToBeEnteredAgain(t *testing.T) {
	s, db := ssoGateServerWithDB(t)
	own, err := s.config.CredentialKeyring()
	require.NoError(t, err)
	lost, err := config.LoadOrCreateKeyring(t.TempDir())
	require.NoError(t, err)

	for _, tc := range []struct {
		name    string
		keyring *config.Keyring
		want    string
	}{
		{"readable", own, "false"},
		{"key lost", lost, "true"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sealed, sealErr := tc.keyring.EncryptValue("a secret")
			require.NoError(t, sealErr)
			s.config.Alerts.Webhook = config.AlertWebhookConfig{URL: "https://hooks.example.test/", Secret: sealed}
			s.config.Alerts.Email.Password = sealed
			s.config.Alerts.Trap.Community = sealed
			s.config.Auth.SSO.Providers[0].ClientSecret = sealed
			s.config.Integrations.Meraki.APIKey = sealed
			s.config.Integrations.PaloAlto.APIKey = sealed
			s.config.Lifecycle.EoXFeed.ClientSecret = sealed
			require.NoError(t, db.DeviceCredentials().Upsert(t.Context(), &polling.Credentials{
				ID: "cred-000000000001", ClientID: "default", Name: "core", SNMPCommunityCT: sealed,
			}))

			for path, fields := range map[string][]string{
				"/settings":              {"secretNeedsReentry", "passwordNeedsReentry", "communityNeedsReentry"},
				"/sso/settings":          {"clientSecretNeedsReentry"},
				"/integrations/meraki":   {"apiKeyNeedsReentry"},
				"/integrations/paloalto": {"apiKeyNeedsReentry"},
				"/lifecycle/feed":        {"clientSecretNeedsReentry"},
				"/device-credentials":    {"needsReentry"},
			} {
				w := httptest.NewRecorder()
				s.Handler().ServeHTTP(w, authedRequest(t, s, http.MethodGet, APIVersionPrefix+path, "admin", ""))
				require.Equal(t, http.StatusOK, w.Code, "%s: %s", path, w.Body)
				for _, field := range fields {
					require.Contains(t, w.Body.String(), `"`+field+`":`+tc.want, path)
				}
			}
		})
	}
}
