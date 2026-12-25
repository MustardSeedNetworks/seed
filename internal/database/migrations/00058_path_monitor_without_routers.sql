-- 00058_path_monitor_without_routers.sql: Seed on Windows showed every
-- destination as one hop away, or as many silent hops and then the destination.
-- The stored results of a path monitor in which only the destination answered,
-- or nobody, are removed (D-SEED-339). A database does not say which system
-- filled it, so this holds everywhere.
--
-- A result has the destination as it was entered. Where that is a name, the
-- only address that answered counts as the destination's if it was the last hop:
-- after a router that answered alone, the silent hops follow.

-- +goose Up
-- older Seed works: 0.308.0, whose code opened a migrated database, listed the
-- jobs and stored another path monitor result
PRAGMA user_version = 56;
-- writes: jobs
DELETE FROM jobs WHERE kind = 'path-monitor' AND json_valid(result_json) AND (
	SELECT coalesce(min(address.value ->> '$.ip') = max(address.value ->> '$.ip') AND (
		max(address.value ->> '$.ip') = result_json ->> '$.target'
		OR (result_json ->> '$.target' GLOB '*[^0-9.]*' AND result_json ->> '$.hops[#-1].addresses[0].ip' IS NOT NULL)
	), 1)
	FROM json_each(jobs.result_json, '$.hops') AS hop, json_each(hop.value, '$.addresses') AS address
);

-- +goose Down
-- The removed results cannot be brought back.
SELECT 1;
