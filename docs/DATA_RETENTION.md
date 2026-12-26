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
| Discovered devices | five times `retention_days`, at least 90, counted in days with a scan of their network |
| Bluetooth devices | five times `retention_days`, counted in days with a scan |
| Resolved anomalies | 90 days, fixed |

When Seed drops to a lower edition, because a license expired, was removed or
is missing, it keeps the rollups by the higher edition's limits for 30 more
days. The license notice and Settings > License name the date. With the license
back before then, nothing is lost. A lower edition still shows only its own
window. Seed deletes nothing on the first check after the 30 days: the clock
must say the same a day later, so a clock that jumped ahead can be set right.
If the clock was behind, as on a small computer without a battery clock, the 30
days start once it is right. While Seed cannot read or verify the license file,
it keeps the rollups by the last known edition's limits, or by Pro's if it knows
of none, however long that lasts.

The same 30 days apply when Seed cannot tell which edition it last ran on: after
an update from 0.304.0 or earlier, and after restoring a backup made by one of
those. Until then it keeps the rollups by Pro's limits. A new install has no
earlier history, so its own edition's limits apply from the start.

Setting `retention_days` to 0 keeps the data it controls forever.

Seed deletes a Bluetooth device once it has scanned on that many days since it
last heard the device: 450 by default. A day counts once however often Seed
scans, and only if a scan heard some device. While Seed is off or does not scan,
nothing counts, and hearing the device starts the count again. A device whose
signal is below the scan's limit counts as not heard. A paired or connected
device counts as heard, even if the system only listed it. The audit log says how
many devices were deleted. After the update to the first version that counts
this way, every device starts at 0.

Seed deletes a discovered device, with its findings and their history, once it has
scanned the device's network on five times `retention_days` days since it last heard
the device: 450 by default, and never fewer than 90. A network is a /24, or a
smaller one, together with the MAC address of its gateway, so two sites with the
same addresses count apart. A day counts once for a network, and only if a scan
covered all of it and heard another device there than the gateway. While Seed is
off, at another site or not scanning, nothing counts, and hearing the device starts
the count again. The system's clock has to agree: the device was last heard at least as
many days ago. The audit log says how many devices were deleted.

Some devices stay however long they are silent:

- one that has a class, one with a finding that someone has noted something on, and
  one with a finding that someone has judged, unless the finding has moved to the
  device's record with a MAC address and is judged there;
- one that an alert names, for as long as the alert is stored (twice
  `retention_days`). An alert can name it by an IPv6 address that Seed stores,
  in the short lower-case spelling (`fe80::1`);
- one at whose address, IPv4 or IPv6, there is a polling target, a target for
  configuration backups or one for the Windows inventory. A polling target that a scan
  added and nobody edited keeps the device only until Seed knows the network of the target;
  after that the target stays and finds the device again if it comes back. One
  from before targets had a network counts as edited. A target entered by name keeps
  the device that has exactly this name in Seed; capitals and a dot at the end make no
  difference. A health check keeps none;
- one whose network Seed does not know: the gateway did not answer or shares its
  MAC address with routers elsewhere (VRRP, HSRP, GLBP), Seed has never heard the
  device over IPv4, or a version before 0.309.0 heard it last;
- one in a network that no scan covers: it is no longer scanned, not in full, or
  nothing but its gateway answers;
- one that answers SNMP only, while Seed has no SNMP credential or cannot read one of
  them. If the credential it answered to is deleted or replaced and others are left,
  its days count;
- one with an IPv6 address, while the system cannot ask for it or nobody else answers
  over IPv6: the reason may be this computer;
- one for which Seed has stored 32 link-local addresses (`fe80::`), as many as it
  keeps: the device may be at another one;
- one that Seed last heard over IPv6 only, or that 0.310.0 or an earlier version heard
  last, while Seed does not know its link-local address: the device may have
  left its other addresses and still be there. The audit log counts these, and those
  whose network is not known, at each deletion.

Settings > Discovery shows the period and how many devices nobody checks. A device
that moves behind a router gets a second record without a MAC address. The old one
goes like any other.

