-- 00047_snmp_observations_latest_index.sql — the newest observation of each
-- (client, target, kind) is one index seek (D-SEED-164, D-SEED-168).
--
-- The alert pipeline primes its state at start from every target's latest
-- observation of each kind. idx_snmp_observations_target (target_id,
-- observed_at) could not answer that: a target that never reports a kind
-- walked all of that target's rows looking for one. Nothing filters on
-- target_id alone, so the new index replaces it rather than adding a fourth.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
-- writes: snmp_observations
DROP INDEX idx_snmp_observations_target;
CREATE INDEX idx_snmp_observations_latest
	ON snmp_observations(client_id, target_id, kind, observed_at);

-- +goose Down
DROP INDEX idx_snmp_observations_latest;
CREATE INDEX idx_snmp_observations_target ON snmp_observations(target_id, observed_at);
