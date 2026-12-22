-- 00050_webauthn_credential_name.sql — the name a user gives each passkey,
-- shown on the account page where they list, rename and remove them
-- (UI-AUTH-SEED, #4348). A passkey enrolled before names existed is called
-- "Passkey" until its owner renames it.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
ALTER TABLE webauthn_credentials ADD COLUMN name TEXT NOT NULL DEFAULT 'Passkey';

-- +goose Down
ALTER TABLE webauthn_credentials DROP COLUMN name;
