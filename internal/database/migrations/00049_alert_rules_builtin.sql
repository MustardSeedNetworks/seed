-- 00049_alert_rules_builtin.sql — the built-in listener alert rules become
-- alert_rules rows (D-SEED-172). The pipeline used to hold them in Go and run
-- them only while the table had no enabled row, so the first operator rule
-- silently switched them off (#4156). As rows they are listed, edited and
-- replaced like any other rule.
--
-- The rows reproduce the Go rules: syslog severity emergency, alert,
-- critical and error (one row each, since a row matches one severity) and the
-- SNMP linkDown and authenticationFailure traps. An install that already had
-- an enabled rule was running without the built-ins, so they arrive disabled
-- there; elsewhere they arrive enabled. A name an operator already uses keeps
-- the operator's row.

-- +goose Up
INSERT INTO alert_rules
	(name, enabled, match_kind, match_severity, match_payload_contains,
	 alert_type, alert_severity, alert_title, alert_message,
	 window_seconds, threshold_count, created_at, updated_at)
SELECT b.name, NOT EXISTS (SELECT 1 FROM alert_rules WHERE enabled = 1),
	b.match_kind, b.match_severity, b.match_payload_contains,
	b.alert_type, b.alert_severity, b.alert_title, b.alert_message,
	0, 1, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'), strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
FROM (
	SELECT 1 AS ord, 'Syslog emergency' AS name, 'syslog-udp' AS match_kind, 'emergency' AS match_severity,
		NULL AS match_payload_contains, 'system' AS alert_type, 'critical' AS alert_severity,
		'Syslog {{.Severity}} from {{.SourceAddr}}' AS alert_title,
		'{{with .Payload.message}}{{.}}{{end}}' AS alert_message
	UNION ALL SELECT 2, 'Syslog alert', 'syslog-udp', 'alert', NULL, 'system', 'critical',
		'Syslog {{.Severity}} from {{.SourceAddr}}', '{{with .Payload.message}}{{.}}{{end}}'
	UNION ALL SELECT 3, 'Syslog critical', 'syslog-udp', 'critical', NULL, 'system', 'critical',
		'Syslog {{.Severity}} from {{.SourceAddr}}', '{{with .Payload.message}}{{.}}{{end}}'
	UNION ALL SELECT 4, 'Syslog error', 'syslog-udp', 'error', NULL, 'system', 'error',
		'Syslog {{.Severity}} from {{.SourceAddr}}', '{{with .Payload.message}}{{.}}{{end}}'
	UNION ALL SELECT 5, 'SNMP linkDown trap', 'snmp-trap', NULL, '"1.3.6.1.6.3.1.1.5.3"', 'connectivity', 'warning',
		'Link down trap from {{.SourceAddr}}', 'SNMP linkDown trap received'
	UNION ALL SELECT 6, 'SNMP authenticationFailure trap', 'snmp-trap', NULL, '"1.3.6.1.6.3.1.1.5.5"', 'security', 'error',
		'SNMP authentication failure from {{.SourceAddr}}',
		'Repeated authentication failures may indicate a credential probe'
) AS b
WHERE true
ORDER BY b.ord
ON CONFLICT(name) DO NOTHING;

-- +goose Down
DELETE FROM alert_rules WHERE name IN (
	'Syslog emergency', 'Syslog alert', 'Syslog critical', 'Syslog error',
	'SNMP linkDown trap', 'SNMP authenticationFailure trap'
);
