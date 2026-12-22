package management_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/settings/management"
)

// #2605's four acceptance clauses as tests: a receiver an operator can set, a
// secret that never reaches config.json in plaintext or a response at all, a
// URL that can be cleared, and a URL that is refused with a reason rather than
// accepted and silently dead.

// fakeEncrypter stands in for config.Keyring. The prefix is the real one, so a
// test that asserts "the stored value is ciphertext" asserts the same shape
// production writes.
type fakeEncrypter struct{ err error }

func (f fakeEncrypter) EncryptValue(plaintext string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return "enc:v1:" + plaintext, nil
}

// countingReconfigurer records that the running webhook was told to re-read.
type countingReconfigurer struct{ calls int }

func (c *countingReconfigurer) ReconfigureAlerts() { c.calls++ }

func webhookUpdate(fields map[string]any) map[string]any {
	return map[string]any{"alerts": map[string]any{"webhook": fields}}
}

func TestUpdateStoresWebhookSecretAsCiphertext(t *testing.T) {
	cfg := config.DefaultConfig()
	reconfig := &countingReconfigurer{}
	svc := management.NewService(&fakeStore{cfg: cfg}, fakeEncrypter{}, reconfig)

	err := svc.Update(webhookUpdate(map[string]any{
		"url": "https://receiver.example.com/hook", "secret": "s3cret",
	}), "")
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got := cfg.Alerts.Webhook.URL; got != "https://receiver.example.com/hook" {
		t.Errorf("stored url = %q", got)
	}
	if got := cfg.Alerts.Webhook.Secret; got == "s3cret" || !config.IsEncrypted(got) {
		t.Errorf("stored secret = %q, want keyring ciphertext (enc: prefix)", got)
	}
	if reconfig.calls != 1 {
		t.Errorf("reconfigure called %d times, want 1 — the receiver must change "+
			"without a daemon restart", reconfig.calls)
	}
}

func TestGetNeverServesTheWebhookSecret(t *testing.T) {
	cfg := config.DefaultConfig()
	svc := management.NewService(&fakeStore{cfg: cfg}, fakeEncrypter{}, nil)
	if err := svc.Update(webhookUpdate(map[string]any{
		"url": "https://receiver.example.com/hook", "secret": "s3cret",
	}), ""); err != nil {
		t.Fatalf("Update: %v", err)
	}

	settings, _ := svc.Get()
	webhook := settings.Alerts.Webhook
	if !webhook.SecretSet {
		t.Error("secretSet = false, want true")
	}
	if webhook.URL != "https://receiver.example.com/hook" {
		t.Errorf("url = %v", webhook.URL)
	}
}

// A stored secret belongs to the destination it was entered for: whoever may
// edit the receivers cannot read it back, so they must not be able to have it
// sent to a host of their own either.
func TestUpdateTiesEachSecretToItsDestination(t *testing.T) {
	t.Parallel()
	alerts := func(receiver string, fields map[string]any) map[string]any {
		return map[string]any{"alerts": map[string]any{receiver: fields}}
	}
	setUp := map[string]map[string]any{
		"webhook": {"url": "https://hooks.example/T0/x", "secret": "s3cret"},
		"email": {
			"host": "mail.example", "username": "u", "password": "s3cret", "from": "a@example.com",
			"to": []any{"b@example.com"},
		},
		"trap": {"host": "nms.example", "community": "s3cret"},
	}
	for name, tc := range map[string]struct {
		receiver string
		edit     map[string]any
		refused  bool
	}{
		"webhook, same address respelled": {"webhook", map[string]any{"url": "HTTPS://Hooks.Example:443/T0/x/"}, false},
		"webhook, another path":           {"webhook", map[string]any{"url": "https://hooks.example/T1/x"}, true},
		"webhook, another host":           {"webhook", map[string]any{"url": "https://other.example/T0/x"}, true},
		"email, same relay respelled":     {"email", map[string]any{"host": "Mail.Example.", "port": float64(587)}, false},
		"email, another sender":           {"email", map[string]any{"from": "c@example.com"}, false},
		"email, another host":             {"email", map[string]any{"host": "other.example"}, true},
		"email, another port":             {"email", map[string]any{"port": float64(2525)}, true},
		"email, another TLS mode":         {"email", map[string]any{"tls": "tls"}, true},
		"trap, default port spelled out":  {"trap", map[string]any{"host": "NMS.example", "port": float64(162)}, false},
		"trap, another host":              {"trap", map[string]any{"host": "other.example"}, true},
		"trap, another port":              {"trap", map[string]any{"port": float64(1162)}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cfg := config.DefaultConfig()
			svc := management.NewService(&fakeStore{cfg: cfg}, fakeEncrypter{}, nil)
			require.NoError(t, svc.Update(alerts(tc.receiver, setUp[tc.receiver]), ""))
			stored := cfg.Alerts

			err := svc.Update(alerts(tc.receiver, tc.edit), "")
			sealed := cfg.Alerts.Webhook.Secret + cfg.Alerts.Email.Password + cfg.Alerts.Trap.Community
			if !tc.refused {
				require.NoError(t, err)
				require.Equal(t, "enc:v1:s3cret", sealed)
				return
			}
			require.ErrorIs(t, err, management.ErrValidation)
			require.ErrorIs(t, err, config.ErrDestinationChanged)
			require.Equal(t, stored, cfg.Alerts, "a refused save changes nothing")

			secret := map[string]string{"webhook": "secret", "email": "password", "trap": "community"}[tc.receiver]
			tc.edit[secret] = "new"
			require.NoError(t, svc.Update(alerts(tc.receiver, tc.edit), ""))
			require.Equal(t, "enc:v1:new",
				cfg.Alerts.Webhook.Secret+cfg.Alerts.Email.Password+cfg.Alerts.Trap.Community)
		})
	}
}

