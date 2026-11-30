-- 00041_job_error_detail.sql — a failed job carries the fleet error shape
-- (foundation apierr, ADR-0006): error holds what happened, error_code its
-- closed-set code and error_hint the operator's next step (D-SEED-117).
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
ALTER TABLE jobs ADD COLUMN error_code TEXT;
ALTER TABLE jobs ADD COLUMN error_hint TEXT;

-- +goose Down
ALTER TABLE jobs DROP COLUMN error_hint;
ALTER TABLE jobs DROP COLUMN error_code;
