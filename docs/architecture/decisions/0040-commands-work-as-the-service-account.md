# 0040. Commands work as the service account

- Status: accepted
- Date: 2026-12-22

## Context

An administrator runs `seed backup`, `restore`, `setup` and similar commands with
sudo. They work on files that belong to the service account, at paths from a
config it writes. That work needs the service's rights, not root's, and what it
leaves behind has to be the service's.

## Decision

A command that works on the install's files gives up root for good and continues
as the account that owns them, through `roots/pkg/runas`.

The config says where the files are, so root reads it first, with
`runas.ReadFile`: only a regular file that the service account could read too.
Then:

1. Open the administrator's own files: the archive to read or to write.
2. Refuse a change while an update has to be finished (`CheckFinished` in
   `roots/pkg/update`). Its record is root's. This only reads.
3. Give up root. The account is the first one on the path that is not root, so a
   link the service account made cannot name another.
4. Keep updates away (`HoldData`) and take the instance lock.
5. Work.

`seed restore` therefore extracts and saves the previous state in the data
directory, where the account can write, not beside the backup. If it is killed, a
copy of the database stays there; the next restore or start of Seed removes it. On
Windows nothing is given up and they stay beside the backup: the service starts on
no data directory with a file that an administrator's own account can open.

On a new machine without a config directory there is no lock to hold. A start of
Seed at that moment can remove the restore's working folder; the restore then
fails and has changed nothing.

`seed serve` cannot give up root the same way: it needs raw sockets, and on
Linux the package's unit grants them to the service account. So as root it
starts only where no other account controls its files. Before it creates
anything it asks `runas.Controller` about every file and folder that its flags,
environment, config and defaults name, and about root's home, where it unpacks
iperf3 and which `sudo` may leave as the caller's. If an account controls one of
them, Seed ends, names it and the account, and says how to go on: start the
service, or run Seed as that account. `daemonPaths` lists the places, and a test
fails when Seed gains a flag, an environment variable or a config field that the
list does not account for.

A folder of root's that everyone may write, such as a container's shared volume,
names no account. `serve` as root starts there and trusts the volume completely:
whoever can write to it can act as root through Seed. It prints a warning that
names the folder. Keep such a volume to accounts you would give root.

The same goes for a folder that does not exist yet below a sticky one such as
`/tmp`: another account could make it first.

## Consequences

- `sudo ./seed` in a checkout is refused. A binary built from source gets its
  capabilities with `setcap`.
- What a command writes belongs to the service without any change of owner. The
  code that handed files over is gone.
- A command can read and write only what the service can. `backup` makes the
  refusals it can know before it creates the archive. A later failure may leave an
  empty file where the service account may not delete it, and says so.
- `restore` replaces everything or nothing. It cannot write a certificate or key
  into a folder that only root can write, so it refuses there.
- On macOS and Windows the service runs as root and as SYSTEM, so nothing
  changes there.
- `status`, `logs` and `export` only read, and keep the caller's rights.
- A config that is a link leading out of the service's directory is refused. Name
  the real path with `--config`.
- The updater's own steps stay root's: they replace the program. They work on
  copies in `/var/lib`, which only root can write.
