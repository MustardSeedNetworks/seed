# 0037 — In-place update: opt-in, a root-owned trigger, and a run lock

Status: Accepted
Date: 2026-12-14
Amended: 2026-12-20 (FR-SEED, roots pkg/update v0.64, msn-owner-decisions §36)

> **Amendment 2026-12-20.** `update.json` holds one `mode` (`off`, `check` or
> `automatic`) and `source`, replacing the `check` and `automatic` booleans
> below. The default is `check`, but nothing calls out before first-run setup
> completes, and the setup wizard records the operator's choice; an installer's
> automatic choice survives a setup answer of "on". A file from before modes is
> refused with the command that replaces it; it is not migrated. Two routes
> join §6: `GET /api/v1/update/changelog` (any signed-in role, endpoint rate
> limit, 409 with no request while the mode is off) and
> `POST /api/v1/update/rollback` (admin, step-up, CSRF). Where the text below
> says "checking is on", read "the mode is check or automatic".

## Context

Plan row S-U1 (owner decision 2026-12-14; `LICENSE_STRATEGY.md` §1.2) lets an
operator keep Seed current without downloading and installing each release by
hand. The contract is the fleet's: Seed does not call out unless an operator
turns it on, and an air-gapped install never tries to.

Seed deleted its own `internal/update` in #2354. The mechanism now lives once
in roots `pkg/update` (roots ADR 0009), which stem adopted first
(STM-21). That package covers:

- release discovery and verification (signature and SLSA provenance);
- install-method detection (`.deb`, `.rpm`, macOS `.pkg`, the Windows service);
- the stop, state copy, apply, start and health sequence, with rollback;
- the settings, request and status files;
- the run lock.

Seed owns the policy around it:

- where the files live;
- what counts as a run;
- who may ask for an install;
- how the root-owned installer is started.

## Decision

### 1. Off by default, one settings file

`update.json` holds `check`, `automatic` and `source`. It sits in the
directory that holds the database (`filepath.Dir` of the resolved
`database.path`):

| Platform | Directory |
| --- | --- |
| `.deb`, `.rpm` | `/var/lib/seed/data` |
| macOS `.pkg` | `/usr/local/seed/data` |
| Windows | `%ProgramData%\Seed\data` |

The state copy that rollback restores covers that directory.

`automatic` requires `check`, and every writer enforces this: the settings
endpoint answers 400, the verb refuses, and the installers turn both on
together. Roots' checker calls out when either is set, so allowing
`automatic` alone would contact the network while the UI shows "Check for
updates" off.

With both off:

- the daemon's checker returns before any request;
- `POST /update/check` and `POST /update/install` answer 409;
- `seed update --scheduled` exits before it resolves a source.

Tests cover each of these.

### 2. Install-time choice, never a prompt on an unattended install

| Package | Choice |
| --- | --- |
| `.deb` | debconf question `seed/automatic-updates`, priority high, default false. Noninteractive takes the default; preseeding works. |
| `.rpm` | No question. Settings turns updates on. |
| macOS `.pkg` | Optional "Install updates automatically" choice, unselected. It is a payload-free component. |
| Windows | No choice in the `.msi` (FR-F3); Settings turns updates on. |

Every one of them writes only when `update.json` is absent, so a reinstall
never overrides a choice made in Settings.

### 3. The daemon asks; a root-owned trigger installs

The daemon runs unprivileged and cannot replace the package. An admin's
Install writes `update-request.json` (roots `SaveRequest`). The request
names no version: the root-owned verb installs only a newer release that
verifies. The trigger depends on the platform:

| Platform | Trigger |
| --- | --- |
| systemd | `seed-update.path` (`PathChanged=`) starts `seed-update.service` (`Type=oneshot`, `seed update --scheduled`, `DEBIAN_FRONTEND=noninteractive`). `seed-update.timer` runs it daily at 03:00 with up to an hour of random delay, `Persistent=true`. |
| launchd | `com.seed.update`, with `WatchPaths` on the request file plus `StartCalendarInterval` 03:00. |
| Windows | Scheduled task `Seed Update`, run as SYSTEM daily at 03:00. It has no file trigger, so the daemon starts it after it writes a request. |

A second job finishes an update or rollback that was cut off. It runs
`seed update --settle` after a boot: `seed-update-boot.timer` two minutes after
the start, `com.seed.update-boot` at load, and a startup task on Windows. The
timer and the macOS job run it again every five minutes. It needs no network and
runs whatever the mode is. Package scripts start it last. They restart a timer
that has run, because it does not go by its new file otherwise.

Until it is finished, `setup`, `restore`, `reset-database` and `compact-database`
refuse, because finishing may put another copy of the data in place and undo
them. The service refuses only while the data directory is being replaced: the
update itself starts it to see whether it comes up.

`PathChanged=` rather than `PathExists=`: roots' `Updater.Run` takes the request
only once it holds the run lock, so a request made while a run holds it stays in
place. When the last run ends the daemon writes the request again, changing only
its time, so it installs then; a daemon that is stopping does not. A rollback
never waits: it would run unattended later and discard what was saved in
between. It names the version the administrator was shown, and is refused during
a run, or when the updater keeps another version by then. While one request
waits, Install and Roll back answer 409 rather than replace it. With
`PathExists=` the waiting file would retrigger the unit in a loop.

