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

NIAC took the same decision (niac-go ADR 0010) on roots' `pkg/stepup`.
Seed differs in one way that matters: it has many users, each with a lock
counter in the users table, where NIAC has one account behind roots'
lockout guard. Roots v0.50.0 added `stepup.Store.GrantVerified` so a
product checks the password with its own store and counter (roots#414).

## Decision

1. `POST /api/v1/auth/step-up` (session, CSRF, the sign-in rate limiter)
   checks the **caller's own** password. The check is Seed's per-user lock:
   a wrong password counts toward the same five-failure lock as sign-in, and
   a right one does **not** clear the count, because a step-up is not a
   completed sign-in. Argon2 work goes through the `hashGuard` caps.
2. A right password returns roots' token: bound to the session, valid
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
7. Grants log `event=auth.step_up` (roots `authlog.Succeeded`, with the fleet's keys); refusals log `event=auth.forbidden`.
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
     `max_age` (roots `oidc.BeginReauth`). The callback routes a step-up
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
(`POST /api/v1/service/restart`, admin only, D-SEED-126), installing an
update (`POST /api/v1/update/install`, admin only, ADR-0037), and approving a
host interface (`POST /api/v1/interfaces/approvals`, admin only, D-SEED-128,
below). Each later host action joins this list when it lands. Link settings stay unguarded: they
change Seed's configuration, not the host. Downloading the certificate needs no
step-up: it is the public certificate, installed by the browser's own computer.

## Consequences

- A stolen session is no longer enough to reconfigure the host's network.
- Anyone holding a session can lock its user out by failing step-ups, the same
  exposure sign-in already has.
- Scripts that drove these routes with an API token stop working. That is the
  intent; there is no compatibility path before v1.0.0.

## Amendment 2026-12-21: who can use Seed (D-SEED-167)

An administrator's session was enough to create an account, raise a role, reset
another user's password or mint an API token. Someone holding a stolen session
could use any of them to keep access after the session ended. The same step-up
now guards every change to who can use Seed:

| Route | Change |
| --- | --- |
| `POST /api/v1/users` | create an account, any role |
| `PATCH /api/v1/users/{username}` | any role change, activating or deactivating, setting **another** user's password |
| `DELETE /api/v1/users/{username}` | delete an account |
| `PUT`, `DELETE /api/v1/users/{username}/sso-identity` | link or unlink a sign-on identity |
| `PUT /api/v1/sso/settings` | the providers and their group-to-role maps |
| `POST /api/v1/tokens` | mint an API token, any scope |
| `DELETE /api/v1/tokens/{tokenId}` | revoke an API token |

- **Removals are guarded too.** Deleting, demoting or deactivating accounts and
  revoking tokens grants nothing, but a stolen session could use them to lock
  the other administrators out.
- **Any scope of token.** A token outlives the session at every scope, so
  guarding only `admin` would leave the same hole one scope down.
- **API tokens are refused**, as in point 5. Automation cannot mint or revoke
  tokens or manage accounts; do that in a browser. What a token could already
  read or change elsewhere is unchanged.
- **Your own password** takes the current password instead (D-SEED-163). A
  request that also changes a role needs both proofs.
- The step-up adds to the admin or operator role, CSRF and the licence, and
  runs after them. Free checks such as field validation come first where the
  handler makes them, so a typo does not spend the confirmation.
- The caller's own passkeys and TOTP are not in this list. Seed has no route
  that resets another user's second factor.
- `TestEveryIdentityWriteIsClassified` fails for a new identity route that
  neither needs a step-up nor states why not.
- The refusal and dialog copy no longer name the network settings, since the
  step-up now covers more than the host.

## Amendment 2026-12-16: interface approval (D-SEED-128)

Seed sends and captures only on host interfaces an administrator approved
(owner §28 and §29). The approvals are one interface per line in a file
only the operator account can write: `/etc/seed-policy/interfaces` on Linux,
`/usr/local/seed/interfaces` on macOS and `interfaces` in Seed's ProgramData
tree on Windows. The mechanism (trust, locking, the root helper's protocol) is
roots' `pkg/ifpolicy` with its `Names` grammar; the path, socket, service
account and copy are Seed's (`internal/ifapproval`). Stem's ADR-0013
amendment is the design this follows.

- **Why not `/etc/seed`.** The Linux package gives `/etc/seed` to the `seed`
  account, which writes its configuration there. ifpolicy refuses a file under
  a directory anyone but root could rename or replace, so the approvals live in
  their own root-owned `/etc/seed-policy`, which the package creates
  (`root:root 0755`) and a purge removes.
- **What is gated.** Every operation that sends or captures on a host
  interface checks the file just before it opens the interface: a packet
  capture, a discovery sweep (the engine scan routes, the discovery service's
  sweeps and its start), the DHCP test and renewal, a TFTP session, VLAN
  sub-interfaces, AutoTest, starting the rogue DHCP detector, an mDNS browse,
  multicast listen and observe, and the single-host DSCP check (both of its
  interfaces). A job of those kinds is refused at `POST /api/v1/jobs` and
  again when its handler opens the interface. Work that names no interface
  and goes through the kernel's own routing is not gated: the two-host DSCP
  send and listen, the speed test, iperf and the TCP port scan and probes. The
  refusal is 403 `interface_not_approved`, field `interface`, and the hint
  names the action and the exact command. Read-only state (interface lists
  and counters, the Wi-Fi scan, link status) is not gated. The gate fails
  closed: only a name in the file passes, so a pseudo-device such as
  libpcap's `any` is refused, and a name the host does not have is refused
  as `interface_not_found`, since approving it is impossible.
- **Fresh install.** No file approves nothing, so the first gated action on
  every host needs one approval. That choice is `interfaceRefusal` in
  `internal/api/handlers_interface_approval.go`. A file Seed does not trust or
  cannot parse also approves nothing, and the refusal names the file and the
  fix. The daemon reads the file on every check, so an approval applies
  without a restart and a withdrawn one stops the next action.
- **Background work.** The discovery service, the microburst and VoIP
  listeners and monitor-mode Wi-Fi capture do not start on an unapproved
  interface (a WARN with `event=interface.not_approved`), and discovery does
  not follow a selection to one; it starts when an approved interface is
  selected.
- **First run.** Setup asks the new administrator to approve the interface
  Seed uses, opening on the current one; it goes through the same route and
  password step-up, shows the exact command when the install cannot record
  approvals itself, and can be skipped.
- **Listing.** `GET /api/v1/interfaces` marks each interface `approved`. The
  interface selector labels the rest "needs administrator approval".
- **Approving.** `POST /api/v1/interfaces/approvals` (session, CSRF, admin
  scope, the endpoint rate limiter, `requireStepUp`) checks the interface
  exists, records it and logs `event=interface.approved` with the user, the
  interface, the outcome (`added`, or `present` when it was already approved)
  and the client address; a failure logs `event=interface.approval_failed`.
  An administrator choosing an unapproved interface in the selector gets the
  password dialog, then the interface is approved and selected. Operators and
  viewers see the label and may still select it; the gated actions then refuse
  with the hint.
- **Who writes the file.** The macOS (launchd, root) and Windows (SYSTEM)
  daemons write it themselves. The Linux package runs the daemon as `seed`, so
  it asks a root helper: `seed-interface-approve.socket` listens on
  `/run/seed-interface-approve.sock` (`root:seed`, `0660`, `Accept=yes`), and
  each connection starts one `seed-interface-approve@.service` running
  `seed interface record-approval` as root under a sandbox: only
  `/etc/seed-policy` writable, `AF_UNIX AF_NETLINK` only, `IPAddressDeny=any`,
  `@system-service` minus `@privileged @resources`, and a bounding set that
  keeps the file capabilities `postinstall.sh` puts on `/usr/bin/seed`. The
  helper serves only the `seed` uid (`SO_PEERCRED`), accepts one canonical
  `add NAME` line, checks the interface exists and the file stays consistent,
  and journals every request. `postinstall.sh` (and `posttrans.sh` on RPM)
  enables the socket; `preremove.sh` disables it.
- **No helper.** A daemon run by hand, in a container, under `seed install`'s
  own unit, or with the socket off refuses with the exact command:
  `sudo seed interface approve NAME`, plus
  `sudo systemctl enable --now seed-interface-approve.socket` on Linux.
  `seed interface list|approve|remove` edits the file directly as root. A
  daemon run with `--interface-policy-file PATH` keeps its approvals in a file
  its own account owns (the browser suites, a developer's foreground daemon);
  it is a flag, not an environment variable, so whoever writes the command
  line chooses it.

The `seed` account can now ask root to approve any real interface. That adds
no authority it lacked: the daemon already holds `CAP_NET_RAW` and
`CAP_NET_ADMIN` on every interface, and the file constrains API clients, not a
compromised daemon. Other local accounts cannot connect, a request without
the step-up never reaches the helper, and nothing but one well-formed name for
a real interface reaches a fixed root-owned file. Withdrawing an approval is
`sudo seed interface remove NAME` until Settings manages approvals.

### Amendment 2026-12-25: whose approval it is (D-SEED-337)

An approval outlasts a new name of its adapter.

- **Windows** adapters are often renamed, so a line holds the adapter's GUID,
  with its name at the time as a comment for a person who reads the file:
  `{GUID} # Ethernet 2`. Seed takes the present name
  from Windows, never from the file. Another adapter of the same model in
  the same port may get the same GUID; that is how Windows generally behaves,
  not something tested here. A new driver or another USB port can give
  an adapter a new GUID; Seed then asks again. A line with only a name is kept
  and approves nothing. The grammar is `guidCodec` in `internal/ifapproval`.
- **Linux and macOS** keep the name. Only root renames an interface there, and
  root can edit the file itself. Check the approvals after a change of
  hardware. The MAC address is no better on
  Linux, because VLANs, bridges and tunnels have none of their own and it can
  be changed.

### Amendment 2026-12-25: changes to an interface (D-SEED-346)

Changing the settings of an interface needs its approval too, not only
sending and capturing on it: its address, DHCP, MTU, VLAN sub-interfaces, and
joining or leaving a Wi-Fi network.

- The request names the interface. Seed never fills in a missing name.
- The interface must still be the selected one, so a page left open cannot
  change another interface than the one it shows.
- `requireChangeTarget` in `internal/api/handlers_interface_approval.go` checks
  this before anything is changed. Putting the earlier settings back after a
  failed change is part of that change and is never refused.
- An address that Seed stored belongs to the interface it was set on and is not
  offered for another one.
- All these changes need the password step-up, which an API token cannot give.
  Leaving a Wi-Fi network and forgetting a saved one now do too, because they
  can end the connection just the same. A saved network belongs to the computer,
  not to an interface, so forgetting it needs no approval.
- Seed changes no interface by itself, and no command of `seed` does.

### Amendment 2026-12-25: the network managers on Linux (D-SEED-341)

Only the manager that runs an interface can put it back on DHCP, so Seed's
service, which is not root, asks systemd-networkd or NetworkManager.

- The package installs a polkit rule, `/usr/share/polkit-1/rules.d/50-seed.rules`,
  for the account `seed` alone. It names three actions: `reconfigure` and `renew`
  of systemd-networkd, and `network-control` of NetworkManager.
- NetworkManager has no permission for a single interface: `network-control` also
  covers Wi-Fi connections and the other interfaces. Seed calls it only for the
  interface that was approved and named in the request.
- The service could already change addresses and routes itself, through
  `CAP_NET_ADMIN`. The rule adds the managers' operations, such as setting DNS
  servers or disconnecting another interface, not a new kind of power.
- Seed never gets the right to change stored connections (`settings.modify.*`).
- Before a change Seed asks polkit whether it may undo it, and before DHCP or a
  renewal whether it may do that. Anything but a yes is
  a no, and nothing is changed. A polkit that cannot read this rule, as on
  Ubuntu 22.04, answers no.
- An interface that neither manager runs is refused.
- Seed no longer sets addresses, routes or `/etc/resolv.conf` itself. The managers
  take such an address back when the lease runs out: NetworkManager replaces it,
  systemd-networkd adds its own beside it.
- NetworkManager sets a fixed address and DNS servers for Seed, and keeps them
  until the connection starts again. Seed leaves the metric to it, and names one
  only for a new default route, so that this does not go ahead of another
  interface's. It never goes by the metric in the routing table: NetworkManager
  raises that while its check finds no internet. Of several default routes on an
  interface, putting back an address that Seed had set keeps the first.
- After a failed change the settings count as back when the interface has its
  fixed addresses, gateways and DNS servers again, or a lease and a gateway if it
  was on DHCP. The metric is not compared.
- An interface with a lease and other addresses beside it counts as on DHCP only
  when the system's own configuration of the interface names those addresses.
  Otherwise switching to DHCP is a change, and takes them away.
- Where NetworkManager's profile uses DHCP, switching to DHCP goes back to that
  profile, with the DNS servers it names. Where the profile has a fixed address,
  the interface uses DHCP alone until the connection starts again.
- systemd-networkd takes a fixed address only from its files, which Seed may not
  write. Seed refuses one there.

### Amendment 2026-12-25: a root helper for addresses (D-SEED-344)

On Linux a fixed address lasts only when it is in the network manager's own
configuration, which only root may write. A small helper does that:
`seed-interface-address.socket` starts one `seed-interface-address@.service` for
each request, as for approvals above. The protocol is `internal/ifaddress`, the
helper `internal/ifaddress/addresshelper`.

**What it writes.** One file for one interface, on top of what the system has:

| Manager | File | On trial | Kept |
| --- | --- | --- | --- |
| systemd-networkd | a drop-in, `90-seed.conf`, for the system's file | `/run/systemd/network` | `/etc/systemd/network` |
| NetworkManager | a copy of the active profile, or of the one that it would start, `seed-NAME.nmconnection`, with another IPv4 part | `/run/NetworkManager/system-connections` | `/etc/NetworkManager/system-connections` |

- **A change is on trial for five minutes.** A systemd timer starts before the
  change and goes back without Seed and without the network. A restart of the
  computer goes back too. A trial cannot be extended.
- **Going back without a DHCP server** ends without an address, as before the
  change. The helper waits for a lease, says that there is none and does not report
  success.
- **`keep` makes the trial permanent.** It writes what the trial file holds. The
  request names the address only to be compared.
- **`reset`** takes away what Seed set, and so does
  `sudo seed interface reset NAME` on the computer itself. The command also works for
  an interface that is gone, and for one whose approval was withdrawn, where the
  service can change nothing any more. Removing the package does it for every
  interface and says so first; an update never does it.
- **An interface without a permanent hardware address**, such as a VLAN, a bridge
  or one in a container, can have an address on trial, but not kept: nothing would
  tell another interface of the same name from it.
- **A new default route keeps the place** that the interface's had, or comes after
  those of the other interfaces.

**The system's configuration wins.** The helper takes its address away when

- the system's file for systemd-networkd sets an IPv4 address itself, is gone, or
  another file applies to the interface,
- a setting of the system's NetworkManager profile has another value, the profile
  is gone, or another one runs the interface,
- the interface name belongs to other hardware now.

It checks this before the managers start, half a minute later, when their files
change, every five minutes while Seed has an address set, and before each request.
The address goes only when a second look five seconds later says the same: netplan
and cloud-init remove their files before they write them again. The hardware counts
only once a manager runs, because until then a name can still be another card's.

NetworkManager makes a profile by itself for a wired interface that has none. It
exists only until the next restart, so its absence does not count. A profile for the
interface that someone stores or changes after Seed set the address does; one that
was already there, but did not run, does not. Going back, NetworkManager then stores a
plain DHCP profile for the interface, which stays.

**Refused before any change:** an interface that neither manager runs, or for
which NetworkManager has no profile that it could start, as without a cable; a
fixed address where the system's file for systemd-networkd has one already,
because the interface would have both; systemd-networkd before version 250, as on
Ubuntu 22.04, which notices a changed drop-in only after a restart; a
NetworkManager profile that is not for Ethernet, a VLAN or Wi-Fi, such as a
bridge, bond or team, whose members' profiles point to the original; and one that
is not stored in a file, that others than root can change, or whose password a
user's own program keeps, because a copy would not have it.

**What the helper checks.** It serves only the account `seed`. It reads the approval
itself, parses every value and writes it in its own form, and builds every file name
from an interface name of letters, digits, `_`, `-` and single dots. The units may write only to the four folders above.
Every change is in the system's journal with its values, never with the 802.1X
password that a copied profile can have; that file is readable by root alone, and
Seed's backups and support bundles do not have it. A failure is there with the
program and its exit status, never with its output, which could quote a profile. The
service gets a code only.

**What it does not protect against.** The helper trusts what the service asks for
on an approved interface. It cannot know whether a person confirmed the approval or
"keep", because the service alone checks the password. A service that someone has
taken over could

- keep a DNS server and a default gateway of its choice, which now last beyond a
  restart,
- set or remove addresses on the interfaces of this computer.

It cannot write other files or text of its own. The journal shows what was changed,
and `sudo seed interface reset NAME` undoes it.