func TestUpdateClearingTheURLDropsTheSecretToo(t *testing.T) {
	cfg := config.DefaultConfig()
	svc := management.NewService(&fakeStore{cfg: cfg}, fakeEncrypter{}, nil)
	if err := svc.Update(webhookUpdate(map[string]any{
		"url": "https://receiver.example.com/hook", "secret": "s3cret",
	}), ""); err != nil {
		t.Fatalf("Update: %v", err)
	}

	if err := svc.Update(webhookUpdate(map[string]any{"url": ""}), ""); err != nil {
		t.Fatalf("clearing Update: %v", err)
	}
	if cfg.Alerts.Webhook != (config.AlertWebhookConfig{}) {
		t.Errorf("clearing the url left %+v; the old secret must not silently "+
			"re-arm the next time any url is set", cfg.Alerts.Webhook)
	}
}

func TestUpdateRefusesAWebhookThatCouldNeverDeliver(t *testing.T) {
	for name, fields := range map[string]map[string]any{
		"unparseable url":     {"url": "ht tp://receiver", "secret": "s3cret"},
		"not http":            {"url": "ftp://receiver.example.com/hook", "secret": "s3cret"},
		"no host":             {"url": "https:///hook", "secret": "s3cret"},
		"carries userinfo":    {"url": "https://user:pw@receiver.example.com/h", "secret": "s3cret"},
		"no secret":           {"url": "https://receiver.example.com/hook"},
		"url is not a string": {"url": 42},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := config.DefaultConfig()
			svc := management.NewService(&fakeStore{cfg: cfg}, fakeEncrypter{}, nil)
			err := svc.Update(webhookUpdate(fields), "")
			if !errors.Is(err, management.ErrValidation) {
				t.Fatalf("Update error = %v, want ErrValidation", err)
			}
			if cfg.Alerts.Webhook.URL != "" {
				t.Errorf("a refused webhook was stored: %+v", cfg.Alerts.Webhook)
			}
		})
	}
}

func TestUpdateRefusesTheSecretWithNoKeyring(t *testing.T) {
	cfg := config.DefaultConfig()
	svc := management.NewService(&fakeStore{cfg: cfg}, nil, nil)
	err := svc.Update(webhookUpdate(map[string]any{
		"url": "https://receiver.example.com/hook", "secret": "s3cret",
	}), "")
	if !errors.Is(err, management.ErrValidation) {
		t.Fatalf("Update error = %v, want ErrValidation", err)
	}
	if strings.Contains(cfg.Alerts.Webhook.Secret, "s3cret") {
		t.Error("the signing material was written in plaintext when no keyring was available")
	}
}

func TestWebhookChangeMovesTheETag(t *testing.T) {
	cfg := config.DefaultConfig()
	svc := management.NewService(&fakeStore{cfg: cfg}, fakeEncrypter{}, nil)
	_, before := svc.Get()

	if err := svc.Update(webhookUpdate(map[string]any{
		"url": "https://receiver.example.com/hook", "secret": "s3cret",
	}), ""); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if _, after := svc.Get(); after == before {
		t.Error("the ETag did not move when the webhook changed; a conditional " +
			"write to this section would be blind to a concurrent edit")
	}
}
