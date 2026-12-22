package config

// profile_contents.go decides what a profile's JSON document may hold and what
// a reader who cannot edit alerting is shown of it. A profile document also
// arrives from outside (create, update, import), so both work on the JSON
// rather than on ProfileExportFields.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// profileAlertsKey is the section whose receivers carry their own sealed
// secrets: switching to a profile needs them, so they stay stored.
const profileAlertsKey = "alerts"

// profileCredentialKeys names every credential field a profile may not hold,
// in lower case and without underscores: those of the health checks, and the
// SNMP ones the config carried before the credential vault.
func profileCredentialKeys() []string {
	return []string{
		"username", "password", "bearertoken", "clientid", "clientsecret", "binddn", "bindpassword",
		"consumerkey", "consumersecret", "communities", "v3credentials",
	}
}

// StripProfileCredentials returns the profile document without credentials. A
// document that holds none is returned as it came.
func StripProfileCredentials(document string) (string, error) {
	if strings.TrimSpace(document) == "" {
		return document, nil
	}
	decoder := json.NewDecoder(strings.NewReader(document))
	decoder.UseNumber()
	var doc any
	if err := decoder.Decode(&doc); err != nil {
		return "", fmt.Errorf("parse profile settings: %w", err)
	}
	if doc == nil {
		return document, nil
	}
	sections, ok := doc.(map[string]any)
	if !ok {
		return "", errors.New("profile settings are not a JSON object")
	}
	removed := false
	for key, section := range sections {
		if !strings.EqualFold(key, profileAlertsKey) {
			removed = stripCredentials(section) || removed
		}
	}
	if !removed {
		return document, nil
	}
	return encodeProfile(sections)
}

func stripCredentials(value any) bool {
	removed := false
	switch typed := value.(type) {
	case map[string]any:
		for key, child := range typed {
			if slices.Contains(profileCredentialKeys(), strings.ToLower(strings.ReplaceAll(key, "_", ""))) {
				delete(typed, key)
				removed = true
				continue
			}
			removed = stripCredentials(child) || removed
		}
	case []any:
		for _, child := range typed {
			removed = stripCredentials(child) || removed
		}
	}
	return removed
}

// ProfileForReader returns the profile document as shown to someone who may
// not edit alerting: the receivers without their secrets, and the webhook's
// host in place of its address.
func ProfileForReader(document string) (string, error) {
	if strings.TrimSpace(document) == "" {
		return document, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal([]byte(document), &root); err != nil {
		return "", fmt.Errorf("parse profile settings: %w", err)
	}
	for key, section := range root {
		if !strings.EqualFold(key, profileAlertsKey) {
			continue
		}
		var alerts AlertsConfig
		if err := json.Unmarshal(section, &alerts); err != nil {
			return "", fmt.Errorf("parse profile alerts: %w", err)
		}
		alerts.Webhook = AlertWebhookConfig{URL: WebhookHost(alerts.Webhook.URL)}
		alerts.Email.Password, alerts.Trap.Community = "", ""
		shown, err := json.Marshal(alerts)
		if err != nil {
			return "", fmt.Errorf("encode profile alerts: %w", err)
		}
		root[key] = shown
	}
	return encodeProfile(root)
}

// WebhookHost reduces a webhook address to its scheme and host. The rest of the
// address is often the only thing a receiver checks, so it is a secret.
func WebhookHost(address string) string {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return (&url.URL{Scheme: parsed.Scheme, Host: parsed.Host}).String()
}

func encodeProfile(document any) (string, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(document); err != nil {
		return "", fmt.Errorf("encode profile settings: %w", err)
	}
	return strings.TrimSuffix(out.String(), "\n"), nil
}
