# The Seed

> Portable network diagnostic appliance with real-time web UI.

[![CI](https://github.com/MustardSeedNetworks/seed/actions/workflows/ci.yml/badge.svg)](https://github.com/MustardSeedNetworks/seed/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/MustardSeedNetworks/seed?logo=github)](https://github.com/MustardSeedNetworks/seed/releases/latest)
[![CodeQL](https://github.com/MustardSeedNetworks/seed/actions/workflows/codeql.yml/badge.svg)](https://github.com/MustardSeedNetworks/seed/actions/workflows/codeql.yml)
[![OpenSSF Scorecard](https://api.securityscorecards.dev/projects/github.com/MustardSeedNetworks/seed/badge)](https://scorecard.dev/viewer/?uri=github.com/MustardSeedNetworks/seed)
[![Go Reference](https://pkg.go.dev/badge/github.com/MustardSeedNetworks/seed.svg)](https://pkg.go.dev/github.com/MustardSeedNetworks/seed)
[![Go Report Card](https://goreportcard.com/badge/github.com/MustardSeedNetworks/seed)](https://goreportcard.com/report/github.com/MustardSeedNetworks/seed)
[![License: BSL 1.1](https://img.shields.io/badge/License-BSL%201.1-blue.svg)](LICENSE)

The Seed is a network diagnostic appliance from **Mustard Seed Networks**.
Plug it into any network jack and the web UI shows link status, switch
information, DHCP/DNS health, gateway reachability, Wi-Fi radio conditions,
and security posture in real time. It runs on Linux, macOS (Apple silicon only) and Windows.

## What it does

- **Wired diagnostics** — link, DHCP, DNS, gateway, VLAN, path analysis, SNMP
  polling and topology.
- **Wi-Fi troubleshooting** — signal and SNR on the connected SSID, neighbour
  AP scan, channel utilization. Coverage mapping and AP placement are a
  different product: Seed answers "why is this client having a bad time
  here", not "where should the APs go".
- **Security posture** — insecure-service and guest-network checks,
  vulnerability scanning against CISA KEV and CVE feeds.
- **Reporting** — scheduled reports, exports and alert history.

## Features

- **Real-time diagnostics** — live updates over WebSocket
- **Link status** — speed, duplex, advertised capabilities, flap counts
- **Switch discovery** — LLDP / CDP / EDP / FDP / Foundry
- **DHCP analysis** — phase timing breakdown (Discover/Offer/Request/Ack)
- **DNS testing** — forward + reverse lookups with timing
- **Gateway health** — ping, traceroute, latency tracking
- **VLAN detection** — tagged and native VLAN identification
- **Wi-Fi** — signal, SNR, neighbour APs, channel utilization (nl80211)
- **Path discovery** — multi-hop topology mapping
- **Health checks** — TCP / UDP / HTTP probes with thresholds
- **Vulnerability scanning** — CISA KEV + CVE feeds
- **Threshold alerts** — configurable green / yellow / red indicators
- **Modern UI** — Tailwind v4 design system, dark/light themes, mobile-responsive
- **i18n-ready** — translated UI namespaces
- **Secure** — HTTPS only with an operator-provided or self-signed certificate; password-only after first-run setup

## Quick Start

### Prerequisites

- Linux or Windows on x86-64 or arm64, or macOS on Apple silicon (arm64 only)
- Go 1.27+
- Node.js 26+
- libpcap-dev

### Hardware notes

| Capability              | Recommended adapter                      |
| ----------------------- | ---------------------------------------- |
| Basic diagnostics       | any                                      |
| Wi-Fi visibility        | nl80211-compatible (Intel AX200/210)     |
| Cable diagnostics (TDR) | Intel I350/I210 or Broadcom BCM5719/5720 |

See [HARDWARE.md](HARDWARE.md) for the full compatibility matrix.

The Seed needs raw-socket access for ARP scanning and packet capture. The
packages set this up: the Linux service runs as the `seed` user with the
capabilities it needs, and the macOS and Windows services run as root and
SYSTEM. Only a binary you built yourself needs it, on Linux either:

```bash
# once after each build
sudo setcap cap_net_raw,cap_net_admin=+ep ./seed
./seed
```

As root, Seed starts only where its files are all in folders of root's. In a
checkout under your home it refuses, and says which folder is the reason.

The ICMP ping sweep is the exception: where a raw socket is refused it falls back
to the unprivileged datagram ICMP socket, which macOS always allows and Linux
allows for any process whose group is inside `net.ipv4.ping_group_range`. Where
neither is available the sweep does not run, and the discovery status stops
listing `icmp` as an active method rather than reporting a scan that never
happened.

### What it does on its own

Discovery runs without a Settings visit: it listens for LLDP, CDP and EDP, and
sweeps the active interface's subnet with ARP and ICMP at startup, on an
interface change, and every 60 seconds after that. What answers is profiled
lightly — the quick port list plus name resolution — so a device arrives with a
type rather than a bare address.

The sweeps that act more loudly on the network wait for you: the full port scan,
traceroute and SNMP queries are off until enabled, and SNMP also needs a
credential in the vault. First-run setup offers to store one read community
after the admin password is set — the field is empty, no community is
suggested, and skipping it leaves the vault as it was. `seed platform` prints
the same list for the machine it runs on, and the interval is a slider in
Settings → Network & Discovery.

### Install + run

```bash
git clone https://github.com/MustardSeedNetworks/seed.git
cd seed
make build            # builds frontend + backend in one step
sudo setcap cap_net_raw,cap_net_admin=+ep ./seed   # Linux only
./seed                # listens on https://localhost:8443
```

Or grab an artifact from the [releases page](https://github.com/MustardSeedNetworks/seed/releases):
`.deb`/`.rpm`/`.tar.gz` for Linux (amd64 and arm64), the `.msi` (x64) or a
`.zip` for Windows, or on macOS the `.pkg`. Packages are built only by `release.yml` on a tag — there is
no local packaging target.

Supported Linux systems: Ubuntu 24.04 LTS or later, Debian 13 or later, RHEL 10
and its rebuilds (Rocky, AlmaLinux), and the Fedora releases that Fedora still
supports; x86_64 and ARM64.

On macOS, Seed supports **Apple silicon (arm64) only**; there is no Intel build.
Install the `.pkg`, which puts Seed in `/usr/local/seed` and starts it as a
launchd daemon. Upgrading keeps your config (`/etc/seed`), data and certificates
(`/usr/local/seed/data` and `certs`). The `.pkg` is Developer ID signed and
notarized by Apple, so you can double-click it in Finder. The same install from
Terminal:

```bash
sudo installer -pkg seed-<version>-darwin-arm64.pkg -target /
```

The `.pkg` includes the Wi-Fi helper, so Wi-Fi scanning works on macOS: approve
the Location Services prompt for Seed Wi-Fi Helper when it appears. See
[`docs/DISTRIBUTION.md`](docs/DISTRIBUTION.md) for how to verify the package.

On Windows, run the `.msi`. It installs `seed.exe` to `C:\Program Files\Seed`
and registers the service, and the service keeps its config, database, logs,
certificates and setup code under `C:\ProgramData\Seed`, readable only by
SYSTEM and Administrators. It adds a firewall rule for port 8443 on the Domain
and Private profiles only (`FIREWALL=0` skips it), trusts Seed's certificate
(`TRUSTCERT=0` skips it), and when Npcap is missing offers the official Npcap
installer, which packet capture needs. Uninstalling keeps
`C:\ProgramData\Seed` unless you pass `PURGE=1`, which deletes the license with
all other data, so keep the license key. While an update is unfinished,
uninstalling fails: run `seed update` as administrator first, or uninstall with
`msiexec /x <msi> PURGE=1` to delete everything without finishing it. For an unattended install:
`msiexec /i seed-<version>-windows-amd64.msi /qn`. The MSI is not code-signed
yet, so SmartScreen warns before it runs.

On Windows, a link (symbolic link or junction) inside the data folder isn't
supported: the service doesn't start with one, and an update is refused.

After install, Seed is in the app menu (deb/rpm), in `/Applications` on macOS
and in the Start Menu on Windows. The entry runs `seed open`, which finds the
port the service bound and opens it in your browser, or says how to start the
service when it is stopped. On macOS,
`sudo /usr/local/seed/uninstall.sh` removes Seed and `/Applications/Seed.app`,
and keeps your data unless you add `--purge`; on Linux and Windows,
removing the package removes the entry.

### First run

1. The installers hand you the first-run link, which carries the one-time
   setup code the daemon wrote at startup: the `.msi` and the `.pkg` open it
   in your browser, and the `.deb`/`.rpm` print it. `seed setup link`, as root
   or in a terminal opened as administrator, prints it again for a fresh code.
2. Otherwise open `https://<device-ip>:8443` (accept the self-signed cert)
   and, on the seed host, copy the setup code:
   `sudo cat /var/lib/seed/setup/setup-code` for the Linux service,
   `sudo cat /usr/local/seed/setup/setup-code` on macOS (the wizard shows the
   exact path). Only someone who can read that file can
   finish setup. A code expires after 15 minutes (the wizard shows when);
   reloading the wizard writes a new one.
3. Walk the first-run setup wizard: paste the code, choose the admin
   username (`admin` is offered; any name of 1 to 64 characters without
   spaces) and create its password — there is no shipped default password.
   Passwords need at least 12 characters and must not be easy to guess; a
   long passphrase works best, or let the browser's password manager suggest
   one.

For a headless install, create the admin from the shell instead, with
`seed serve` stopped: `seed setup --generate-password` prints a random
password once, and `seed setup --password-stdin` reads one from standard
input. `--username` names the account (default `admin`). Both refuse an
install that is already set up.

### First-time TLS trust setup (optional)

Seed generates two certificates: the one it serves its UI with, and the
authority that signed it. The authority is what you trust. Its name constraints
limit it to Seed's own names (`localhost`, `seed.local` and the loopback
addresses) and its private key was discarded once it had signed, so trusting it
lets your browser open Seed without a security warning and vouches for nothing
else.

From any browser, local or remote, with no sudo: open "Browser warns this
connection is not private? Trust Seed's certificate" under the sign-in form
(or Settings > General > Trust this certificate) and download the certificate
for the computer you are browsing from:

- **macOS:** _Download for macOS_ saves `seed.mobileconfig`. Open it, approve
  it in System Settings > Privacy & Security > Profiles, and reload the page.
- **Windows:** _Download certificate (.crt)_ saves `seed.crt`. Open it and
  choose Install Certificate > Local Machine > Trusted Root Certification
  Authorities.
- **Linux:** import `seed.crt` as a trusted authority in the browser's
  certificate settings (Chrome and Firefox keep their own store).

The download is served at `/api/v1/certificate?format=macos|crt` without a
session, because the warning appears before sign-in. That makes the first
download trust on first use: before approving it, compare the SHA-256
fingerprint your operating system's certificate viewer shows with the one
`sudo seed install-ca --print-fingerprint` prints on the Seed host (on Windows, in an
elevated prompt, without `sudo`). The download refuses a certificate Seed did not
generate; `seed install-ca` doesn't trust one either. Trust the authority that issued
that one instead.

The installers also trust the certificate on the Seed host itself: the macOS
package has a pre-selected "Trust Seed's certificate on this Mac" choice under
Customize, and the `.msi` on Windows trusts it unless you pass `TRUSTCERT=0`.
Uninstalling removes that trust.

`seed install-ca` adds the certificate to this host's system store, which
curl and other command-line clients on the host read:

```bash
sudo seed install-ca
```

It finds the installed service's certificate from any directory
(`/var/lib/seed/certs/server.crt` on Linux, `/usr/local/seed/certs/server.crt`
on macOS, `%ProgramData%\Seed\certs\server.crt` on Windows) and never trusts
a certificate from the directory you run it in; pass `--cert` to trust another
file. A `seed serve` run by hand on a Linux or macOS host where the service is
installed uses that same directory. On Windows it does not start on the
service's directories: give it `--config`, `--cert-dir` and `--data-dir` of its
own.

This adds that authority to the macOS Keychain, the Linux system
CA bundle (Debian/Ubuntu via `update-ca-certificates`, RHEL/Fedora via
`update-ca-trust`), or the Windows Certificate Store. After the install
command finishes it prints the certificate's SHA-256 fingerprint. Compare
it against what your browser shows for the issuing certificate ("View
certificate → Details → Fingerprints") and against the value served at `/__version`:

```bash
sudo seed install-ca --print-fingerprint
curl -sk https://localhost:8443/__version | jq -r .tlsFingerprint
```

The two values must match.

To remove the certificate from the trust store:

```bash
sudo seed install-ca --uninstall
```

To replace both certificates, delete them, restart Seed, and trust the new
authority on this host, which also ends its trust in the old one:

```bash
sudo seed install-ca --new-certificate
sudo systemctl restart seed
sudo seed install-ca
```

Seed keeps its private key. Every other computer goes on trusting the old
authority until you remove it there, and has to trust the new one.

### Terminal steps that remain

Everyday operation needs no terminal and no sudo: Seed restarts, changes host
network settings, renews DHCP, approves host interfaces and trusts its
certificate from the UI. These
steps stay on the command line, each for a reason:

| Step                                             | Why it stays a command                                                                                                                                                       |
| ------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `sudo setcap ...`                                | Only for a binary built from source; packages need no setup.                                                                                                                 |
| `installer`, `dpkg -i`, `dnf install`, `msiexec` | Installing software on the host is the host administrator's job, not Seed's.                                                                                                 |
| `sudo cat .../setup/setup-code` (first run)      | The setup code proves you control the host. The wizard shows the exact command for your OS.                                                                                  |
| The recovery trigger file                        | The same proof, for a lost admin password. The sign-in page shows the exact command.                                                                                         |
| `sudo seed install-ca --print-fingerprint`       | Checking the certificate needs a channel the browser connection cannot fake, so it runs on the host.                                                                         |
| `sudo seed install-ca` and `--uninstall`         | Adds or removes trust in the host's own store for curl and other command-line clients. Browsers use the download in the UI.                                                  |
| `sudo seed install-ca --new-certificate`         | It cuts off every computer that trusted the old certificate, so it runs on the host, on purpose.                                                                             |
| `sudo seed interface approve NAME`               | Only where the approval helper is off (`sudo systemctl enable --now seed-interface-approve.socket` turns it on); otherwise an administrator approves an interface in the UI. |
| `sudo seed interface restore-wifi`               | Puts a Wi-Fi card back on its network after a capture that was killed. The Linux service runs it itself; by hand only when the log says so.                                  |
| `seed setup --generate-password`                 | For headless installs with no browser: creates the admin, as the wizard does, and prints a random password once.                                                             |
| `make test-e2e-niac-*`                           | Developer test targets.                                                                                                                                                      |

Stopping or disabling the approval helper on Linux does not last, because Seed's service
starts it again. To keep it off, also over upgrades, run
`sudo systemctl mask --now seed-interface-approve.socket`.

### Operating a running install

These commands read the same config and instance lock as `seed serve`, so
they work from a shell on the host without a login. Relative paths in the
config (`logs/`, `data/`, `certs/`) resolve against the daemon's working
directory, the data directory under the installed service; pass `--workdir`
if the daemon runs somewhere else.

```bash
seed status [--json]            # exit 0 running, 1 not running, 2 starting, not answering or error
seed logs [-f] [--lines N]      # end of the daemon log, or follow it
seed support-bundle [-o FILE]   # redacted diagnostics to send to support
seed backup [-o FILE]           # config, keyring, database, certificate and key
seed restore FILE               # put a backup back; asks first, keeps a pre-restore copy
seed compact-database           # give unused space inside the database back to the disk
seed reset-database             # last resort: move a damaged database aside
seed version --json             # build metadata, same keys as /__version
```

`backup` and `restore` refuse while the daemon is running (exit 2): a database
copied under a writing daemon is not a valid backup. A backup holds the
install's secrets, so it is created readable by you alone and should be kept
that way: anyone with the TLS private key in it can pose as this Seed. A
rebuilt host gets its certificate back from it, so browsers that trust it still
do. The license activation is device-bound and is not part of it. On Windows,
run both from an administrator's console.

Do not copy the data directory with hard links (`cp -al`) instead: Seed does not
start while such a copy exists, and names the file. Remove the copy, or make a real one.

#### When the database will not open

Seed refuses to start when it cannot open its database, whatever the cause: a
full disk, a permission, a failed update step or a damaged file. It leaves
`seed.db` and the files beside it where they are and logs the path, the cause
and the next step (`journalctl -u seed`, or `logs/seed.log`). The systemd
service then stays stopped until you start it, launchd retries every 30
seconds, and Windows retries twice.

- **Disk full, permissions, or another process using the file:** fix that and
  start Seed again. Nothing is lost.
- **After an update:** go back to the previous version, as described below,
  and send a support bundle.
- **A later version changed the database:** the older one refuses it if it
  cannot use it. Install the later version again, which keeps everything, or go
  back with the copy that the message names.
- **Damaged file:** restore a backup with `seed restore FILE`. With no backup,
  `seed reset-database` renames the database and its log to
  `seed.db.set-aside-<timestamp>`, and the next start creates an empty one. Users,
  history and stored device credentials are then gone from the running
  product. The administrator in `seed.json` can sign in with the password
  recorded there and no second factor; with none recorded, first-run setup
  opens again. Sign in and set the password and second factor straight away.

#### When the credential key cannot be used

Stored passwords, SNMP communities and tokens are sealed with the key in
`credential.key`, beside `seed.json`, or in `SEED_CREDENTIAL_KEY`. Seed refuses
to start when it cannot use that key, in the same way as for the database, and
leaves the file as it was. The message names the file and the cause.

- **Permissions or a full disk:** fix that and start Seed again.
- **`SEED_CREDENTIAL_KEY` missing or malformed:** set it to the key this
  install has used so far.
- **Damaged file:** put `credential.key` back from a backup, or restore the
  whole install with `seed restore FILE`.
- **Damaged file and no backup:** rename `credential.key` and start Seed. It
  creates a new key. The stored secrets cannot be recovered; enter each of them
  again.

#### Going back after an update

When an update changes the database, Seed first copies it to
`seed.db.before-upgrade-<from>-to-<to>-<timestamp>.tar.gz`, beside `seed.db`,
and logs the name. The copy holds the install's credentials and is readable by
Seed's account alone. It has everything except the raw measurements (interface
and probe samples, SNMP observations, flow records and received syslog, trap
and similar events); their hourly and daily summaries are in it. If the disk
has no room for the copy and for the change itself, Seed does not start or change
the database, and says how much space to free. While it copies and changes the
database, `seed status` says `starting:` and the step.

An update started from Settings, automatically or with `seed update` also has to
leave room to undo it. If the new version finds that there would not be enough, it
changes nothing and the previous version goes back on. Settings > About says how
much space to free, and automatic updates wait for it.

While it runs, the updater keeps that room reserved, so a new version that fills the
disk cannot prevent the way back. ZFS, and Btrfs or NTFS with compression, may not
guarantee a reservation. The update then goes on without one and logs
`update.room_not_held`.

After a new version has filled the disk, there may be no room to read the current
accounts. Seed then signs everyone out and ends every API token, and says so in
Settings > About. Make room, sign in again and create new tokens.

If the change fails part of the way and the previous version runs again before
the next try, Seed makes a second copy with what was written in between. It keeps
both until the change succeeds, and the error says which is which.

To go back:

1. Stop Seed.
2. Run `seed restore` with the copy, while the newer version is still
   installed. Do not start Seed afterwards: it would update the database again.
3. Install the previous version, then start Seed.

Keep this order: the newer version compares the copy with the updated database
and keeps access as strict as it is now. An account deactivated since the update
stays deactivated and a changed password stays changed. API tokens are not
restored; create new ones.

A failed Windows package, or a previous version installed by hand, leaves the
previous version on the updated database. If it can use that database, it starts
and nothing is lost. If it cannot, it leaves the database alone, does not start,
and names the copy: install the newer version again, or run `seed restore` with
that copy.

Before it changes anything, `seed restore` saves the updated database, raw
measurements included, beside `seed.db` (on Windows, beside the copy) as
`<copy>.pre-restore-<timestamp>.tar.gz`. If the disk has no room for that, it
stops and changes nothing. Make room and run it again. You can delete the saved
file once Seed works as it should.

What was recorded since the update is not in the copy. Seed keeps the newest
copy only. You can delete it once you are satisfied with the new version.

Treat the copy like a backup. It holds what the previous version stored, in the
form that version stored it, so a copy from a version that kept two-factor
(TOTP) secrets in plain text has them in plain text. Do not send it to anyone,
and delete any copy you moved elsewhere.

## Editions

Seed ships as one binary on three tiers — **Free**, **Starter** and **Pro**.
Entitlement is validated locally against a key you hold; nothing phones home.
See [docs/EDITIONS.md](docs/EDITIONS.md).

## Configuration

`seed.json` (and `SEED_*` env vars) configure the appliance. See
[`configs/seed.json`](configs/seed.json) for the full default config and
[`configs/README.md`](configs/README.md) for field documentation:

```json
{
  "server": {
    "port": 8443,
    "public_origin": "",
    "cert_file": "",
    "key_file": ""
  },
  "interface": { "chosen": { "name": "eth0" } }
}
```

Environment overrides for the `server` block (every other setting lives in
the config file, for example `logging.level` and `database.path`):

```bash
SEED_HTTPS_PORT=8443
SEED_PUBLIC_ORIGIN=https://seed.example.com
SEED_TLS_CERT_FILE=/etc/seed/server.crt
SEED_TLS_KEY_FILE=/etc/seed/server.key
```

An override applies while the variable is set and is not written to the config
file. Without the variable, the file's own value counts again.

Leave `cert_file` and `key_file` empty to use Seed's generated self-signed
certificate. Set both paths for an operator-provided certificate. A renewed
certificate written over those files is served to new connections within a
few seconds, without a restart; `systemctl reload seed` (SIGHUP) makes it
immediate. A pair that does not load is logged and the previous one keeps
serving. Remote
deployments that use passkeys must set `public_origin` to the exact HTTPS
origin browsers use to reach Seed.

## Architecture

```text
ui/src/              → React/TypeScript frontend (Vite)
                            ↓ npm run build
internal/api/ui/     → Built assets (embedded via go:embed)
                            ↓
cmd/seed/            → Entry point
internal/
├── api/             → HTTP/WebSocket handlers
├── database/        → SQLite store + migrations
├── network/         → Link, DHCP, DNS, cable, path probes
├── wifi/            → Wi-Fi visibility and troubleshooting
├── discovery/       → Device discovery and enumeration
├── license/         → Tier policy over the shared roots module
├── config/          → JSON + env loading
├── auth/            → JWT + first-run setup
├── logging/         → Structured logging
├── i18n/locales/    → Translation namespaces
└── version/         → Build metadata (injected via ldflags)
```

The frontend builds **directly into `internal/api/ui/`** and is embedded
via `//go:embed` — no copy step, no runtime dependency on the source tree.

## Build

| Command                     | Purpose                                                                                |
| --------------------------- | -------------------------------------------------------------------------------------- |
| `make build`                | Full build (frontend + backend)                                                        |
| `make test`                 | Go + frontend unit/integration tests                                                   |
| `make test-e2e`             | Playwright UI tests                                                                    |
| `make test-e2e-niac-link`   | First-run discovery against a NIAC scenario over veth (Linux, sudo)                    |
| `make test-e2e-niac-routed` | Target networks learned behind a routed NIAC pack over veth (Linux, sudo)              |
| `make test-snmp-niac-packs` | SNMP collectors and topology against NIAC's six packs vs their manifests (Linux, sudo) |
| `make lint`                 | golangci-lint + Biome                                                                  |
| `make security`             | govulncheck + npm audit + gitleaks                                                     |
| `make fmt-check`            | Format check (Go + TS)                                                                 |
| `make fmt-all`              | Auto-format everything                                                                 |
| `make verify`               | Full local CI gate (lint + test + security + build)                                    |

Frontend-only iteration:

```bash
cd ui
npm run dev          # http://localhost:3000 with proxy to backend
npm run lint
npm run test
npm run typecheck
npm run test:e2e     # or `make test-e2e`, which builds an isolated backend first
```

Verified versions: **Go 1.27.5**, Node.js 26.13.0; golangci-lint is the version `.github/workflows/ci.yml` pins.
Cross-platform releases (linux/macOS/windows × amd64/arm64) are built by
`release.yml` on tag push and signed with cosign keyless OIDC.

## Frontend design system

The UI uses a Tailwind v4 CSS-first theme with semantic tokens:

- [`ui/src/styles/DESIGN_SYSTEM.md`](ui/src/styles/DESIGN_SYSTEM.md) —
  full token reference (colors, typography, spacing, components)
- [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) — setup and coding conventions

## Versioning & Releases

Conventional commits drive [release-please](https://github.com/googleapis/release-please).
Tags trigger `release.yml`, which builds binaries and packages
(`.deb`/`.rpm`/`.zip`/`.tar.gz`) for Linux and Windows on amd64 and arm64 and
for macOS on arm64 (a `.tar.gz` and a `.pkg`), and attaches an SBOM, a cosign
bundle and SLSA provenance to each. Seed is not distributed through Homebrew
and will not be (owner decision, 2026-09-07). See
[`docs/DISTRIBUTION.md`](docs/DISTRIBUTION.md).

## License

[Business Source License 1.1](LICENSE) — free for non-commercial use;
commercial use requires a license. Converts to Apache-2.0 on the change
date stated in the LICENSE file.

For commercial licensing inquiries: `kris.armstrong@icloud.com`.

## Security

See [SECURITY.md](SECURITY.md) for the vulnerability-disclosure policy.

On Linux, the packages install a polkit rule that lets the `seed` account join
and leave Wi-Fi networks through NetworkManager. NetworkManager has no permission
for a single interface, so the rule also covers the computer's other interfaces.

They also install a small helper that runs as root when Seed's service sets the
address of an approved interface in systemd-networkd's or NetworkManager's own
configuration. An address nobody confirms goes away after five minutes. To take back
what Seed set, run `sudo seed interface reset NAME`;
[ADR-0036](docs/architecture/decisions/0036-password-step-up-for-host-actions.md)
has the details. Interfaces of `/etc/network/interfaces` (ifupdown), as on a Debian
server or Proxmox VE, are not supported: change them there.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md).

## Related projects

The Seed is the diagnostic appliance. Two sibling tools complete the
Mustard Seed Networks testing toolkit:

- **[stem](https://github.com/MustardSeedNetworks/stem)** — RFC-compliant network performance testing
- **[niac-go](https://github.com/MustardSeedNetworks/niac-go)** — network device simulator
