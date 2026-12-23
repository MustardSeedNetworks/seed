-- 00055_webhook_error_text.sql: a webhook delivery that got no answer kept the
-- receiver's whole address in its error, and the path of that address is often
-- its credential. New errors name the host alone.
--
-- The stored log lines hold the error too, and the audit log kept the address
-- with each change of the general settings. Going through three million lines
-- took 9 to 15 s and through 100,000 entries 38 s, with Seed down. So only the
-- number of the newest is kept here, and CleanStoredAddresses works through both
-- in batches once Seed runs.

-- +goose Up
-- reads: logs, audit_log
UPDATE alert_deliveries SET error = 'Details removed by an upgrade.'
WHERE channel = 'webhook' AND error LIKE '%://%';
INSERT INTO settings (key, value, updated_at)
SELECT 'logs.old_addresses', json_object('left', newest, 'checked', newest, 'noted', newest, 'changed', 0),
	strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM (SELECT MAX(id) AS newest FROM logs) WHERE newest IS NOT NULL
UNION ALL
SELECT 'audit.old_addresses', json_object('left', newest, 'checked', newest, 'noted', newest, 'changed', 0),
	strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM (SELECT MAX(id) AS newest FROM audit_log) WHERE newest IS NOT NULL;

-- +goose Down
DELETE FROM settings WHERE key IN ('logs.old_addresses', 'audit.old_addresses');
