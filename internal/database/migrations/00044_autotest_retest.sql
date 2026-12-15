-- 00044_autotest_retest.sql — unknown verdicts and re-test links for
-- AutoTest records (seed#4132).
--
--   * A run where no stage could answer, or where the worst a stage reached
--     was "the check could not run", is graded unknown rather than pass or
--     fail, so the verdict CHECK admits it. Stored rows keep their verdict.
--   * previous_id names the earlier record of the same jack label and asset
--     tag that a labelled run re-tests; '' for none. It has no foreign key:
--     an imported record may name one this Seed never stored. The label index
--     serves the lookup a new run makes.
--
-- SQLite cannot alter a CHECK, so the table is rebuilt; nothing references
-- it, so the rebuild runs in goose's transaction.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
CREATE TABLE autotest_results_new (
				id          TEXT NOT NULL PRIMARY KEY,
				interface   TEXT NOT NULL,
				jack_label  TEXT NOT NULL DEFAULT '',
				asset_tag   TEXT NOT NULL DEFAULT '',
				verdict     TEXT NOT NULL CHECK (verdict IN ('pass', 'warn', 'fail', 'unknown')),
				started_at  TEXT NOT NULL,
				duration_ms INTEGER NOT NULL CHECK (duration_ms >= 0),
				stages      TEXT NOT NULL,
				previous_id TEXT NOT NULL DEFAULT ''
			) STRICT;
INSERT INTO autotest_results_new
  (id, interface, jack_label, asset_tag, verdict, started_at, duration_ms, stages)
  SELECT id, interface, jack_label, asset_tag, verdict, started_at, duration_ms, stages
  FROM autotest_results;
DROP TABLE autotest_results;
ALTER TABLE autotest_results_new RENAME TO autotest_results;
CREATE INDEX idx_autotest_results_started_at ON autotest_results(started_at);
CREATE INDEX idx_autotest_results_label ON autotest_results(jack_label, asset_tag, started_at);

-- +goose Down
DELETE FROM autotest_results WHERE verdict = 'unknown';
CREATE TABLE autotest_results_old (
				id          TEXT NOT NULL PRIMARY KEY,
				interface   TEXT NOT NULL,
				jack_label  TEXT NOT NULL DEFAULT '',
				asset_tag   TEXT NOT NULL DEFAULT '',
				verdict     TEXT NOT NULL CHECK (verdict IN ('pass', 'warn', 'fail')),
				started_at  TEXT NOT NULL,
				duration_ms INTEGER NOT NULL CHECK (duration_ms >= 0),
				stages      TEXT NOT NULL
			) STRICT;
INSERT INTO autotest_results_old
  SELECT id, interface, jack_label, asset_tag, verdict, started_at, duration_ms, stages
  FROM autotest_results;
DROP TABLE autotest_results;
ALTER TABLE autotest_results_old RENAME TO autotest_results;
CREATE INDEX idx_autotest_results_started_at ON autotest_results(started_at);
