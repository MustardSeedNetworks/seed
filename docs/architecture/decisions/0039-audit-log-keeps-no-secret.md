# 0039 — The audit log keeps what changed, without what can be a secret

Status: Accepted
Date: 2026-12-23

## Context

A settings change stores the settings before and after it in the audit log, which
is exported and kept longer than other history. Some fields can hold a secret
without being one by name: an address with a user part or a token in its query, or
the user name for a mail server, which is the API token with some providers.

## Decision

**One function, `cleanAuditValue` in `internal/database`, decides what an entry
keeps.** Everything written to the audit log and everything read from it goes
through it. It goes by the names of the fields, never by the action.

| Value | What is kept |
| --- | --- |
| Field named for a credential, such as `clientSecret` or `apiKeys` | `set`, or that it is empty; yes and no stay |
| Address in any field named for a webhook, such as `slackWebhook` | scheme and host |
| Update source that is an address | scheme and host |
| User name for the mail server | `set` |
| Any other address | scheme, host, port and **path** |
| Any other text | the text |

The path of the other addresses stays because it says what was changed: the tenant
of a sign-in provider, the page a health check asks for. A webhook's path and an
update mirror's can be all that the other side checks, so theirs goes. When the
hidden part of a webhook's address or the mail user name changes, the entry says so
in a field of its own.

**An entry names each stored credential that changed.** Both sides of a replaced
password read `set`, so `credentialChanges` lists the credential, what it belongs to
and `added`, `changed` or `removed`. Seed opens the sealed values to compare them:
the same password entered again is no change. Nothing made from a value, such as a
hash or its length, is kept. If the list cannot be added, the entry is still written
and the log says why it lacks the list.

A field named only `key` or `pass` is not taken for a credential. A name such as `Rack#3`
stays whole: only a dot, colon or slash before a `?` or `#` marks an address.

## Consequences

- When two administrators save at the same moment, the entry of one can also name a
  credential that the other changed. It never holds a value, so that is accepted.
- `TestAuditedFieldsHoldNoSecret` puts a secret into every text field of every
  audited setting. A field that is stored as entered has to be listed there.
- A new stored credential goes into `StoredCredentials` in `internal/config`, or into
  `deviceCredentialSecrets`, and gets a name in both languages on the audit log page.
  `TestStoredCredentialsMissesNone` and `TestEveryStoredCredentialHasACase` ask for it.
- `recordSettingsAudit` takes a `settingsAction`, which carries the type that is
  stored, so that the test goes through the types the handlers record.
- A password can hold spaces, so a text such as "22:00 contact ops@example.com" is
  hidden up to its @. That is deliberate: it hides too much rather than too little.
- Of an address that is percent-encoded within another, only the scheme is kept. One
  encoded without its scheme is not recognized.
