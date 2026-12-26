-- 00060_device_hearing.sql: a device that answered SNMP only cannot be heard while
-- Seed has no SNMP credential, so its silence counts no missed day then (D-SEED-327).
-- snmp_only says how the device was heard last. Nobody noted it before, so it is set for
-- the devices that it can be true for: those without a MAC address. Hearing one corrects
-- it.
--
-- missed_on is the last day (UTC) that was counted for the device. Settings tells by
-- it which devices Seed has not looked for in a long time.

-- +goose Up
-- older Seed works: 0.309.0, whose code opened a migrated database, stored a known
-- and a new device and the findings of a scan; the trigger set missed_days back, and
-- this version went on with that database. 0.308.0 did the same
PRAGMA user_version = 56;
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE devices ADD COLUMN snmp_only INTEGER NOT NULL DEFAULT 0;
UPDATE devices SET snmp_only = 1 WHERE COALESCE(mac_address, '') = '' AND network_id IS NOT NULL;
-- silent: adding a column without a default changes only the schema
ALTER TABLE devices ADD COLUMN missed_on TEXT;

-- +goose Down
ALTER TABLE devices DROP COLUMN missed_on;
ALTER TABLE devices DROP COLUMN snmp_only;
