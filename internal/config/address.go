package config

// address.go finds the user name and password in an address such as
// https://user:password@host. An address is shown to every role and named in
// logs, so it is no place for them.

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
)

var schemePattern = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://`)

// CleanAddress returns an address without its user part. A password can hold
// characters that end the host part of an address, and then nothing says where
// it stops: such an address loses everything after its scheme. An address
// without a user part is returned as it is.
func CleanAddress(address string) string {
	clean, _, found := cutUser(strings.TrimSpace(address))
	if !found {
		return address
	}
	return clean
}

// CleanText does the same for the address in a text, such as a check's name.
// Text around the address makes where it stops less certain, so more is cleared.
func CleanText(text string) string {
	at := schemePattern.FindStringIndex(text)
	if at == nil {
		return text
	}
	address := text[at[0]:]
	clean, sure, found := cutUser(address)
	if !found {
		return text
	}
	if !sure || strings.ContainsAny(address, " \t\r\n") {
		clean = text[at[0]:at[1]]
	}
	return text[:at[0]] + clean
}

// cutUser splits off the user part of address. sure is whether it was plain
// where that ends.
func cutUser(address string) (string, bool, bool) {
	at := strings.LastIndexByte(address, '@')
	if at < 0 {
		return address, true, false
	}
	scheme := ""
	if found := schemePattern.FindStringIndex(address); found != nil && found[0] == 0 {
		scheme = address[:found[1]]
	}
	user, host := address[len(scheme):at], address[at+1:]
	if strings.ContainsAny(user, "/?#") {
		parsed, err := url.Parse(address)
		if err == nil && (!strings.Contains(user, ":") || onlyInQueryValues(parsed)) {
			return address, true, false // the @ is in the path or the query
		}
		return scheme, false, true
	}
	clean := scheme + host
	if parsed, err := url.Parse(clean); scheme == "" || err != nil || parsed.Hostname() == "" {
		return scheme, false, true
	}
	return clean, true, true
}

// onlyInQueryValues reports whether every @ of address stands in the value of a
// named query parameter, as in https://host:8443/x?mail=ops@example.com.
func onlyInQueryValues(address *url.URL) bool {
	if address.Hostname() == "" || address.User != nil {
		return false
	}
	inValues := 0
	for parameter := range strings.SplitSeq(address.RawQuery, "&") {
		if name, value, named := strings.Cut(parameter, "="); named && name != "" && !strings.Contains(name, "@") {
			inValues += strings.Count(value, "@")
		}
	}
	return inValues == strings.Count(address.String(), "@")
}

// UserPart says whether an address holds a user name or password.
type UserPart int

const (
	// NoUser is an address without a user part.
	NoUser UserPart = iota
	// HasUser is one with a user part.
	HasUser
	// MayHaveUser is one that cannot be told apart from one with a password.
	MayHaveUser
)

// UserIn returns whether the address holds a user part. For the address in a
// text, see [CleanText].
func UserIn(address string) UserPart {
	_, sure, found := cutUser(strings.TrimSpace(address))
	switch {
	case !found:
		return NoUser
	case sure:
		return HasUser
	default:
		return MayHaveUser
	}
}

// addressKeys names the fields that hold the address of a health check, in lower
// case and without underscores.
func addressKeys() []string { return []string{"url", "baseurl", "launchurl", "endpointurl"} }

func plainKey(key string) string { return strings.ToLower(strings.ReplaceAll(key, "_", "")) }

// cleanObject cleans the address and name of a check, and any other text in its
// object. A check nobody named has its address as its name.
func cleanObject(object map[string]any, replace func(old, clean string) string) bool {
	changed := false
	addresses := map[string]string{}
	set := func(key, old, clean string) {
		if clean != old {
			object[key] = replace(old, clean)
			changed = true
		}
	}
	for key, value := range object {
		if text, isText := value.(string); isText && slices.Contains(addressKeys(), plainKey(key)) {
			clean := CleanAddress(text)
			addresses[text] = clean
			set(key, text, clean)
		}
	}
	for key, value := range object {
		text, isText := value.(string)
		if !isText || slices.Contains(addressKeys(), plainKey(key)) {
			continue
		}
		if clean, isAddress := addresses[text]; isAddress {
			set(key, text, clean)
			continue
		}
		set(key, text, CleanText(text))
	}
	return changed
}

// MaskAddresses puts mask in place of every text below value that holds an
// address with a user part whose end is not certain. The others are for the
// redactor, which keeps more of them.
func MaskAddresses(value any, mask string) {
	switch typed := value.(type) {
	case map[string]any:
		cleanObject(typed, func(old, _ string) string {
			if _, sure, _ := cutUser(old); sure {
				if parsed, err := url.Parse(old); err == nil && parsed.User != nil {
					return old
				}
			}
			return mask
		})
		for _, child := range typed {
			MaskAddresses(child, mask)
		}
	case []any:
		for i, child := range typed {
			if text, isText := child.(string); isText && CleanText(text) != text {
				typed[i] = mask
				continue
			}
			MaskAddresses(child, mask)
		}
	}
}
