-- 00063_polling_target_networks.sql: a polling target that a scan added belongs to the
-- network in which it was found, and is polled only there (D-SEED-366). One that a person
-- added has none and is polled on every network.
--
-- network_prefix is the range of this computer's interface there, network_gateway_mac the
-- MAC address of the gateway, 'none' if there is none. Both are '' until a scan has heard
-- the device of a target that was there before this migration. device_mac is the MAC address
-- of the device, '' if it is not known, as behind a router.
--
-- edited is 1 if a person has changed a found target.
--
-- Nobody noted who added a target. It counts as found if Seed knows a device at its
-- address, and as edited, as a person may have. Two such targets for one address both stay.

-- +goose Up
-- older Seed works: 0.310.0, whose code opened a migrated database, added a target, and
-- listed, edited and polled that and a found one; this version went on with that database
PRAGMA user_version = 56;
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE polling_targets ADD COLUMN found INTEGER NOT NULL DEFAULT 0 CHECK (found IN (0,1));
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE polling_targets ADD COLUMN network_prefix TEXT NOT NULL DEFAULT '';
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE polling_targets ADD COLUMN network_gateway_mac TEXT NOT NULL DEFAULT '';
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE polling_targets ADD COLUMN device_mac TEXT NOT NULL DEFAULT '';
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE polling_targets ADD COLUMN edited INTEGER NOT NULL DEFAULT 0 CHECK (edited IN (0,1));
UPDATE polling_targets SET edited = 1, found = ip_address IN (SELECT ip_address FROM devices);
-- silent: an install has thousands of targets, and none has a network yet
CREATE UNIQUE INDEX idx_polling_targets_found
	ON polling_targets(client_id, ip_address, network_prefix, network_gateway_mac) WHERE network_prefix <> '';

-- +goose Down
DROP INDEX idx_polling_targets_found;
ALTER TABLE polling_targets DROP COLUMN edited;
ALTER TABLE polling_targets DROP COLUMN device_mac;
ALTER TABLE polling_targets DROP COLUMN network_gateway_mac;
ALTER TABLE polling_targets DROP COLUMN network_prefix;
ALTER TABLE polling_targets DROP COLUMN found;
