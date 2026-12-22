-- 00048_metrics_index_trim.sql — drop the three metrics indexes no query
-- needs (D-SEED-165). The installs carry no sqlite_stat1, so the planner
-- chooses from the schema alone. EXPLAIN QUERY PLAN for every metrics read and
-- purge, on a 30.4M-row copy of the lab probe's database, gave:
--
--   idx_metrics_interface  a prefix of idx_metrics_interface_type_time, which
--                          serves every read it served.
--   idx_metrics_target     chosen for target_kind=? alone; snmp_interface is
--                          99.8% of rows, so the capacity and interface-health
--                          reports walked nearly the whole table through it
--                          (114 s and 63 s; 55 s and 8 s on the timestamp and
--                          type indexes instead).
--   idx_metrics_client     no query filters metrics by client alone; its one
--                          other use, the foreign-key check of a client
--                          delete, has no caller (ClientRepository.Delete).
--
-- idx_metrics_type stays: the gateway, trend and capacity reports filter on
-- a metric type with no interface. The three indexes held 2.8 GiB of the
-- probe's 6.5 GiB of metrics indexes; the pages go to the freelist and are
-- reused as the table grows.
--
-- Regenerate the gate golden after edits:
--   UPDATE_SCHEMA_GOLDEN=1 go test ./internal/database/ -run TestSchemaSnapshot

-- +goose Up
DROP INDEX idx_metrics_client;
DROP INDEX idx_metrics_interface;
DROP INDEX idx_metrics_target;

-- +goose Down
CREATE INDEX idx_metrics_client ON metrics(client_id);
CREATE INDEX idx_metrics_interface ON metrics(interface_name);
CREATE INDEX idx_metrics_target ON metrics(target_kind, target_id);
