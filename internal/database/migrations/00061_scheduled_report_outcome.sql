-- 00061_scheduled_report_outcome.sql: how a schedule's last run went (D-SEED-393), as
-- JSON: the result, the report, when the run was due, and why it failed. NULL when
-- nobody noted it, as for every run before this version.

-- +goose Up
-- older Seed works: 0.310.0, whose code opened a migrated database, edited, ran and
-- created schedules. What it saves has no outcome, and this version went on with that
-- database. An alert that is open stays so until this version's next good run
PRAGMA user_version = 56;
-- silent: adding a column without a default changes only the schema
ALTER TABLE scheduled_reports ADD COLUMN outcome_json TEXT;

-- +goose Down
ALTER TABLE scheduled_reports DROP COLUMN outcome_json;
