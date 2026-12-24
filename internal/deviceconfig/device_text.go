package deviceconfig

import (
	"regexp"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
)

// typedSecret is a credential with the number of its encoding in front, as
// network configurations write it: "enable secret 5 $1$...".
var typedSecret = regexp.MustCompile(`(?i)\b(password|secret|key|md5)\s+\d+\s+[^\s,;]+`)

// deviceText is what a device said, for an error. A device can quote the
// configuration line it refused, so the credentials in it are removed here,
// before the error is logged, stored or shown.
func deviceText(text string) string {
	return redact.Cause(typedSecret.ReplaceAllString(text, "${1} "+redact.Placeholder))
}
