-- 00061_device_ipv6_addresses.sql: the IPv6 addresses at which a device was heard
-- (D-SEED-365). devices has its IPv4 address only. Each scan asks them, also after a
-- restart and after one unanswered question, so that a device that uses only IPv6 does
-- not count as gone while it is there.
--
-- last_heard and last_asked are times in UTC. A scan asks a few addresses of each device,
-- those asked longest ago first. A link-local address can be at two devices, each at its
-- own site.

-- +goose Up
-- older Seed works: 0.310.0, whose code opened a migrated database and stored a known
-- device; its addresses stayed, and went with the device when that was deleted
PRAGMA user_version = 56;
CREATE TABLE device_ipv6_addresses (
	device_id  TEXT NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
	address    TEXT NOT NULL,
	last_heard TEXT NOT NULL,
	last_asked TEXT NOT NULL,
	PRIMARY KEY (device_id, address)
) STRICT, WITHOUT ROWID;
CREATE INDEX idx_device_ipv6_addresses_address ON device_ipv6_addresses(address);
-- A device that ARP heard last counts as silent when ARP is; its link-local address may
-- never have been learned. One stored before does not, until it is heard again.
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE devices ADD COLUMN heard_over_ipv4 INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE devices DROP COLUMN heard_over_ipv4;
DROP TABLE device_ipv6_addresses;
