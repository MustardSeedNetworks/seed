-- 00058_path_monitor_without_routers.sql: Seed on Windows showed every
-- destination as one hop away, or as many silent hops and then the destination.
-- The stored results of a path monitor that name no router are removed
-- (D-SEED-339). A database does not say which system filled it, and one of a
-- directly connected destination says little, so they go everywhere.

-- +goose Up
-- older Seed works: 0.308.0, whose code opened a migrated database, listed the
-- jobs and stored another path monitor result
PRAGMA user_version = 56;
-- writes: jobs
DELETE FROM jobs WHERE kind = 'path-monitor' AND json_valid(result_json) AND (
	SELECT coalesce(min(address.value ->> '$.ip') = max(address.value ->> '$.ip'), 1)
	FROM json_each(jobs.result_json, '$.hops') AS hop, json_each(hop.value, '$.addresses') AS address
);

-- +goose Down
-- The removed results cannot be brought back.
SELECT 1;