Before it writes a request, the daemon asks the platform whether the trigger is there
and switched on. If it is not, or does not start, the daemon leaves no request behind
and Settings says what helps: a request that waits for a trigger to come back would run
unattended later.

Package scripts never start, stop or boot out the update job. When an update
installs the package, those scripts run inside that job. For the same reason
the macOS preinstall matches the daemon's exact command line
(`pkill -xf /usr/local/seed/seed`). A substring match would also kill
`seed update`.

### 4. What counts as a run

A run is a job submitted to the job runner (ADR-0005) whose kind is one of
the following:

- **Measurements:** `speedtest`, `iperf`, `qos-send`, `qos-listen`,
  `qos-single-host`, `multicast-listen`, `multicast-observe`, `path-mtu`,
  `path-multipath`, `autotest`. A restart mid-run corrupts the result, or
  mixes two builds into one result.
- **Captures and scans:** `packet-capture`, `engine-scan`, `device-scan`,
  `vuln-scan`, `wifi-discovery-scan`, `bluetooth-scan`.
- **Device changes:** `device-config-push-apply`, `device-image-stage`,
  `device-image-reload`. These must not stop between steps.

The daemon takes the run lock (`update.NewRunGuard(dataDir)`) through
`jobs.Config.Hold` when the first run starts, and releases it when the last
one ends. While an update holds the lock, submitting one of these kinds
answers 409. While a run holds it, the verb refuses. A scheduled attempt
records `run_active`, which the notice shows, and leaves an Install or Roll
back request in place. A blocked automatic install is kept as such a request
(`Seed (scheduled)`). When the last run ends, the daemon writes the waiting
request again, so the update runs then. On Windows, which has no file trigger,
it also starts the update task.

These kinds are not runs:

- `path-monitor` runs until it is cancelled. Holding the lock would block
  every update while one is open; an update ends it, as a restart does.
- `device-config-backup`, `device-config-push-plan` and `wmi-inventory` only
  read, fail cleanly and are run again.
- Synchronous requests (cable test, a single ping or DNS lookup), the iperf
  server and TFTP sessions are not jobs. A restart ends them like any other
  restart.

A test fails when a registered job kind is missing from this list.

If the lock file cannot be opened (for example, the data directory is
unwritable), the daemon logs `update.run_lock_unavailable` and lets the run
start. The lock exists to protect runs from updates, not to stop the
appliance from measuring.

### 5. Health

An update is healthy when `/__version` on the daemon's own port reports the
target version and a non-empty `uiBuildHash`. Anything else rolls back.

A new version that is still changing its database has no port yet. It names its
step on the instance lock, and the update waits for up to 30 minutes, as long as
the step gets on. After 60 seconds without progress it rolls back (roots
`update.StartLimit`, and ADR-0006 for what counts as progress).

### 6. API

The shape is shared with NIAC:

| Route | Access | Behavior |
| --- | --- | --- |
| `GET /api/v1/update` | Any authenticated user | Returns settings, availability (only while checking is on), the last attempt from `update-status.json`, `requestPending`, `runActive`, and `updater`: why the trigger would not take a request, or null. While updates are not off, `undone` names a newer release whose update was undone, why, and whether automatic runs leave it alone. |
| `PUT /api/v1/update/settings` | Admin, CSRF | |
| `POST /api/v1/update/check` | Admin, CSRF, endpoint rate limit | 409 when checking is off. |
| `POST /api/v1/update/install` | Admin, CSRF, endpoint rate limit | 409 unless a newer release was found and the trigger is ready. 202 once the request is written. |
| `GET /api/v1/update/changelog` | Any authenticated user, endpoint rate limit | The notes up to the newer release. 409, with no request, while the mode is off or nothing newer was found. |
| `GET /api/v1/update/undone/log` | Admin | The last lines the undone release logged, never on Windows. No redaction is certain, so no other role, backup or support bundle gets them. |
| `POST /api/v1/update/rollback` | Admin, step-up, CSRF, endpoint rate limit | 409 when no replaced release is kept (never on Windows), or the trigger is not ready. |

The daemon logs `update.settings_changed`, `update.requested` and
`update.skipped`. Roots logs the rest.

## Consequences

- The state copy covers the data directory only. The configuration and
  keyring in `/etc/seed`, and a `database.path` outside the data directory,
  are not rolled back with the binary. A release that migrates them must stay
  readable by the previous release.
- Stored results do not record the Seed version that produced them. Jobs,
  autotest and speed test rows carry no build version, so a result taken just
  before an update cannot be told apart from one taken after it. This decision
  does not add that column.
- macOS: the CLI's root layout defaults to `/var/lib/seed`, but the daemon
  works in `/usr/local/seed` (#4175). The update job and the installer
  scripts pass `--workdir /usr/local/seed`.
- macOS: once loaded, the update job is not reloaded by later packages, so a
  change to `com.seed.update.plist` takes effect only after a reboot or a
  manual `launchctl bootout` and `bootstrap`.
- Windows: an in-place update replaces only `seed.exe`. The scheduled task,
  firewall rule and ACL that the `.msi` set stay at the first-installed
  version (#4174).
- Installs from the tarball or `seed install` have no update trigger. The
  verb refuses them (`ErrUnsupportedInstall`) except on macOS, where the
  binary path matches the `.pkg`.