To find out whether a device that uses only IPv6 is still there, each scan sends
one empty packet (UDP, port 9) to every IPv6 neighbour in the system's table
that the system has not just confirmed, and to IPv6 addresses at which it heard a
device before: all its link-local ones (`fe80::`), and the three others asked longest
ago. After 11 scans all of them had their turn. It also sends one ping (ICMPv6 echo) to all
devices on the link (`ff02::1`). Linux, macOS and phones answer it, Windows does not.
No router passes these packets on. Seed stores up to 32 IPv6 addresses of a device.
Devices last heard behind another gateway are not asked.

Seed can still miss a device that is there. The most likely case is one last heard over
IPv4 that has used only IPv6 since. If it does not answer the ping, as Windows, and the
address it uses is not among those Seed stored for it, its days count until it contacts
this computer. Give a device a class to keep it. A day does not count while another
device claims the address of a silent one, so a device that has gone can stay listed.

Of a device behind a router Seed knows only the IP address, so it keeps one
record for each address in each network. Two sites that Seed cannot tell apart,
because they have the same range and their routers share the same virtual MAC
address, have one record for both.

SNMP observations have a fixed 2-day window because each poll stores a full
snapshot of every collector's table, and only the newest snapshots are read.
Topology, alerting and IP-SLA work from the latest state, and the metric
history comes from the rollups. Under the 90-day window, a 90-device lab site
grew this table by about 0.7 GB a day.

## Sizing

The raw tables dominate the file. Size the disk from what you poll:

- **Metrics:** about 130 KB per polled interface per day, so about 0.9 MB per
  interface over the 7-day raw window (nine metrics, polled every 110 seconds).
  600 interfaces need about 0.6 GB. The rollups come on top: about 45 KB per
  interface per day kept.
- **SNMP observations:** about 7.5 MB per polled device per day, so about
  15 MB per device over the 2-day window.

Leave as much free space again on top of that. SQLite reuses the pages a purge
frees, so the file stops growing once the windows are full, but it does not
shrink on its own. To give the space back to the disk, stop Seed and run
`seed compact-database`. It writes a smaller copy first and changes nothing if
the disk has no room for it.

Up to version 0.306 raw metrics took about 20 times the room. After the update
Seed no longer reads those rows; it purges them over the next 7 days and reuses
the space, so the file keeps its size. If the disk is too full to store new
measurements, the next hourly purge removes all of them. To shrink the file, or
to remove the rows at once, stop Seed and run `seed compact-database`.

## Low disk warning

Once an hour Seed checks the filesystem that holds `seed.db`. When less than
10% of it, 1 GiB, or the size of the data in `seed.db` plus 512 MiB is free (whichever
is largest), it logs the line below. An update can rebuild a table, which briefly
needs up to a second copy of the database.

```text
level=WARN msg="Data disk is low on free space" dir=... free_bytes=... total_bytes=... database_bytes=...
```

The System Health card and `GET /api/v1/telemetry/system/health` (`dataDisk`)
show the same check and the size of the database.

After a crash or a large update, Seed first has to write the database's log
(`seed.db-wal`) back into `seed.db`. Without room for that the log grows with
every save. The card and `dataDisk.logNeedsMb` then say how many MB to free, the
number in the log line `Could not write the database's log back, trying again`.
Seed tries again every minute, and the warning goes away once it has succeeded.

As the disk fills, Seed stops in this order:

1. **512 MiB left:** measurements are no longer stored: metrics, probe results,
   SNMP observations, flows, microbursts, VoIP windows, and syslog and trap
   events. Sign-in, settings, alerts and the audit log still work.
2. **256 MiB left:** `seed.db` stops growing, because a purge needs some room to
   work in. Any write that needs new space fails.

Space inside `seed.db` that a purge has freed counts as room. Seed checks once a
minute and resumes by itself when there is room again.

When the disk fills, writes fail with `database or disk is full` while reads
keep working. Purges retry in smaller batches, so they still free space inside
`seed.db` when the disk is nearly full. The log carries each such message once,
then at most every five minutes with the number of repeats left out
(`suppressed=`).
