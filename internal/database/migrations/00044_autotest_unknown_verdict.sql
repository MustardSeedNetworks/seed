-- 00044_autotest_unknown_verdict.sql — an AutoTest verdict may be unknown
-- (seed#4132).
--
-- A run where no stage could answer, or where the worst a stage reached was
-- "the check could not run", is graded unknown rather than pass or fail. The
-- verdict CHECK is widened to admit it. SQLite cannot alter a CHECK, so the
-- table is rebuilt; nothing references it, so the rebuild runs in goose's
-- transaction. Stored rows keep the verdict they were graded with.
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
				stages      TEXT NOT NULL
			) STRICT;
INSERT INTO autotest_results_new SELECT * FROM autotest_results;
DROP TABLE autotest_results;
ALTER TABLE autotest_results_new RENAME TO autotest_results;
CREATE INDEX idx_autotest_results_started_at ON autotest_results(started_at);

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
INSERT INTO autotest_results_old SELECT * FROM autotest_results;
DROP TABLE autotest_results;
ALTER TABLE autotest_results_old RENAME TO autotest_results;
CREATE INDEX idx_autotest_results_started_at ON autotest_results(started_at);
