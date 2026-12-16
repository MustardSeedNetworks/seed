# 0036 — Password step-up for actions that change the host

Status: Accepted
Date: 2026-12-15

## Context

The owner wants normal setup and use done from the web UI, never `sudo seed …`
in a terminal (§29, 2026-12-09). Some Seed routes already change the computer
Seed runs on rather than Seed's own configuration: the interface MTU, a DHCP
renew, VLAN sub-interfaces, the IP settings and joining a Wi-Fi network. Until
now a live session with the operator role was enough for all of them, so a
session cookie left in an unlocked browser, or stolen, could reconfigure the
host's network.

NIAC took the same decision (niac-go ADR 0010) on foundation's `pkg/stepup`.
Seed differs in one way that matters: it has many users, each with a lock
counter in the users table, where NIAC has one account behind foundation's
lockout guard. Foundation v0.50.0 added `stepup.Store.GrantVerified` so a
product checks the password with its own store and counter (foundation#414).

## Decision

1. `POST /api/v1/auth/step-up` (session, CSRF, the sign-in rate limiter)
   checks the **caller's own** password. The check is Seed's per-user lock:
   a wrong password counts toward the same five-failure lock as sign-in, and
   a right one does **not** clear the count, because a step-up is not a
   completed sign-in. Argon2 work goes through the `hashGuard` caps.
2. A right password returns foundation's token: bound to the session, valid
   for five minutes, spent on first use. The session key is the one CSRF uses,
   so a token refresh between grant and use spends the grant; the UI asks again.
3. Guarded requests carry it in `X-Seed-Step-Up`. Without a valid one the
   route answers 403 `permission_denied`, field `X-Seed-Step-Up`. A wrong
   password is 403 with field `password`, not 401, so the client never ends a
   valid session over it.
4. **Roles are unchanged.** An operator who may change the MTU today still
   may, after re-entering their own password.
5. **API tokens are refused** on guarded routes: they have no password to
   re-enter, and host network changes should not run unattended.
6. The UI does not add a dialog to each control. The API client sees the
   refusal, asks the signed-in user for their password once
   (`StepUpDialog`), and resends the same request with the token. The refused
   request changed nothing, so the resend is the only one that acts.
7. Grants log `event=auth.stepup.granted`; refusals log `event=auth.forbidden`.
   The password is never logged.
8. **An account single sign-on created has no password** (#4159, owner
   decision 2026-12-15). It re-confirms at its identity provider instead:
   - `POST /api/v1/auth/step-up/sso` (session, CSRF, the sign-on limiter)
     starts a ceremony with `prompt=login` and `max_age` = the token lifetime,
     bound server-side to the account, its issuer and subject, and a claim
     secret returned only in the response body.
   - The dialog runs the provider round trip in a window it opens, so the
     refused request waits in the original page. Cancel stays available while
     it waits. A closed window is reported but does not end the wait: a
     provider page that sets `Cross-Origin-Opener-Policy` makes the window
     read as closed while it is still open.
   - Session cookies are `SameSite=Strict`, so the callback arrives without
     the session. It only marks the step-up verified, never mints a token or a
     session. It does so when the ID token names the same issuer and subject
     and carries an `auth_time` no earlier than the request and within
     `max_age` (foundation `oidc.BeginReauth`). The callback routes a step-up
     by its `state` before any other check, so a provider error, a missing
     handshake cookie or a lapsed license settles it as failed and the dialog
     stops waiting; only a verified ID token settles it as confirmed.
   - `POST /api/v1/auth/step-up/sso/claim` mints the token for the same
     account presenting the claim secret, within 2 minutes of the provider's
     answer. It is not bound to the session key: that derives from the access
     token, which lasts 15 minutes, so a refresh during the round trip would
     change it. The secret never appears in a URL, unlike `state`. A wrong
     secret or account leaves the step-up in place.
   - The method and claim routes share a per-client limiter of 60 a minute;
     the dialog claims every 2 seconds and waits out a 429's `Retry-After`.
   - `GET /api/v1/auth/step-up/method` tells the dialog which path applies.
     `POST /api/v1/auth/step-up` refuses such an account with 409, without
     counting a failure.
   - A stale or missing `auth_time` is logged (`event=auth.stepup.sso_failed`)
     but not charged to the sign-in limiter, because it is the provider
     ignoring `prompt=login`, not a guessed password. Another identity
     answering is charged.

**Guarded:** `POST /api/v1/network/mtu`, DHCP renew, VLAN interface create and
delete, IP settings, Wi-Fi connect, and restarting Seed
(`POST /api/v1/service/restart`, admin only, D-SEED-126), and installing an
update (`POST /api/v1/update/install`, admin only, ADR-0037). Each later host action
joins this list when it lands. Link settings stay unguarded: they
change Seed's configuration, not the host. Downloading the certificate needs no
step-up: it is the public certificate, installed by the browser's own computer.

## Consequences

- A stolen session is no longer enough to reconfigure the host's network.
- Anyone holding a session can lock its user out by failing step-ups, the same
  exposure sign-in already has.
- Scripts that drove these routes with an API token stop working. That is the
  intent; there is no compatibility path before v1.0.0.
