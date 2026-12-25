// Package tokenshape says what a Seed API token looks like. It is apart from
// package tokens, which logs, so that the logger can find a token in text.
package tokenshape

import "regexp"

// Prefix is the fixed prefix on every Seed-issued token. It tells an API token
// from a JWT or other Bearer value.
const Prefix = "sd_pat_"

// Shape finds a whole token in text. The prefix that names a token in a list is
// shorter, so it stays.
var Shape = regexp.MustCompile(Prefix + `[0-9a-f]{64}`)
