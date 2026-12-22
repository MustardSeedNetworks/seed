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
