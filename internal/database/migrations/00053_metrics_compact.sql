-- 00053_metrics_compact.sql — store raw metric samples compactly (D-SEED-200).
--
-- A metrics row repeated its target, metric, unit and client as text, in the
-- table and again in each index: 327 bytes a sample. A sample is now its
-- series' number, a time and a value, clustered by series: 18 bytes. Measured
-- on 30.4M samples, seven days of a 613-interface install: 9.9 GB before,
-- 0.55 GB after.
--
-- The old rows are not converted: that would need the new tables beside the
-- old ones, on the disks that are short of room. Nor is the old table dropped
-- here: SQLite reads every page of a table to drop it, which on 9.9 GB took
-- more than ten minutes, with Seed down. Nothing reads or writes it any more.
-- The hourly purge empties it as before, and drops it once it is empty
-- (retireOldMetrics). The hours not rolled up yet are rolled up here, where an
-- install keeps rollups at all.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
-- reads: metrics
-- writes: metrics_hourly
INSERT OR IGNORE INTO metrics_hourly
  (metric_type, interface_name, hour_bucket, sample_count,
   avg_value, min_value, max_value, client_id, target_kind, target_id)
SELECT metric_type, MAX(interface_name), substr(timestamp, 1, 13) || ':00:00Z', COUNT(*),
       AVG(value), MIN(value), MAX(value), client_id, target_kind, target_id
FROM metrics
WHERE timestamp >= (SELECT strftime('%Y-%m-%dT%H:00:00Z', MAX(hour_bucket), '+1 hour') FROM metrics_hourly)
  AND timestamp < strftime('%Y-%m-%dT%H:00:00Z', 'now')
GROUP BY client_id, target_kind, target_id, metric_type, substr(timestamp, 1, 13);

CREATE TABLE metric_series (
  id INTEGER PRIMARY KEY,
  client_id TEXT NOT NULL REFERENCES clients(id),
  target_kind TEXT NOT NULL,
  target_id TEXT NOT NULL,
  metric_type TEXT NOT NULL,
  unit TEXT NOT NULL,
  UNIQUE (target_id, metric_type, target_kind, client_id)
) STRICT;

-- ts is in Unix seconds.
CREATE TABLE metric_samples (
  series_id INTEGER NOT NULL REFERENCES metric_series(id),
  ts INTEGER NOT NULL,
  value REAL NOT NULL,
  PRIMARY KEY (series_id, ts)
) STRICT, WITHOUT ROWID;

-- +goose Down
DROP TABLE metric_samples;
DROP TABLE metric_series;
CREATE TABLE IF NOT EXISTS metrics (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  interface_name TEXT NOT NULL,
  metric_type TEXT NOT NULL,
  value REAL NOT NULL,
  unit TEXT,
  timestamp TEXT NOT NULL,
  metadata_json TEXT,
  client_id TEXT NOT NULL DEFAULT 'default' REFERENCES clients(id),
  target_kind TEXT NOT NULL DEFAULT 'interface',
  target_id TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE INDEX IF NOT EXISTS idx_metrics_interface_type_time ON metrics(interface_name, metric_type, timestamp);
CREATE INDEX IF NOT EXISTS idx_metrics_timestamp ON metrics(timestamp);
CREATE INDEX IF NOT EXISTS idx_metrics_type ON metrics(metric_type);
