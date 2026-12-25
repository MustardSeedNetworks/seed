package config

import "slices"

// StoredCredential is one password, key or token that Seed stores, as it is
// stored: sealed, except where the settings keep it as entered.
type StoredCredential struct {
	// Field names it. The page that shows the audit log has a name for each.
	Field string
	// Of is what it belongs to, where there can be several: an identity provider
	// or a health check.
	Of    string
	Value string
}

// CredentialChange says that a stored credential changed. It never says to what.
type CredentialChange struct {
	Field  string `json:"field"`
	Of     string `json:"of,omitempty"`
	Change string `json:"change"`
}

// The values of [CredentialChange.Change].
const (
	CredentialAdded   = "added"
	CredentialChanged = "changed"
	CredentialRemoved = "removed"
)

// StoredCredentials lists every credential in c that is set. The caller holds a
// lock or owns c.
func (c *Config) StoredCredentials() []StoredCredential {
	stored := []StoredCredential{
		{Field: "defaultPassword", Value: c.Auth.DefaultPasswordHash},
		{Field: "nvdApiKey", Value: c.Security.VulnerabilityScanning.NVDAPIKey},
		{Field: "webhookSecret", Value: c.Alerts.Webhook.Secret},
		{Field: "emailPassword", Value: c.Alerts.Email.Password},
		{Field: "trapCommunity", Value: c.Alerts.Trap.Community},
		{Field: "merakiApiKey", Value: c.Integrations.Meraki.APIKey},
		{Field: "paloAltoApiKey", Value: c.Integrations.PaloAlto.APIKey},
		{Field: "lifecycleClientSecret", Value: c.Lifecycle.EoXFeed.ClientSecret},
	}
	for _, p := range c.Auth.SSO.Providers {
		stored = append(stored, StoredCredential{Field: "ssoClientSecret", Of: p.ID, Value: p.ClientSecret})
	}
	return append(OnlySet(stored), c.HealthChecks.StoredCredentials()...)
}

// StoredCredentials lists every credential of a check that is set.
func (h HealthChecksConfig) StoredCredentials() []StoredCredential {
	var stored []StoredCredential
	add := func(check string, s CheckSignIn) {
		stored = append(stored,
			StoredCredential{Field: "checkUsername", Of: check, Value: s.Username},
			StoredCredential{Field: "checkPassword", Of: check, Value: s.Password},
			StoredCredential{Field: "checkToken", Of: check, Value: s.BearerToken})
	}
	for _, e := range h.HTTPEndpoints {
		add(e.Name, e.CheckSignIn)
	}
	for _, e := range h.FHIREndpoints {
		add(e.Name, e.CheckSignIn)
	}
	for _, e := range h.LTIEndpoints {
		add(e.Name, e.CheckSignIn)
	}
	return OnlySet(stored)
}

// OnlySet returns the credentials that are set.
func OnlySet(stored []StoredCredential) []StoredCredential {
	return slices.DeleteFunc(stored, func(s StoredCredential) bool { return s.Value == "" })
}

// CredentialChanges compares what was stored before a change with what is stored
// after it. Sealing one text twice gives two values, so open is asked for the
// text of both; one that cannot be opened counts as changed. A check that was
// only renamed keeps its sealed values, and they are no change.
func CredentialChanges(before, after []StoredCredential, open func(string) (string, error)) []CredentialChange {
	before, after = slices.Clone(before), slices.Clone(after)
	sameText := func(a, b string) bool {
		if a == b {
			return true
		}
		textA, errA := open(a)
		textB, errB := open(b)
		return errA == nil && errB == nil && textA == textB
	}
	var changes []CredentialChange
	// take removes each pair that matches. The closest matches go first, so that of
	// two checks with one name the unchanged one is not taken for the other.
	take := func(matches func(was, is StoredCredential) bool, change string) {
		before = slices.DeleteFunc(before, func(was StoredCredential) bool {
			at := slices.IndexFunc(after, func(is StoredCredential) bool {
				return was.Field == is.Field && matches(was, is)
			})
			if at < 0 {
				return false
			}
			after = slices.Delete(after, at, at+1)
			if change != "" {
				changes = append(changes, CredentialChange{Field: was.Field, Of: was.Of, Change: change})
			}
			return true
		})
	}
	take(func(was, is StoredCredential) bool { return was.Of == is.Of && sameText(was.Value, is.Value) }, "")
	take(func(was, is StoredCredential) bool { return was.Value == is.Value }, "")
	take(func(was, is StoredCredential) bool { return was.Of == is.Of }, CredentialChanged)
	for _, was := range before {
		changes = append(changes, CredentialChange{Field: was.Field, Of: was.Of, Change: CredentialRemoved})
	}
	for _, is := range after {
		changes = append(changes, CredentialChange{Field: is.Field, Of: is.Of, Change: CredentialAdded})
	}
	return changes
}
