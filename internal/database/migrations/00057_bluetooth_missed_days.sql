-- 00057_bluetooth_missed_days.sql: a Bluetooth device is deleted after enough
-- days on which Seed scanned and did not hear it, instead of by the date it was
-- last heard, which deleted all of them once Seed had been off for longer than
-- the period (D-SEED-327).
--
-- missed_days counts those days since the device was last heard. The trigger
-- sets it back, so that an older Seed that hears the device does so too.
--
-- bluetooth_scan_days has every day (UTC) that was counted. A day counts once
-- ever, whichever way the clock goes.

-- +goose Up
-- older Seed works: 0.308.0, whose code opened a migrated database, stored a
-- Bluetooth scan, which set missed_days back, and ran its cleanup, which still
-- goes by the date; then this version went on with the same database
PRAGMA user_version = 56;
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE bluetooth_devices ADD COLUMN missed_days INTEGER NOT NULL DEFAULT 0;

CREATE TABLE bluetooth_scan_days (day TEXT NOT NULL PRIMARY KEY) STRICT;

-- +goose StatementBegin
CREATE TRIGGER bluetooth_device_heard AFTER UPDATE OF last_seen ON bluetooth_devices
BEGIN UPDATE bluetooth_devices SET missed_days = 0 WHERE address = NEW.address; END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER bluetooth_device_heard;
DROP TABLE bluetooth_scan_days;
ALTER TABLE bluetooth_devices DROP COLUMN missed_days;
