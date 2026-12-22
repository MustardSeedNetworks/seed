-- 00050_device_authorizations.sql — the class an operator gives a discovered
-- device (S6-3d), keyed by hardware address.
--
-- No reference to devices: that table is a cache of what discovery heard and
-- is purged of inactive rows, while a decision about a device must still
-- stand when the device comes back. A device with no row is unknown.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
CREATE TABLE device_authorizations (
    mac    TEXT NOT NULL PRIMARY KEY,
    class  TEXT NOT NULL CHECK (class IN ('authorized','neighbor','flagged','unauthorized')),
    set_by TEXT NOT NULL,
    set_at TEXT NOT NULL
) STRICT;

-- +goose Down
DROP TABLE device_authorizations;
