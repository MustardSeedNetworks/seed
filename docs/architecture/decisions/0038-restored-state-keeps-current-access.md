# 0038 — A restored database keeps the current access settings

Status: Accepted
Date: 2026-12-22

## Context

`seed restore`, a rollback an administrator asks for and the automatic undo of a
failed update all put an older copy of the database back. That database also
decides who may use Seed: accounts, roles, passwords, second factors, single
sign-on links and API tokens. What an administrator has changed about those
since the copy was made are decisions about people, not data to be restored.

## Decision

**Where the older copy and the current database differ, the stricter one
stands.** Before Seed starts on the copy, in one transaction:

| Setting | Result |
| --- | --- |
| Account | active only if it is active in both; one deleted since comes back deactivated |
| Role | the lower of the two |
| Password | the current one |
| Authenticator app | the current setting, on or off |
| Passkey, single sign-on link | dropped when the current account no longer has it |
| API token, `seed restore` | none are restored |
| API token, rollback or undone update | valid only if it is valid in both, so scripts keep working |

A restore signs everyone out. A rollback signs out the accounts whose settings it
changed, and everyone when the current database cannot be read.

Further rules:

- **An administrator always remains.** If the rules leave no active
  administrator, the current ones are carried into the copy with their password
  and second factors. If its schema refuses them, file recovery is the way back
  in, and Seed says so.
- **A current database that cannot be read** does not stop a restore, which is
  often meant to replace a damaged one, nor a rollback. Every API token is
  revoked, accounts are the copy's, and the command, the log or the Updates page
  asks an administrator to check them.
- **A rollback runs the step in the newer release,** through roots'
  `Updater.AfterRestore`, so it covers going back to a release that knows nothing
  of it. The older release is not started when its database cannot be changed.
- **A rollback that was cut short is finished first.** Seed does not start on a
  data directory that was being replaced, and the next `seed update`, scheduled
  or by hand, completes the rollback.
- **A rollback that fails keeps what was changed meanwhile.** When the older
  release does not come up, the newer database goes back with the access changes
  made while the older one was live, through `Updater.BeforeForward`. Accounts
  and API tokens created since the update are left as they are; ones created on
  the older release in that time are lost.
- **Nothing is migrated.** The step edits rows with plain SQL, because the copy
  may be on its way to an older release, which must find its own schema.
- **It says what it did.** What was kept goes into the restored database's audit
  log as `access.current_kept`, by account name and never with a secret.
- **The audit log goes on.** Entries written since the copy are added to it, so
  what an administrator did in between stays on record. If they cannot be read,
  Seed says so and goes ahead: a missing entry is no reason to refuse.
- **It asks first.** `seed restore` shows who can sign in afterwards and waits
  for a yes when the machine already has a database; `--yes` skips the question.
  Single sign-on settings come from the backup, so it lists the providers they
  turn on.

### The form of a two-factor secret

A secret sealed with the credential key stays sealed. A restore opens it with
the current key and seals it again with the one the backup brings; a rollback
does not replace the key. A version that cannot open a stored secret refuses the
sign-in rather than skip the second factor. Recovery is then another
administrator, or file recovery on the machine. When a start has erased a secret
that was not sealed, the older copy keeps its own, so that undoing a failed
update locks nobody out.

## Consequences

- An administrator who wants an old password or role back sets it after the
  restore. A forgotten password is what file recovery is for.
- Accounts created since the copy are gone, unless they are administrators
  carried over.
- Going back to the previous version means restoring its copy with the newer
  version still installed, since that is the version that applies these rules.
- A setting that decides access and is added to the database later must be added
  to `internal/database/access_keep.go` as well.
