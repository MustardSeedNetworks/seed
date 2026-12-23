# ADR-0006: Schema as embedded `.sql` files, run by goose, STRICT tables

**Status:** Accepted — 2026-05-31

> **Amendment (2026-06-02):** the Phase 3 reconcile removed the
> `internal/adapters/` ring. When this is implemented (schema collapse, Phase 5),
> the `.sql` migrations live under **`internal/database/migrations/`** (a peer
> package), not `internal/adapters/store/migrations/`. Everything else (goose,
> STRICT tables, `//go:embed`) stands.
>
> **Amendment (2026-12-21, #4349):** the connection setup no longer has the
> corruption auto-rebuild listed below. It was ported from a time with no
> production data. Seed now refuses to start on a database it cannot open and
> changes nothing. Starting empty lost the history and the stored device
> credentials, and it also weakened sign-in: an empty users table restores the
> administrator from the config file, with the password recorded there and
> without the second factor, or opens first-run setup. Starting over is an
> operator's decision, made with `seed reset-database`, which moves the files
> aside and deletes none of them.
>
> **Amendment (2026-12-22, #4385):** every migration commits in one transaction
> with its version. The table rebuilds used `NO TRANSACTION` to turn foreign
> keys off, so they committed before goose recorded them, and a crash in
> between made every later start fail. The runner now has its own connection
> with foreign keys off, and no migration manages a transaction or sets a
> pragma (`TestMigrationsLeaveTheTransactionToGoose`). No `ON DELETE` rule fires
> in a migration, so one that deletes parent rows deletes their children by
> name.

## Context

The schema lives as raw SQL inside Go string literals (`internal/database/migrations.go`,
2,190 lines, ~40 tables). A homegrown up-only runner applies an ordered
`[]migrationDef{Description, Up}` slice (version = index+1, migrations immutable). This
loses all SQL tooling (highlighting, linting, formatting), is hard to diff/review (a
change is a hunk inside a 2,190-line Go blob), and accumulates fragile hand-written
table-rebuild migrations (`PRAGMA foreign_keys=OFF; CREATE …_new …`) to work around
SQLite's `ALTER` limitations.

The connection setup (`database.go`) is, by contrast, already sound: `foreign_keys=ON`,
`journal_mode=WAL`, `synchronous=NORMAL`, `busy_timeout`, `cache_size`,
`temp_store=MEMORY`, pool limits, WAL checkpoint on close, corruption auto-rebuild.

Greenfield (no production data) + the schema-collapse already decided in the blueprint
make this the right moment to change _how_ the schema is expressed.

## Decision

- **Schema/migrations move to `.sql` files**, one per migration
  (`internal/adapters/store/migrations/NNNN_description.sql`), **embedded via `//go:embed`**
  so the binary stays self-contained (same mechanism as the UI embed).
- **Runner: `github.com/pressly/goose`** (pinned), the community-standard tool — `embed.FS`
  support, up + down migrations, a versioning table, `status` command. Replaces the
  homegrown index+1 scheme.
- **Single baseline:** collapse the 2,190-line history into one clean `0001_init.sql`
  (no data to preserve); the table-rebuild dances disappear into it.
- **STRICT tables** (SQLite 3.37+) throughout the baseline — enforce declared column types.
- **Explicit constraints** in the baseline (FKs, `CHECK`, `NOT NULL`, `UNIQUE`); one
  uniform timestamp representation.
- **Connection setup ported verbatim** from `database.go` into `adapters/store` (it's correct).
- Forward-only in production; down-migrations for dev/rollback; no business logic in
  migrations; a "migrate-from-empty → assert schema" test gates drift.

## Consequences

- SQL gets first-class tooling and reviewability; migrations are real, diffable artifacts.
- One pinned dependency (`goose`) — justified against the "minimise dependencies" rule by
  the up/down + status + community-standard payoff over the homegrown runner.
- The baseline is a one-time clean cut; the data-model review (blueprint §7) happens here.
- STRICT tables may surface latent type-sloppiness in repository code — caught at the
  Phase-5 cutover, by design.
- Reference data (OUI, MIB) is split to embedded read-only stores, not the mutable DB.

## Amendment: a copy before every upgrade (2026-12-22, seed#4386)

Atomic migrations do not help when a later one fails after earlier ones were
applied, or when the new version itself is unwanted: the previous version
cannot open a newer schema. So an existing database with a pending migration is
copied first.

- **The copy is a `seed backup` archive** holding the database alone, so the
  `seed restore` of the version that wrote the database accepts it.
- **Raw measurements are left out**, always: `metric_samples`, `snmp_observations`,
  `probe_results`, `flow_records` and `listener_events` keep their tables but no
  rows. They are most of a large database, and an install whose database is
  larger than its free space could otherwise never upgrade, not even to a
  version that shrinks it. The list is `tablesWithoutRowsInUpgradeCopy`, and a
  test fails on a new table nobody has decided about.
- **No room, no upgrade.** Seed refuses to start unless the copy fits with the
  256 MB reserve of seed#4315 to spare. For a moment there are two copies, the
  rows and the archive, so it asks for both.
- **One copy is kept, the newest**, except that an upgrade that stopped part way
  keeps the copy from before it began. A later one would hold a schema no
  release has.

## Amendment: the log of a large migration (2026-12-23)

- **The write-ahead log is written back after the start.** SQLite did it at the
  commit, which took up to 10 seconds per 235 MB on a busy host, with Seed down.
  The migrating connection leaves the log, and a log above 64 MB is written back
  in the background once the database is open, then emptied (`writeBackLog`).
  Ordinary writes keep it small again once everything is written back, or after
  five attempts that wrote back only a part.
- **A stop does not wait for the rest.** The price: every stop with 64 MB or more
  of the log left costs the next start a full read of it, as after a crash.
- **So the log needs room.** Besides the copy, Seed asks, for every pending
  migration, for three times the size of the tables and indexes that it names
  (`roomForMigrations`): the new rows and the overwritten old ones in the log, and
  the new rows in the database. A migration that names a table which
  can grow to gigabytes says below `-- +goose Up` what it does with it:
  `-- writes: <table>`, or `-- reads: <table>`, which needs no room.
- **A crash leaves the log to be read again** by the next start, from its beginning. One of 5.4 GB
  took 23 to 44 seconds, and Seed gave up opening the database after 30. The first
  read now takes as long as it gets on, which the growing index of the log shows,
  and Seed gives up after 15 minutes without progress (`readLargeLog`).
