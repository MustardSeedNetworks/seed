package deviceconfig

import (
	"regexp"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
)

// How network configurations write a credential.
var (
	// markedSecret has the number of its encoding, a quotation mark or a $ in
	// front: enable secret 5 $1$..., encrypted-password "$6$...".
	markedSecret = regexp.MustCompile(`(?i)([\w-]*(?:password|secret|key|md5)(?:\s+(?:ascii-text|hexadecimal))?)\s+` +
		`(?:\d+\s+[^\s,;]+|"[^"\n]*"?|'[^'\n]*'?|\$[^\s,;]+)`)
	// serverKey is a key that nothing marks, after a command that takes one.
	serverKey = regexp.MustCompile(`(?i)\b((?:tacacs|radius)-server\b[^\n;]*?\skey|key-string)\s+[^\s,;]+`)
	// spokenSecret is a name with one word after it, which ordinary messages have
	// too: "password required".
	spokenSecret = regexp.MustCompile(`(?i)\b(community|password|passphrase|secret|token|api[_-]?key)(\s+)([^\s,;:]+)`)
)

// ordinaryWords follow the name of a credential in a message. Any other word is
// taken for the credential.
func ordinaryWords() []string {
	return []string{
		"required", "is", "must", "not", "cannot", "too", "incorrect", "invalid", "wrong", "mismatch", "expired",
		"failed", "authentication", "length",
	}
}

// deviceText is what a device said, for an error. A device can quote the
// configuration line it refused, so the credentials in it are removed here,
// before the error is logged, stored or shown.
func deviceText(text string) string {
	text = markedSecret.ReplaceAllString(text, "${1} "+redact.Placeholder)
	text = serverKey.ReplaceAllString(text, "${1} "+redact.Placeholder)
	text = spokenSecret.ReplaceAllStringFunc(text, func(match string) string {
		parts := spokenSecret.FindStringSubmatch(match)
		if slices.Contains(ordinaryWords(), strings.ToLower(strings.TrimRight(parts[3], ".!)"))) {
			return match
		}
		return parts[1] + parts[2] + redact.Placeholder
	})
	return redact.String(text)
}
