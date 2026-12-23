# Single sign-on

Seed can let people sign in through an OpenID Connect identity provider
(Authentik, Keycloak, Okta, Microsoft Entra ID, Google and others). Single
sign-on is a **Pro** feature. Below Pro the sign-in page offers no provider
buttons and the settings cannot be changed.

## Who gets in

A provider admits nobody by default. Each provider carries a **group-to-role
map**, and a person is admitted only through it or through an admin's link:

- **First sign-in.** If one of the person's groups is mapped, Seed creates an
  account with the highest role their groups map to. If none is mapped, the
  sign-in is refused and no account is created.
- **Every later sign-in.** The role is worked out again from the person's
  current groups. When no mapped group is left, the sign-in is refused and the
  account's sessions end.
- **Linked accounts.** An admin can link a provider identity to an existing
  local account (**Settings → Users → Link sign-on**). That account then signs
  in through the provider as well as with its password, and keeps the role
  Seed gave it; the group map does not apply to it.

Accounts are keyed on the provider's issuer and subject (the `sub` claim),
never on email, so two providers, or a reused email address, cannot reach the
same account.

An account created through a provider has no password, and its role is not
edited in Seed: nobody, the account included, can give it a password or set
its role. Change its groups at the provider, or disable it in **Users**.

Such an account cannot have a passkey or an authenticator app in Seed either:
both would keep working after the provider cut the person off. Any it has from
an earlier version are removed at its next sign-in. A local account linked to
a provider has its own password and keeps both.

Saving a change to who a provider admits (removing or disabling it, changing
its issuer, groups claim or group-to-role map) ends the sessions of every
account it created, so each signs in again under the new rules. Changing only
the button label or client details does not. Linked local accounts keep their
sessions. A change made at the identity provider, such as removing someone
from a group, applies at that person's next sign-in; disable the account in
**Users** to cut them off at once.

Signing in through a provider does not ask for Seed's own two-factor code. Make
the provider require a second factor.

## Setting up a provider

In your identity provider, create an OpenID Connect application (confidential
client, authorization code flow) and register Seed's redirect URL:

```text
https://<seed-host>:8443/api/v1/sso/callback
```

Then in **Settings → Single sign-on** (admins only), add a provider:

| Field | Meaning |
| --- | --- |
| Provider ID | Lowercase letters, digits and dashes. Used in sign-in links. It cannot change once saved. |
| Button label | Shown on the sign-in page as "Sign in with ...". |
| Issuer URL | The provider's issuer, exactly as its `/.well-known/openid-configuration` gives it. Must be `https`, and its authorization endpoint must be on the same host: Seed refuses to send a browser anywhere else. |
| Client ID / Client secret | From the provider's application. The secret is stored encrypted and is never shown again; leave it empty to keep the stored one. When you change the issuer, enter the secret again: a stored secret is never sent to another issuer. |
| Redirect URL | The callback above. Must be `https` and must match what the provider has registered. |
| Groups claim | The ID-token claim that lists the person's groups. Empty means `groups`. |
| Group to role | One row per group: the group name as the provider sends it, and the Seed role it grants. |

Seed fetches the provider's discovery document and signing keys at the first
sign-in through it, and checks the provider's issuer against the one you
entered. If the provider cannot be reached or the issuer does not match, that
sign-in is refused with "Single sign-on could not be started" and the cause is
logged; check the issuer URL first. A client secret edited into the config
file by hand, rather than saved from Settings, is not encrypted and is refused:
the provider is skipped at startup with a warning.

## Provider notes

- **Authentik.** The issuer is the application's
  `https://<authentik>/application/o/<slug>/`. Add the `profile` scope mapping
  so the `groups` claim is sent.
- **Keycloak.** The issuer is `https://<keycloak>/realms/<realm>`. Add a
  _Group Membership_ mapper to the client with **Full group path** off, so
  groups arrive as plain names.
- **Microsoft Entra ID.** Use your tenant's issuer,
  `https://login.microsoftonline.com/<tenant-id>/v2.0`. The multi-tenant
  `common` and `organizations` endpoints do not have a fixed issuer and are not
  supported. Entra sends group object IDs in `groups`, so map those IDs.
- **Google.** The issuer is `https://accounts.google.com`. Google sends no
  groups claim, so nobody is admitted through the group map; link each person
  to a local account instead.
- **GitHub.** GitHub sign-in is OAuth 2.0, not OpenID Connect, and is not
  supported. Put GitHub behind an OpenID Connect broker (Authentik, Keycloak,
  Dex) if you need it.

## Confirming sensitive changes

Changing this computer's network settings, restarting Seed, or changing who can
use Seed (users, roles, API tokens, these single sign-on settings) needs a fresh
confirmation (ADR 0036). An account single sign-on created has no Seed
password, so Seed opens a window at its identity provider and asks the user to
sign in again there. Seed sends `prompt=login` and `max_age=300`, and accepts
the answer only when its `auth_time` is no earlier than the request and no
more than five minutes old.

OpenID Connect requires a provider to send `auth_time` when `max_age` is
requested. A provider that leaves it out, or that answers from its existing
session instead of asking again, fails the confirmation, and Seed logs
`event=auth.stepup.sso_failed`. Allow pop-ups for Seed in the browser. If the
window is closed or the provider refuses, the dialog says so; Cancel leaves
the change unapplied. A confirmation must be used within 2 minutes. A local
account linked to an identity keeps confirming with its password.

## Limits and logging

Starting a sign-in or a confirmation is limited to 20 per client per minute,
and checking a confirmation's progress to 60. A refused sign-in
counts against the same per-client lockout as a wrong password, and is logged
as `event=auth.forbidden` with reason `credentials`, `role` or `locked`.
Single sign-on is refused until first-run setup is complete.

Upgrading from a build with the fixed Google/Microsoft/GitHub providers removes
those providers from the config file (with a warning at startup) and deletes
the accounts they created. Add the provider again as above, and link anyone who
needs their old access.
