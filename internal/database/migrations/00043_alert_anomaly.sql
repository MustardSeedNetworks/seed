-- 00043_alert_anomaly.sql — the anomaly instance an alert was raised for.
--
-- An anomaly type that raises alerts (internal/anomaly Def.RaisesAlert) raises
-- one alert per instance and resolves it when the instance clears. The column
-- is the link both ways, and the partial unique index is what makes "one open
-- alert per instance" hold across a restart: a second insert for an instance
-- whose alert is still open fails instead of duplicating it. Alerts raised by
-- pipeline rules leave it NULL.

-- +goose Up
ALTER TABLE alerts ADD COLUMN anomaly_id TEXT;

CREATE UNIQUE INDEX IF NOT EXISTS idx_alerts_open_anomaly
    ON alerts(anomaly_id) WHERE anomaly_id IS NOT NULL AND resolved = 0;

-- +goose Down
DROP INDEX IF EXISTS idx_alerts_open_anomaly;
ALTER TABLE alerts DROP COLUMN anomaly_id;
