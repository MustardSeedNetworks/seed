// Package support holds the operator-facing diagnostics and recovery
// archives: the redacted support bundle, and backup and restore of an
// install's state.
package support

import (
	"regexp"
	"slices"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
)

// configKeys is roots' credential vocabulary plus the config key
// classes the bundle has always redacted beyond it: a bare license, private
// or hash field, and an OAuth 1 consumer key.
func configKeys() *redact.Redactor {
	return redact.New(redact.Options{Names: []string{"license", "private", "hash", "consumer_key"}})
}

var (
	// notSecretKey names where a secret lives or how long it lasts
	// ("key_file", "token_url", "token_ttl"), not the secret.
	notSecretKey = regexp.MustCompile(`(?i)(_file|_path|_dir|_url|_ttl)$`)
	// kindKey names which kind of credential an endpoint uses ("basic",
	// "oauth2"), not the credential: scrubbing those words from the log tail
	// would blank ordinary text.
	kindKey = regexp.MustCompile(`(?i)^auth_type$`)
	// sectionKey names a section of settings. Redaction is inherited, so the
	// section's own keys decide; roots removes a webhook section's URL itself.
	sectionKey = regexp.MustCompile(`(?i)^(auth|webhook)$`)
)

// IsSensitiveKey reports whether a config key names a credential.
func IsSensitiveKey(key string) bool {
	return configKeys().Key(key) && !notSecretKey.MatchString(key) &&
		!kindKey.MatchString(key) && !sectionKey.MatchString(key)
}

// RedactJSON removes every credential from a config document and returns the
// document plus the removed values, so free text elsewhere (log lines) can be
// scrubbed of the same strings.
func RedactJSON(data []byte) ([]byte, []string, error) {
	return RedactJSONExcept(data)
}

// RedactJSONExcept is [RedactJSON] for a document in which the keys in harmless
// hold no credential, whatever they are called. What stands under a credential's
// name further up is still removed.
func RedactJSONExcept(data []byte, harmless ...string) ([]byte, []string, error) {
	return configKeys().JSON(data, func(key string) bool {
		return IsSensitiveKey(key) && !slices.Contains(harmless, key)
	})
}
