# Distribution

**Product:** Seed
**Status:** Current
**Last updated:** 2026-12-14

Companion to [EDITIONS.md](EDITIONS.md), which covers what a tier grants.
This document covers how a build reaches an operator.

> This replaces a document that described distribution as locked down and
> listed a Trial/Standard/Professional/OEM tier table. Neither was true: the
> repository is public, every tagged release has been published, and the tier
> model is the one in EDITIONS.md (#2294).

---

## 1. What ships

Releases are public on GitHub. Every tag produces, for each target:

| Target | Artifact |
| --- | --- |
| Linux amd64 / arm64 | `.deb`, `.rpm`, `.tar.gz` |
| macOS arm64 (Apple silicon only) | `.pkg`, `.tar.gz` |
| Windows amd64 | `.msi`, `.zip` |
| Windows arm64 | `.zip` |

Alongside each artifact:

- a **cosign bundle** (`.cosign.bundle`) — keyless OIDC signature;
- an **SBOM** (`.sbom.json`, itself signed);
- `checksums.txt` and its bundle;
- one `seed-provenance.intoto.jsonl` for the release.

The Linux and macOS artifacts bring an iperf3 with its license text, which Seed uses
before any other. `scripts/build-iperf3.sh` builds it from the version and checksum in
`internal/diagnostics/iperf/shipped.env`. The Windows artifacts bring none, because its
authors do not support Windows officially.

There is **no macOS x86-64 build** and **no container image**. There is also
**no Homebrew tap, and there will not be one** — the `brews:` block was removed
on 2026-05-18 when the tap token proved never to have been provisioned, and the
owner closed the question on 2026-09-07. Do not re-add it.

The macOS `.pkg` is built by the `macos-pkg` job of `release.yml` on a macOS
runner, from the darwin `.tar.gz` goreleaser produced. The daemon, its iperf3 and the Wi-Fi
helper are signed with the Developer ID Application identity (hardened runtime,
secure timestamp), the package with the Developer ID Installer identity, and the
package is notarized and stapled, so Gatekeeper accepts it on a Mac that has
never seen it. A tag push without the signing secrets fails that job instead of
publishing an installer that cannot scan or open. The cosign bundle, SBOM and
provenance cover the stapled package.

## 2. How it is built

`release.yml` on a tag push, inside `goreleaser/goreleaser-cross:v1.27.1-2-v2.18.2`
pinned by digest. The frontend is built outside the container and embedded, so
every published binary reports a non-empty `uiBuildHash` at `/__version` —
that field is how you tell a release build from a bare `go build`.

Versions come from git tags, and tags come from
[release-please](https://github.com/googleapis/release-please) reading
conventional commits. Nothing is tagged by hand.

**There is no local packaging target.** `make build` produces a host binary;
`.deb`, `.rpm`, `.pkg`, `.msi`, `.tar.gz` and `.zip` are produced only by the
release workflow. A locally built package would not carry the release ldflags, the
signature or the SBOM, which is why the targets that used to exist were
removed rather than kept as a convenience.

## 3. Installing

```bash
# Debian / Ubuntu
sudo dpkg -i seed_<version>_amd64.deb

# RHEL / Fedora
sudo dnf install ./seed-<version>-1.x86_64.rpm
```

Supported Linux systems: Ubuntu 24.04 LTS or later, Debian 13 or later, RHEL 10
and its rebuilds (Rocky, AlmaLinux), and the Fedora releases that Fedora still
supports; x86_64 and ARM64.

Both install a systemd unit. Seed listens on `https://<host>:8443` and has
no plaintext listener. A plaintext request to that port, such as a browser
given `<host>:8443` without a scheme, gets a `308` redirect to the same URL
over `https://` and nothing else.

The service keeps its data in `/var/lib/seed`, reads `/etc/seed/seed.json`, and
starts with no other directory or file, because its updates copy and restore
those. To keep the data on another disk, mount the disk at `/var/lib/seed`, or
bind a directory of it there with `sudo mount --bind /your/directory /var/lib/seed`
and this line in `/etc/fstab`:

```text
/your/directory /var/lib/seed none bind,nofail,x-systemd.requires-mounts-for=/your/directory 0 0
```

The disk needs a line of its own in `/etc/fstab`.
The last option lets the bind wait for the disk: without the disk Seed does not start,
instead of starting on an empty directory. `nofail`, here and in the disk's own line,
lets the rest of the system start without it. Once the disk is back, run
`sudo systemctl start seed`. A symbolic link in
place of the directory is not supported.

The settings in `/etc/seed` can move in the same way.

A `seed` run by hand takes any `--config` and
`--data-dir`, on Windows any but the installed service's. One in a container that
does not show the service's control group, or under a copy of the unit with another
name, counts as run by hand. On macOS a
change to `/Library/LaunchDaemons/com.seed.plist` lasts until the next update,
which installs the file again.

`sudo apt remove seed` and `sudo dnf remove seed` keep the data in
`/var/lib/seed`, the settings in `/etc/seed` and the logs in `/var/log/seed`,
and a later install picks them up again. To delete them too (this deletes the
license with all other data, so keep the license key):

```bash
# Debian / Ubuntu
sudo apt purge seed

# RHEL / Fedora: rpm has no purge, so after `sudo dnf remove seed`
sudo rm -rf /etc/seed /etc/seed-policy /var/lib/seed /var/log/seed
sudo env LC_ALL=C find /var/lib -regextype posix-extended -mindepth 1 -maxdepth 1 -user 0 \
  \( -type d -regex '.*/\.seed-(rollback|moving|updating|update-([A-Z2-7]{26}|[0-9]{1,10}|replaced-data(\.new)?)|taken-[0-9a-f]{16}-old)' \
  -o -type f -regex '.*/\.(seed-taken-[0-9a-f]{16}|\.seed-taken-[0-9a-f]{16}\.tmp-[A-Z2-7]{26})' \) \
  -exec grep -q / /proc/self/mountinfo \; ! -exec grep -q ' {}[/ ]' /proc/self/mountinfo \; \
  -exec rm -rf --one-file-system --preserve-root=all {} +
sudo userdel seed
```

Installing a newer `.deb` or `.rpm` leaves the service as you set it: a running one runs
the new version, and one you stopped, disabled or masked stays so. The update units you
disabled stay disabled too. After you remove Seed, the next install starts them all again.
An update that you start with `sudo seed update` or in Settings starts a stopped service,
and so does finishing one that was cut off. To keep the service down, use
`sudo systemctl mask seed`.

Installed into a system image, the service starts at the first boot. To keep it down there,
use `systemctl mask seed` in the image: the first boot may enable a disabled unit again.

Seed refuses to be removed while an update or a rollback is unfinished, because only
the installed version can finish it. It names the command that does, and says how to
remove Seed anyway.

On macOS (Apple silicon only), install the `.pkg`. It puts the daemon in
`/usr/local/seed`, links it as `/usr/local/bin/seed` so `sudo seed …` works in
a terminal, installs `/Library/LaunchDaemons/com.seed.plist` and bootstraps
it. The daemon keeps its config in `/etc/seed`, and its database (`data/`) and
generated certificates (`certs/`) under `/usr/local/seed`, its working
directory. None of those are in the package payload, so an upgrade leaves them
untouched.

Installing a newer `.pkg` leaves the service as you set it: a running one runs the
new version, and one you stopped or disabled stays so. The update jobs you disabled
stay disabled too. After you remove Seed, the next install starts them all again.

To remove Seed, run `sudo /usr/local/seed/uninstall.sh`, which the package puts
there. It keeps your configuration and data; add `--purge` to delete them, the
license included, so keep the license key.
An update that was cut off is finished first; if that fails, nothing is removed
and the script says what to do.

The package is signed and notarized, so double-clicking it in Finder works; the
command line install is equivalent:

```bash
sudo installer -pkg seed-<version>-darwin-arm64.pkg -target /
```

It includes the Wi-Fi helper, which macOS needs before it will return network
names. Approve the Location Services prompt for Seed Wi-Fi Helper after install.

Check the signature and the notarization ticket before installing:

```bash
pkgutil --check-signature seed-<version>-darwin-arm64.pkg
spctl --assess --type install -vv seed-<version>-darwin-arm64.pkg
xcrun stapler validate seed-<version>-darwin-arm64.pkg
```

The `.tar.gz` carries the same binary with `install.sh`, `upgrade.sh` and
`uninstall.sh` for installing without the package:

```bash
mkdir seed && tar -xzf seed-<version>-darwin-arm64.tar.gz -C seed
cd seed && sudo ./install.sh
```

On Windows (amd64), run the `.msi` as an administrator. It installs the Seed
service and registers the `Seed Update` task (§5). The `.zip` carries the
binary, `configs/` and `ui/` and no installer script, and it is the only
Windows arm64 artifact.

```powershell
msiexec /i seed-<version>-windows-amd64.msi
```

If the service refuses to start, `seed service status` and `seed status` show the
reason. It is also in Event Viewer under Windows Logs > Application, source
`SeedNetworkDiagnostics`. Seed's own log file is not open yet at that point.

Verify what you installed before trusting it:

```bash
cosign verify-blob --bundle seed_<version>_amd64.deb.cosign.bundle \
  --certificate-identity-regexp 'https://github.com/MustardSeedNetworks/seed/.*' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com \
  seed_<version>_amd64.deb

curl -sk https://localhost:8443/__version | jq
```

`/__version` needs no authentication and returns `version`, `commit`,
`buildTime` and `uiBuildHash`. An empty `uiBuildHash` means the binary was not
built by the release pipeline.

## 4. Licensing at install time

Nothing to do. An unlicensed install runs as Free, and a key is applied
afterwards in **Settings → Account → License** or with `seed license`, then a
restart. The 14-day trial starts in the same places. Validation is local, so a Seed
that never reaches the internet works exactly like one that does — see
[EDITIONS.md §3](EDITIONS.md#3-validation-is-local).

A service install keeps its license in the service's config directory
(`/etc/seed` on Linux and macOS). Releases before 0.304.0 kept it under the service
account's home. Seed does not take the old file over by itself: it runs as Free
and names the file and the command in its log, in a banner on every page and in
**Settings → Account → License**. On Linux:

```bash
sudo -u seed seed license move
sudo systemctl restart seed
```

On macOS, run the command the banner shows, then restart Seed:

```bash
sudo launchctl kickstart -k system/com.seed
```

A start on a lower edition than the last run is reported in the same places and
in the audit log.

## 5. Updating

Seed makes no update request before first-run setup is complete, and the setup
wizard asks whether to check for updates. An air-gapped install that answers
off never contacts a release source. The design is
[ADR-0037](architecture/decisions/0037-in-place-update.md).

One setting, the update mode, in **Settings → About** (every role sees it and
can read the release notes; only an admin changes it, installs or rolls back)
or on the command line as root or Administrator:

| Mode | What it does |
| --- | --- |
| Off | No update request at all. |
| Check (the default) | Every six hours the daemon asks the release source for the newest release and shows a notice with its release notes when one is newer. Admins get an Install button. |
| Automatic | As Check, and once a day around 03:00 the newest release is installed. |

After an in-place update, admins also get **Roll back**, which restores the
release it replaced.

```bash
sudo seed update --mode automatic                         # install updates automatically
sudo seed update --mode check                             # show them; install from the notice
sudo seed update --mode off                               # never call out
sudo seed update --mode check --source /srv/seed-releases # a local mirror for an isolated network
sudo seed update                                          # install the newest release now
```

An `update.json` from before update modes cannot be read; Seed refuses to use
it and says how to replace it: run `sudo seed update --mode check` (add
`--source <dir or URL>` if this install updates from a mirror).

The installer asks once whether to install updates automatically, defaulting
to no (Check stays the mode):

| Package | How to choose automatic updates at install |
| --- | --- |
| `.deb` | A debconf question; noninteractive installs take "no". Preseed with `echo "seed seed/automatic-updates boolean true" \| sudo debconf-set-selections`. |
| `.rpm` | No question; choose the mode in Settings. |
| macOS `.pkg` | The unselected "Install updates automatically" choice under **Customize**. |
| Windows `.msi` | No choice; choose the mode in Settings. The MSI registers the `Seed Update` task either way. |

Every one of them sets the choice only when none is saved yet, so a reinstall
or upgrade keeps what was set in Settings.

Every install verifies the release's signature and build provenance before
anything is stopped. Seed waits while a measurement, capture, scan or device
change is running, and rolls back if the new version does not answer on
`/__version` with the expected version and a non-empty `uiBuildHash`. A
new version that is still changing its database is waited for, up to 30 minutes,
as long as it writes rows; one that writes none for a minute is undone. The
outcome of the last attempt shows on the notice.

Automatic updates leave a release that was undone alone for seven days, or, if
it did not get done with its start, until a newer release is out. Install still
tries it at once. `update-undone-log.json` beside the database holds up to five
of the last lines that release logged (not on Windows). Backups and support
bundles leave it out; do not send it to anyone who may not install updates.

A very large database on a slow disk can need more than those 30 minutes. The
update is then undone although nothing was wrong, and the old version runs on
its old data. Install that release by hand instead, where nothing limits the
time:

1. Turn automatic updates off in Settings.
2. Stop the service, for example `sudo systemctl stop seed`, and make a backup
   with `seed backup`.
3. Install the package, for example `sudo apt install ./seed_<version>_amd64.deb`.
4. Start the service if the package has not, for example
   `sudo systemctl start seed`, and leave it running. `seed status` names the
   step until Seed answers.

If Seed does not start and says that the update can need up to so many MB, free
that much and start it again. Seed measures the database for at most ten minutes,
also after an installation by hand, and then names the most it can need.

The root-owned job that installs:

| Platform | Job | Install button |
| --- | --- | --- |
| `.deb`, `.rpm` | `seed-update.service`, started by `seed-update.path` and `seed-update.timer` (`journalctl -u seed-update`) | Starts within seconds |
| macOS | `com.seed.update` (`/usr/local/seed/logs/update.log`) | Starts within seconds |
| Windows | Scheduled task `Seed Update` | Starts within seconds |

When Settings or the update notice says that updates cannot be installed from the
page, that job is missing, switched off or failed, so nothing would take the
request. Seed leaves none behind, and refuses to roll back the same way. If the job
is missing, install the newest package again. Otherwise the page shows the command
for this host, such as `sudo systemctl enable --now seed-update.path`.
`sudo seed update` works either way.

A power failure can cut an update off. A second job (`seed-update-boot.timer`, on
macOS `com.seed.update-boot`) finishes or undoes it. It runs shortly after a boot
and every five minutes from then on. While another program is installing packages on
Linux it waits for that, so a stopped service can stay down for longer.
`sudo seed update` does the same by hand. Until then Seed may refuse to start, and its
log names that command.

On Windows an update installs the release's `.msi`, so the service, the
scheduled task and folder permissions move to the new version. It keeps your
firewall choice. An install from the `.zip` takes every file the new `.zip`
ships. Uninstalling the MSI removes the task.

Limits:

- Configuration and the keyring in `/etc/seed` (or `%ProgramData%\Seed`
  outside `data`), and a `database.path` outside the default data directory,
  are not part of the state copy that rollback restores.
- macOS loads `com.seed.update` once. A later package that changes it takes
  effect after a reboot.
- An install from the tarball or `seed install` has no update job, and
  `seed update` refuses it on Linux.

## 6. Not yet true

Tracked rather than described as though it ships:

| Item | Issue |
| --- | --- |
| Raspberry Pi deployment documentation | #22 |
| Install verified from published artifacts on every supported platform | S7-1 in the v1 plan |
| Windows install validation (no host granted) | #2104 |
