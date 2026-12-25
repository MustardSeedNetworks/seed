package database

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/redact"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// auditedAsSet stands for a value of which an entry says only that there is one.
const auditedAsSet = "set"

// revokedCount is the field of [AccessChanges] and [ForwardChanges] that counts
// API tokens. Its name alone would have the number hidden like a token.
const revokedCount = "apiTokensRevoked"

var (
	addressStart = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://`)

	// userBeforeHost is what stands before a host with no scheme. A password can
	// hold a space, so it runs to the last @. An email address has no colon, and in
	// a sentence a space follows it.
	userBeforeHost = regexp.MustCompile(`(?s)[^\s:]*:\S.*@(\S)`)

	// partsAfterPath are the query and fragment of an address, with or without a
	// scheme. A dot, colon or slash before them tells one from a name such as
	// "Rack#3".
	partsAfterPath = regexp.MustCompile(`([^\s"'?#]*[\w\]][.:/][^\s"'?#]*)[?#][^\s"']+`)

	// encodedAddress is an address that is a parameter of another one.
	encodedAddress = regexp.MustCompile(`(?i)%3a%2f%2f[^\s"'&]*`)
)

// cleanAuditValue returns the value of an audit entry without what can be a
// secret. Everything written to the audit log goes through it, and everything
// read from it, since older releases kept more. It goes by the names of the
// fields and not by the action, so a new action needs nothing here. Of a value
// that cannot be read, nothing is kept if it may hold an address.
func cleanAuditValue(value string) string {
	if value == "" {
		return ""
	}
	mayHoldAddress := strings.Contains(value, "://") || strings.Contains(value, "@")
	object := strings.HasPrefix(strings.TrimSpace(value), "{")
	if mayHoldAddress && !object || !json.Valid([]byte(value)) {
		if mayHoldAddress {
			return `"` + removedByUpgrade + `"`
		}
		return value
	}
	return cleanAuditJSON(value, "")
}

// cleanAuditField returns the text of the field without what can be a secret.
func cleanAuditField(field, text string) string {
	name := plainName(strings.ReplaceAll(field, ".", ""))
	switch {
	case strings.HasSuffix(name, "webhookurl"),
		strings.Contains(name, "webhook") && strings.Contains(text, "/"),
		strings.HasSuffix(field, ".source") && strings.Contains(text, "://"):
		// The rest of the address can be all that a receiver or a mirror checks.
		return config.WebhookHost(text)
	case strings.HasSuffix(name, "emailusername") && text != "":
		// With some mail providers it is the API token.
		return auditedAsSet
	default:
		return cleanAuditText(text)
	}
}

func plainName(name string) string {
	return strings.ToLower(strings.NewReplacer("_", "", "-", "").Replace(name))
}

// holdsCredential reports whether a field is a secret by its name. The settings
// that are audited leave these fields empty; this is for the one that does not.
func holdsCredential(name string) bool {
	name = plainName(name)
	return slices.ContainsFunc([]string{
		"password", "passphrase", "secret", "token", "credential", "community", "communities", "psk",
		"pwd", "passwd", "cookie", "jwt", "bearer", "authorization", "dsn", "connectionstring",
		"accesskey", "apikey", "authkey", "clientkey", "encryptionkey", "masterkey", "privkey", "privatekey",
		"routingkey", "secretkey", "sessionkey", "sharedkey", "signingkey",
	}, func(ending string) bool {
		return strings.HasSuffix(strings.TrimSuffix(name, "s"), strings.TrimSuffix(ending, "s"))
	})
}

// saysOnlyWhether reports whether a value in JSON holds nothing, or only a yes or
// no, so that it is no secret under any name.
func saysOnlyWhether(value string) bool {
	switch value {
	case "null", "true", "false", `""`:
		return true
	default:
		return strings.Trim(value, "[]{} \t\r\n") == ""
	}
}

// cleanAuditText takes the user part, query and fragment out of an address. The
// rest of it, and any other text, says what was changed.
func cleanAuditText(text string) string {
	address := len(text)
	if at := addressStart.FindStringIndex(text); at != nil {
		address = at[0]
	}
	before := userBeforeHost.ReplaceAllString(text[:address], redact.Placeholder+"@$1")
	text = partsAfterPath.ReplaceAllString(before+config.CleanText(text[address:]), "$1")
	return encodedAddress.ReplaceAllString(text, redact.Placeholder)
}

// cleanAuditJSON returns value, which is valid JSON, with every field cleaned.
// Nothing else changes, not even the spacing. field is where value stands, as in
// ".alerts.email.to"; the entries of an array share their array's.
func cleanAuditJSON(value, field string) string {
	decoder := json.NewDecoder(strings.NewReader(value))
	opening, err := decoder.Token()
	if err != nil {
		return value
	}
	if text, isText := opening.(string); isText {
		return cleanJSONText(value, text, cleanAuditField(field, text))
	}
	if opening != json.Delim('{') && opening != json.Delim('[') {
		return value
	}
	var out strings.Builder
	copied := 0
	for decoder.More() {
		inner, secret := field, false
		if opening == json.Delim('{') {
			token, nameErr := decoder.Token()
			if nameErr != nil {
				return value
			}
			name, _ := token.(string)
			end := int(decoder.InputOffset())
			start := copied + strings.IndexByte(value[copied:end], '"')
			out.WriteString(value[copied:start])
			out.WriteString(cleanJSONText(value[start:end], name, cleanAuditField(field, name)))
			copied = end
			inner, secret = field+"."+name, holdsCredential(name)
		}
		var element json.RawMessage
		if err = decoder.Decode(&element); err != nil {
			return value
		}
		end := int(decoder.InputOffset())
		out.WriteString(value[copied : end-len(element)])
		if secret && !saysOnlyWhether(string(element)) {
			out.WriteString(`"` + auditedAsSet + `"`)
		} else {
			out.WriteString(cleanAuditJSON(string(element), inner))
		}
		copied = end
	}
	return out.String() + value[copied:]
}

// onlyNumbersUnder reports whether every field called name in a decoded value
// holds a number, so that none of them can hold a token.
func onlyNumbersUnder(name string, value any) bool {
	switch v := value.(type) {
	case map[string]any:
		for key, inner := range v {
			if _, isNumber := inner.(json.Number); key == name && !isNumber || !onlyNumbersUnder(name, inner) {
				return false
			}
		}
	case []any:
		return !slices.ContainsFunc(v, func(inner any) bool { return !onlyNumbersUnder(name, inner) })
	}
	return true
}

func cleanJSONText(written, text, cleaned string) string {
	if text == cleaned {
		return written
	}
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return `"` + removedByUpgrade + `"`
	}
	return string(encoded)
}
