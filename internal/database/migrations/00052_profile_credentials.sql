-- 00052_profile_credentials.sql: profiles hold no credentials (D-SEED-225).
-- Saving the settings copied the health checks, credentials included, into the
-- active profile, and rows written before the credential vault can still hold
-- SNMP communities and v3 users. Health checks run from the probes table and
-- SNMP from the vault, so nothing reads either copy.
--
-- Every profile is cleaned, active or not. The alert receivers' sealed secrets
-- stay: switching to a profile needs them. New documents are cleaned as they
-- are written (config.StripProfileCredentials).

-- +goose Up
WITH RECURSIVE
hits AS (
	SELECT p.id, t.fullkey, row_number() OVER (PARTITION BY p.id ORDER BY t.id DESC) AS n
	FROM profiles p, json_tree(CASE WHEN json_valid(p.config_json) THEN p.config_json ELSE '{}' END) t
	WHERE typeof(t.key) = 'text'
		AND lower(t.fullkey) NOT LIKE '$.alerts.%'
		AND replace(lower(t.key), '_', '') IN (
			'username', 'password', 'bearertoken', 'clientid', 'clientsecret', 'binddn', 'bindpassword',
			'consumerkey', 'consumersecret', 'communities', 'v3credentials')
),
stripped(id, n, doc) AS (
	SELECT id, 0, config_json FROM profiles WHERE id IN (SELECT id FROM hits)
	UNION ALL
	SELECT s.id, s.n + 1, json_remove(s.doc, h.fullkey)
	FROM stripped s JOIN hits h ON h.id = s.id AND h.n = s.n + 1
)
UPDATE profiles
SET config_json = (SELECT doc FROM stripped s WHERE s.id = profiles.id ORDER BY s.n DESC LIMIT 1),
	row_version = row_version + 1
WHERE id IN (SELECT id FROM hits);

-- +goose Down
-- The removed values cannot be brought back.
SELECT 1;
