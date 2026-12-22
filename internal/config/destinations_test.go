package config_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

func TestSameURL(t *testing.T) {
	t.Parallel()
	const stored = "https://api.example/v1"
	for other, same := range map[string]bool{
		"HTTPS://API.example.:443/v1/": true,
		"http://api.example/v1":        false,
		"https://api.example:8443/v1":  false,
		"https://api.example/V1":       false,
		"https://api.example/v1?a=1":   false,
		"https://api.example.org/v1":   false,
		"":                             false,
		"://bad":                       false,
	} {
		require.Equal(t, same, config.SameURL(stored, other), other)
	}
	require.True(t, config.SameURL(stored, " "+stored+" "), "surrounding spaces")
}

func TestAcceptProfile(t *testing.T) {
	t.Parallel()
	const stored = `{"alerts":{"webhook":{"url":"https://hooks.example/a","secret":"enc:v1:hook"},` +
		`"email":{"host":"mail.example","username":"u","password":"enc:v1:mail"},` +
		`"trap":{"host":"nms.example","community":"enc:v1:trap"}}}`
	accepted := func(document, stored string) config.AlertsConfig {
		t.Helper()
		got, err := config.AcceptProfile(document, stored)
		require.NoError(t, err)
		cfg := config.DefaultConfig()
		require.NoError(t, cfg.ApplyProfileJSON(got))
		return cfg.Alerts
	}

	shown, err := config.ProfileForOperator(stored)
	require.NoError(t, err)
	require.NotContains(t, shown, "enc:")
	kept := accepted(shown, stored)
	require.Equal(t, "enc:v1:hook", kept.Webhook.Secret, "saving what was shown loses nothing")
	require.Equal(t, "enc:v1:mail", kept.Email.Password)
	require.Equal(t, "enc:v1:trap", kept.Trap.Community)

	moved := accepted(`{"alerts":{"webhook":{"url":"https://other.example/a","secret":"enc:v1:mail"},`+
		`"email":{"host":"mail.example","port":2525,"username":"u"},`+
		`"trap":{"host":"other.example","community":"enc:v1:mail"}}}`, stored)
	require.Empty(t, moved.Webhook.Secret+moved.Email.Password+moved.Trap.Community)

	fresh := accepted(stored, "")
	require.Empty(t, fresh.Webhook.Secret+fresh.Email.Password+fresh.Trap.Community, "an import brings no secret")
	require.Empty(t, accepted(stored, "{").Webhook.Secret, "an unreadable stored profile gives none")
}

func TestSwitchingProfilesKeepsTheSecretOfAnUnchangedReceiver(t *testing.T) {
	t.Parallel()
	cfg := config.DefaultConfig()
	cfg.Alerts.Trap = config.AlertTrapConfig{Host: "nms.example", Community: "enc:v1:trap"}

	require.NoError(t, cfg.ApplyProfileJSON(`{"alerts":{"trap":{"host":"nms.example","port":162}}}`))
	require.Equal(t, "enc:v1:trap", cfg.Alerts.Trap.Community)
	require.NoError(t, cfg.ApplyProfileJSON(`{"alerts":{"trap":{"host":"other.example"}}}`))
	require.Empty(t, cfg.Alerts.Trap.Community)
}

func TestEncryptValueRefusesACiphertext(t *testing.T) {
	t.Parallel()
	keyring, err := config.LoadOrCreateKeyring(t.TempDir())
	require.NoError(t, err)
	sealed, err := keyring.EncryptValue("s3cret")
	require.NoError(t, err)

	_, err = keyring.EncryptValue(sealed)
	require.ErrorIs(t, err, config.ErrSealedInput)

	literal, err := keyring.EncryptValue("enc:not-a-ciphertext")
	require.NoError(t, err)
	opened, err := keyring.DecryptValue(literal)
	require.NoError(t, err)
	require.Equal(t, "enc:not-a-ciphertext", opened)
}
