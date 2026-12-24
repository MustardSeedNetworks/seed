-- The audit log no longer keeps the user part or query of an address, the path of
-- an update source, or the user name for the mail server. The older entries are
-- looked at once more; see 00055_webhook_error_text.sql. If that has not finished,
-- what it changed so far is recorded here, since an entry can change in both. A
-- progress that cannot be read is replaced like any other.

-- +goose Up
-- writes: audit_log
INSERT INTO audit_log (action, user, resource_type, resource_id, old_value_json, new_value_json, ip_address,
	user_agent, timestamp)
SELECT 'audit.addresses_shortened', '', 'audit_log', 'webhook', '',
	json_object('entries', changed, 'unfinished', json('true')), '', '', strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM (SELECT CASE WHEN json_valid(value) THEN iif(json_type(value, '$.changed') = 'integer', value ->> 'changed', 0)
	END AS changed FROM settings WHERE key = 'audit.old_addresses')
WHERE changed > 0;
INSERT INTO settings (key, value, updated_at)
SELECT 'audit.old_addresses', json_object('left', newest, 'checked', newest, 'noted', newest, 'changed', 0),
	strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
FROM (SELECT MAX(id) AS newest FROM audit_log) WHERE newest IS NOT NULL
ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at;

-- +goose Down
SELECT 1;
