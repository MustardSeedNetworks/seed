-- 00054_probe_unused_params.sql: health checks keep only the settings a check
-- uses (D-SEED-225). SQL, file share, LDAP, LTI and OPC UA checks test whether
-- the server answers, so their credentials and options were stored for nothing.
-- FHIR checks do sign in. Their credentials were stored in plain text, so they
-- are cleared and entered again, and Seed stores the new ones sealed.

-- +goose Up
-- writes: probe_results
-- Settings that cannot be read may hold credentials too. The check keeps its
-- name and address.
UPDATE probes SET params_json = '{}'
WHERE params_json IS NOT NULL AND iif(json_valid(params_json), json_type(params_json), '') <> 'object';
UPDATE probes SET params_json = json_remove(params_json,
	'$.username', '$.password', '$.ssl_mode', '$.test_query')
WHERE kind = 'sql' AND json_valid(params_json);
-- The web app stored SQL Server under a name the check does not know.
UPDATE probes SET params_json = json_set(params_json, '$.driver', 'sqlserver')
WHERE kind = 'sql' AND json_valid(params_json) AND json_extract(params_json, '$.driver') = 'mssql';
UPDATE probes SET params_json = json_remove(params_json, '$.database')
WHERE kind = 'sql' AND json_valid(params_json)
	AND lower(trim(coalesce(json_extract(params_json, '$.driver'), ''))) <> 'sqlite';
UPDATE probes SET params_json = json_remove(params_json,
	'$.share', '$.path', '$.username', '$.password', '$.domain',
	'$.test_read_performance', '$.test_write_performance', '$.test_file_size_mb')
WHERE kind = 'fileshare' AND json_valid(params_json);
UPDATE probes SET params_json = json_remove(params_json,
	'$.start_tls', '$.base_dn', '$.bind_dn', '$.bind_password', '$.search_filter')
WHERE kind = 'ldap' AND json_valid(params_json);
UPDATE probes SET params_json = json_remove(params_json,
	'$.consumer_key', '$.consumer_secret', '$.lti_version', '$.client_id', '$.deployment_id', '$.platform_url')
WHERE kind = 'lti' AND json_valid(params_json);
UPDATE probes SET params_json = json_remove(params_json,
	'$.security_mode', '$.security_policy', '$.username', '$.password', '$.cert_path', '$.key_path')
WHERE kind = 'opcua' AND json_valid(params_json);
UPDATE probes SET params_json = json_remove(params_json,
	'$.username', '$.password', '$.bearer_token', '$.client_id', '$.client_secret', '$.token_url')
WHERE kind = 'fhir' AND json_valid(params_json);
-- Settings with a value the settings page does not have cannot be saved. An
-- OAuth2 check sent the bearer token it was given.
UPDATE probes SET params_json = json_set(params_json, '$.auth_type',
	replace(lower(trim(json_extract(params_json, '$.auth_type'))), 'oauth2', 'bearer'))
WHERE kind = 'fhir' AND json_valid(params_json) AND json_type(params_json, '$.auth_type') = 'text';

-- The text of an old error can quote an address with its user part, or a piece
-- of the page a check read. Anomalies and alerts hold a copy.
UPDATE probe_results SET error = 'Details removed by an upgrade.'
WHERE error LIKE '%@%' OR error LIKE 'invalid request:%' OR error LIKE 'parse target URL:%'
	OR error LIKE '%body_match=false%' OR error LIKE '%failed to parse CapabilityStatement%';
UPDATE probe_results SET metadata_json = json_remove(metadata_json, '$.status_line', '$.addr')
WHERE kind = 'rtsp' AND json_valid(metadata_json);
UPDATE anomalies SET evidence = json_remove(evidence, '$.error')
WHERE subject_kind = 'probe' AND json_valid(evidence);
UPDATE alerts SET metadata_json = json_remove(metadata_json, '$.error')
WHERE json_valid(metadata_json) AND json_extract(metadata_json, '$.subjectKind') = 'probe';

-- +goose Down
-- The removed values cannot be brought back.
SELECT 1;
