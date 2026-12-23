package config

// destinations.go ties a stored secret to the destination it was entered for.
// A secret is never sent anywhere else: whoever may change where alerts go
// must not learn a password they cannot read by pointing Seed at a host of
// their own.

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ErrDestinationChanged refuses a save that names a new destination and would
// keep the secret of the old one.
var ErrDestinationChanged = errors.New(
	"the destination changed, so the stored secret no longer applies; enter it again",
)

// The ports a receiver uses when its own is 0 (RFC 8314, RFC 3417).
const (
	smtpStartTLSPort = 587
	smtpTLSPort      = 465
	snmpTrapPort     = 162
)

// SameURL reports whether two spellings name one address: letter case in the
// scheme and host, the scheme's default port and a trailing slash don't count.
func SameURL(a, b string) bool {
	return canonicalURL(a) == canonicalURL(b)
}

func canonicalURL(raw string) string {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return raw
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	port := parsed.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[parsed.Scheme]
	}
	parsed.Host = net.JoinHostPort(canonicalHost(parsed.Hostname()), port)
	parsed.Path = strings.TrimRight(parsed.Path, "/")
	parsed.RawPath = strings.TrimRight(parsed.RawPath, "/")
	return parsed.String()
}

func canonicalHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

func hostPort(host string, port, fallback int) string {
	if port == 0 {
		port = fallback
	}
	return net.JoinHostPort(canonicalHost(host), strconv.Itoa(port))
}

// SameDestination reports whether both post to one address.
func (c AlertWebhookConfig) SameDestination(other AlertWebhookConfig) bool {
	return SameURL(c.URL, other.URL)
}

// SameDestination reports whether both are one relay, reached the same way.
func (c AlertEmailConfig) SameDestination(other AlertEmailConfig) bool {
	return c.destination() == other.destination()
}

func (c AlertEmailConfig) destination() string {
	if c.TLS == "tls" {
		return "tls " + hostPort(c.Host, c.Port, smtpTLSPort)
	}
	return "starttls " + hostPort(c.Host, c.Port, smtpStartTLSPort)
}

// SameDestination reports whether both are one trap receiver.
func (c AlertTrapConfig) SameDestination(other AlertTrapConfig) bool {
	return hostPort(c.Host, int(c.Port), snmpTrapPort) == hostPort(other.Host, int(other.Port), snmpTrapPort)
}

// WithSecretsOf returns c with each receiver that has no secret given the one
// other holds for the same destination.
func (c AlertsConfig) WithSecretsOf(other AlertsConfig) AlertsConfig {
	if c.Webhook.Secret == "" && c.Webhook.SameDestination(other.Webhook) {
		c.Webhook.Secret = other.Webhook.Secret
	}
	if c.Email.Password == "" && c.Email.Username != "" && c.Email.SameDestination(other.Email) {
		c.Email.Password = other.Email.Password
	}
	if c.Trap.Community == "" && c.Trap.SameDestination(other.Trap) {
		c.Trap.Community = other.Trap.Community
	}
	return c
}

func (c AlertsConfig) withoutSecrets() AlertsConfig {
	c.Webhook.Secret, c.Email.Password, c.Trap.Community = "", "", ""
	return c
}
