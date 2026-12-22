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
	"os"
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

// stripCredentials removes every credential field below value, and the user part
// of every address, and reports whether there was any.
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
			clean, changed := stripChild(child)
			typed[key] = clean
			removed = removed || changed
		}
	case []any:
		for i, child := range typed {
			clean, changed := stripChild(child)
			typed[i] = clean
			removed = removed || changed
		}
	}
	return removed
}

func stripChild(child any) (any, bool) {
	if text, isText := child.(string); isText {
		clean := CleanAddress(text)
		return clean, clean != text
	}
	return child, stripCredentials(child)
}

// DropCheckCredentials takes the credentials of health checks out of c, and out
// of its file at path if that holds any: the probes table has them, sealed.
func (c *Config) DropCheckCredentials(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read the configuration file: %w", err)
	}
	if err = c.stripChecks(); err != nil {
		return err
	}
	if len(raw) == 0 {
		return nil
	}
	var file struct {
		HealthChecks any `json:"healthChecks"`
	}
	if err = json.Unmarshal(raw, &file); err != nil {
		return fmt.Errorf("parse the configuration file: %w", err)
	}
	if !stripCredentials(file.HealthChecks) {
		return nil
	}
	return c.Save(path)
}

func (c *Config) stripChecks() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	data, err := json.Marshal(c.HealthChecks)
	if err != nil {
		return fmt.Errorf("encode the health checks: %w", err)
	}
	var document any
	if err = json.Unmarshal(data, &document); err != nil {
		return fmt.Errorf("read the health checks: %w", err)
	}
	if !stripCredentials(document) {
		return nil
	}
	if data, err = json.Marshal(document); err != nil {
		return fmt.Errorf("encode the health checks: %w", err)
	}
	var stripped HealthChecksConfig
	if err = json.Unmarshal(data, &stripped); err != nil {
		return fmt.Errorf("read the health checks: %w", err)
	}
	c.HealthChecks = stripped
	return nil
}

// AcceptProfile returns the document to store for one that came from outside.
// It holds no credential, and a receiver's secret only where the stored
// document has one for the same destination: secrets are entered in Settings,
// never through a profile.
func AcceptProfile(document, stored string) (string, error) {
	document, err := StripProfileCredentials(document)
	if err != nil {
		return "", err
	}
	kept, err := profileAlerts(stored)
	if err != nil {
		// Whatever the unreadable document held stays behind.
		kept = AlertsConfig{}
	}
	return editProfileAlerts(document, func(alerts AlertsConfig) AlertsConfig {
		return alerts.withoutSecrets().WithSecretsOf(kept)
	})
}

// ProfileForOperator returns the profile document as shown to someone who may
// edit alerting: the receivers without their secrets, sealed or not.
func ProfileForOperator(document string) (string, error) {
	return editProfileAlerts(document, AlertsConfig.withoutSecrets)
}

// ProfileForReader is ProfileForOperator for everyone else, with the webhook's
// host in place of its address.
func ProfileForReader(document string) (string, error) {
	return editProfileAlerts(document, func(alerts AlertsConfig) AlertsConfig {
		alerts = alerts.withoutSecrets()
		alerts.Webhook.URL = WebhookHost(alerts.Webhook.URL)
		return alerts
	})
}

func profileAlerts(document string) (AlertsConfig, error) {
	if strings.TrimSpace(document) == "" {
		return AlertsConfig{}, nil
	}
	var profile struct {
		Alerts AlertsConfig `json:"alerts"`
	}
	if err := json.Unmarshal([]byte(document), &profile); err != nil {
		return AlertsConfig{}, fmt.Errorf("parse profile alerts: %w", err)
	}
	return profile.Alerts, nil
}

// editProfileAlerts applies edit to the document's alerts section. A document
// without one is returned as it came.
func editProfileAlerts(document string, edit func(AlertsConfig) AlertsConfig) (string, error) {
	if strings.TrimSpace(document) == "" {
		return document, nil
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal([]byte(document), &sections); err != nil {
		return "", fmt.Errorf("parse profile settings: %w", err)
	}
	edited := false
	for key, section := range sections {
		if !strings.EqualFold(key, profileAlertsKey) {
			continue
		}
		var alerts AlertsConfig
		if err := json.Unmarshal(section, &alerts); err != nil {
			return "", fmt.Errorf("parse profile alerts: %w", err)
		}
		encoded, err := json.Marshal(edit(alerts))
		if err != nil {
			return "", fmt.Errorf("encode profile alerts: %w", err)
		}
		sections[key], edited = encoded, true
	}
	if !edited {
		return document, nil
	}
	return encodeProfile(sections)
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
