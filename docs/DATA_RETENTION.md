# Data retention and database size

Seed keeps its data in one SQLite file, `seed.db`, in the data directory. Every
table that grows with polling or traffic has a retention window. Purges run
once an hour, in batches, so collectors keep writing meanwhile. A purge that
fails does not stop the others.

## Windows

| Data | Kept for |
| --- | --- |
| Raw interface and probe metrics | 7 days, on every edition |
| Hourly metric rollups | 30 days on Starter, 90 days on Pro |
| Daily metric rollups | 2 years on Pro |
| Raw SNMP observations (each poll's collector snapshots) | 2 days, fixed |
| Speed tests, microbursts, VoIP windows, syslog and trap events | `database.retention_days` (default 90) |
| Alerts | twice `retention_days` |
| Audit log | three times `retention_days` |
| Inactive devices | four times `retention_days` |
| Resolved anomalies | 90 days, fixed |

Setting `retention_days` to 0 keeps the data it controls forever.

SNMP observations have a fixed 2-day window because each poll stores a full
snapshot of every collector's table, and only the newest snapshots are read.
Topology, alerting and IP-SLA work from the latest state, and the metric
history comes from the rollups. Under the 90-day window, a 90-device lab site
grew this table by about 0.7 GB a day.

## Sizing

The raw tables dominate the file. Size the disk from what you poll:

- **Metrics:** about 3 MB per polled interface per day, so about 22 MB per
  interface over the 7-day raw window. 600 interfaces need about 13 GB.
- **SNMP observations:** about 7.5 MB per polled device per day, so about
  15 MB per device over the 2-day window.

Leave as much free space again on top of that. SQLite reuses the pages a purge
frees, so the file stops growing once the windows are full, but it does not
shrink on its own.

## Low disk warning

Once an hour Seed checks the filesystem that holds `seed.db`. When less than
10% of it, or less than 1 GiB, is free (whichever is larger), it logs:

```text
level=WARN msg="Data disk is low on free space" dir=... free_bytes=... total_bytes=... database_bytes=...
```

The System Health card and `GET /api/v1/telemetry/system/health` (`dataDisk`)
show the same check and the size of the database.

Seed stops growing `seed.db` when 256 MiB of the disk is left, because a purge
needs some room to work in. From then on new results are refused with
`database or disk is full` until a purge or an operator frees space.

When the disk fills, writes fail with `database or disk is full` while reads
keep working. Purges retry in smaller batches, so they still free space inside
`seed.db` when the disk is nearly full. The log carries each such message once,
then at most every five minutes with the number of repeats left out
(`suppressed=`).
