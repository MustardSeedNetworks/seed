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

## Amendment: a migration shows that it gets on (2026-12-23, D-SEED-241)

Seed changes its database before it listens. An update undoes a release that
neither answers nor shows progress for 60 seconds, so a long migration has to
show some.

- **Progress is the rows a migration writes.** SQLite's pre-update hook reports
  each to the instance lock (`reportRows`). The hook is on the migrating
  connection only and is cleared afterwards, because it costs about a quarter
  more processor time. There is no timer: a migration that hangs is undone. Each
  commit, and writing the copy out to the disk, is a step of its own.
- **Emptying a large table is a migration of its own.** While rows are reported,
  SQLite removes them one by one instead of all at once: a million rows with two
  indexes took 25 s instead of 0.2 s. A migration with the line
  `-- unreported: <time on a large install>` runs without the hook, and has to
  stay far under 60 seconds. The line is for one `DELETE` without `WHERE` and
  nothing else (`TestOnlyAMigrationThatEmptiesATableGoesUnreported`).
- **Some statements report nothing**, however long they take: `CREATE INDEX`,
  `DROP INDEX`, `DROP TABLE`, `ALTER TABLE ... ADD` and `DROP COLUMN`, `VACUUM`,
  `CREATE TABLE ... AS`, and a statement with `GROUP BY`, `ORDER BY`,
  `DISTINCT`, `UNION`, a window or `NOT IN (SELECT ...)` until its first row. On
  a table that is already there each needs a line `-- silent: <reason>` right
  above it that says why it is short, with a measurement if the table can grow
  large. Otherwise split it, or do the work after the start in portions. `TestMigrationsGiveAReasonForSilentStatements`
  fails without the line. It knows forms, not meaning: an `UPDATE` that looks
  through a large table for a few rows is just as silent, so the review of a
  migration is the real check. Migrations up to 00054 were released before the
  rule.
- **The copy before an update has its indexes before its rows.** Building an index
  afterwards is one silent statement. With 25 million hourly rows on a busy
  server each took 377 to 535 s, so a healthy update would have been undone.
  Row by row it was never silent for more than 3 s. With SQLite's 2 MB of memory
  that made the copy of 5 million rows take 278 s, with 256 MB 50 s; building
  the indexes afterwards took 37 to 158 s. One run each, on a busy Mac. The
  copy takes an eighth of the free memory, 256 MB at most. Before its commit
  the rows of each table are counted and compared, and the packed copy goes to
  the disk 64 MB at a time.
- **Measuring must not take longer than an update waits.** Reading every page of
  17 GB took 24 minutes. Whether the disk has room is therefore decided from the
  size of the whole database, or by counting pages: the pages that lead to the
  rows name the others, and are about one in a hundred (7 s for a 15 GB file).
  Only the parts of long rows that do not fit into a page stay unknown. Every
  page is read only if they decide it, and after 10 minutes Seed refuses and
  names the most it can need (`withRoom`).
- **An update has to have room for its undo too (D-SEED-311).** Undoing takes two
  more copies of the data directory, and only Seed knows how much a migration adds
  to it. So the updater's own check (`update.Product.CheckUndoRoom` in roots) is
  asked together with the check for the copy, and with the same figures: an upper
  bound first, and a better one if that does not fit. Only the last refusal is told
  to the updater (`tellUpdaterNoRoom`).
- **Reading a large log after a crash** reports progress too: SQLite extends the
  log's index file for every 4096 pages it has read, and only that growth counts
  (`followLogRead`).

## Amendment: the database says which Seed may open it (2026-12-25, D-SEED-325)

An older Seed used to open a database that a newer one had changed, without
noticing. It happens when a package is installed by hand over a newer one, and
when a Windows package puts the old version back because the new one did not
start.

- **`PRAGMA user_version` is the oldest schema whose Seed may open the
  database.** Each migration after 56 sets it, in its own transaction, so the
  change and the mark cannot part. A Seed whose newest migration is at least
  that opens the database as usual. An older one refuses before it writes
  anything, exits with 78 and says what to do. A database with a schema newer
  than the Seed and no mark is refused too.
- **There is no default.** A migration declares either `older Seed works` or
  `older Seed refused`, and a test fails without it. "Works" needs evidence:
  the release that has the schema named was run on a migrated database, and the
  migration says which release and what was tried. The form is in
  `schema_mark_internal_test.go`.
- **`seed backup`, `seed restore` and `seed compact-database` use the same
  check.** The one exception is the database that a restore replaces. It may be
  newer, since that is the way back; the restore only reads who may sign in.
- **An older Seed may go on for weeks where an upgrade was cut off.** The next
  upgrade then makes a second copy, with what was written since
  (`ranSinceMigration`), whether the database has a mark or not.
- **A release with a migration that shuts the version before it out says on its
  page** to update from Settings. That way keeps everything if the update fails;
  a package installed by hand can leave the older version stopped.

Seed 0.308.0 and earlier do not check.
