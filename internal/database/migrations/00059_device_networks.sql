-- 00059_device_networks.sql: Seed knows in which network a device was heard, and
-- counts the days on which it scanned that network and did not hear the device
-- (D-SEED-327). Nothing is deleted by them yet.
--
-- A network is the address range that is swept at once, a /24 or less, together
-- with the MAC address of the gateway, which tells two sites with the same
-- addresses apart. network_id is NULL where that is not known.
--
-- device_scan_days has every day (UTC) that was counted for a network. The trigger
-- sets missed_days back when the device is heard, whoever stores it. Saving a device
-- that was not heard writes the same time again, in the same second if not to the
-- letter, and so does not.
--
-- Until 0.240.0 a device could get several records, one for each spelling of its MAC
-- address among others. They become the one that Seed goes on with, the one heard
-- last. A record whose ID is the MAC of another device is no such record.

-- +goose Up
-- older Seed works: 0.308.0, whose code opened a migrated database, stored a known
-- and a new device and the findings of a scan, and listed the devices; the trigger set
-- missed_days back, and this version went on with that database
PRAGMA user_version = 56;

CREATE TABLE device_networks (
	id          INTEGER PRIMARY KEY,
	prefix      TEXT NOT NULL,
	gateway_mac TEXT NOT NULL,
	UNIQUE (prefix, gateway_mac)
) STRICT;

CREATE TABLE device_scan_days (
	network_id INTEGER NOT NULL REFERENCES device_networks(id) ON DELETE CASCADE,
	day        TEXT NOT NULL,
	PRIMARY KEY (network_id, day)
) STRICT;

CREATE TEMP TABLE device_merge (from_id TEXT PRIMARY KEY, to_id TEXT NOT NULL) STRICT;
-- silent: reads devices only, of which an install has thousands
INSERT INTO device_merge
SELECT id, kept FROM (
	SELECT id, first_value(id) OVER (
		PARTITION BY mac ORDER BY COALESCE(mac_address, '') = '', last_seen DESC, id
	) AS kept
	FROM (
		SELECT id, mac_address, last_seen, CASE
			WHEN COALESCE(mac_address, '') <> '' THEN upper(mac_address)
			WHEN id LIKE '__:__:__:__:__:__' THEN upper(id)
		END AS mac
		FROM devices
	)
	WHERE mac IS NOT NULL
)
WHERE id <> kept;
-- silent: a row for each extra record
CREATE INDEX temp.device_merge_to ON device_merge(to_id);

-- Of a CVE that several of the records have, a person's decision stays, then one that
-- is open. The history of the others goes to it.
CREATE TEMP TABLE finding_merge (from_id INTEGER PRIMARY KEY, to_id INTEGER NOT NULL) STRICT;
-- silent: reads the findings of the devices above only
INSERT INTO finding_merge
SELECT id, kept FROM (
	SELECT v.id, first_value(v.id) OVER (
		PARTITION BY COALESCE(m.to_id, v.device_id), v.cve_id
		ORDER BY CASE v.status WHEN 'ignored' THEN 0 WHEN 'acknowledged' THEN 1 WHEN 'new' THEN 2 ELSE 3 END,
			m.to_id IS NOT NULL, v.id
	) AS kept
	FROM device_vulnerabilities v LEFT JOIN device_merge m ON m.from_id = v.device_id
	WHERE v.device_id IN (SELECT from_id FROM device_merge) OR v.device_id IN (SELECT to_id FROM device_merge)
)
WHERE id <> kept;
-- silent: a row for each finding that another one replaces
CREATE INDEX temp.finding_merge_to ON finding_merge(to_id);

UPDATE vulnerability_status_history
SET vulnerability_id = (SELECT to_id FROM finding_merge WHERE from_id = vulnerability_id)
WHERE vulnerability_id IN (SELECT from_id FROM finding_merge);

UPDATE device_vulnerabilities SET
	detected_at = min(detected_at, (
		SELECT min(o.detected_at) FROM device_vulnerabilities o
		JOIN finding_merge f ON f.from_id = o.id WHERE f.to_id = device_vulnerabilities.id
	)),
	notes = COALESCE(notes, (
		SELECT min(o.notes) FROM device_vulnerabilities o
		JOIN finding_merge f ON f.from_id = o.id WHERE f.to_id = device_vulnerabilities.id
	))
WHERE id IN (SELECT to_id FROM finding_merge);

DELETE FROM device_vulnerabilities WHERE id IN (SELECT from_id FROM finding_merge);

UPDATE device_vulnerabilities
SET device_id = (SELECT to_id FROM device_merge WHERE from_id = device_id)
WHERE device_id IN (SELECT from_id FROM device_merge);

UPDATE alerts
SET device_id = (SELECT to_id FROM device_merge WHERE from_id = device_id)
WHERE device_id IN (SELECT from_id FROM device_merge);

UPDATE devices SET first_seen = min(first_seen, (
	SELECT min(o.first_seen) FROM devices o JOIN device_merge m ON m.from_id = o.id WHERE m.to_id = devices.id
))
WHERE id IN (SELECT to_id FROM device_merge);

DELETE FROM devices WHERE id IN (SELECT from_id FROM device_merge);
UPDATE devices SET mac_address = upper(mac_address) WHERE mac_address <> upper(mac_address);

-- silent: a temporary table with a row for each extra record
DROP TABLE temp.finding_merge;
-- silent: a temporary table with a row for each extra record
DROP TABLE temp.device_merge;

-- silent: adding a column with a constant default changes only the schema
ALTER TABLE devices ADD COLUMN network_id INTEGER REFERENCES device_networks(id);
-- silent: adding a column with a constant default changes only the schema
ALTER TABLE devices ADD COLUMN missed_days INTEGER NOT NULL DEFAULT 0;

-- +goose StatementBegin
CREATE TRIGGER device_heard AFTER UPDATE OF last_seen ON devices
WHEN unixepoch(NEW.last_seen) IS NOT unixepoch(OLD.last_seen)
BEGIN UPDATE devices SET missed_days = 0 WHERE id = NEW.id; END;
-- +goose StatementEnd

-- +goose Down
DROP TRIGGER device_heard;
ALTER TABLE devices DROP COLUMN missed_days;
ALTER TABLE devices DROP COLUMN network_id;
DROP TABLE device_scan_days;
DROP TABLE device_networks;
-- The records that became one stay one.
