package config

// address.go finds the user name and password in an address such as
// https://user:password@host. An address is shown to every role and named in
// logs, so it is no place for them.

import (
	"regexp"
	"strings"
)

// addressUser matches the start of an address up to the end of its user part.
var addressUser = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*://)[^/?#\s]*@`)

// CleanAddress returns an address without its user part. Any other text is
// returned as it is.
func CleanAddress(text string) string {
	if trimmed := strings.TrimSpace(text); addressUser.MatchString(trimmed) {
		return addressUser.ReplaceAllString(trimmed, "$1")
	}
	return text
}
