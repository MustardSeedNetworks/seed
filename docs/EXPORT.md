# Diagnostic export

**Settings → Export → Download JSON Export** saves the current results as one
JSON file. The same document is served by `GET /api/v1/reporting/export`; add
`?interface=<name>` to choose the interface. Building the export starts no
health check, speed test or public address lookup: those entries are the last
result Seed holds.

The published schema is
[`export-response.schema.json`](schemas/api/export-response.schema.json).

## Document

| Field | Meaning |
| --- | --- |
| `version` | The Seed version that wrote the file |
| `timestamp` | When it was written, RFC 3339 in UTC |
| `device` | The exported interface, its MAC address and its IP mode |
| `cards` | One entry per result; an entry with nothing to report is left out |

## Results in `cards`

| Key | Dashboard card | Content |
| --- | --- | --- |
| `link` | Link | Link state, speed, duplex, auto-negotiation |
| `ipConfig` | Network | Addresses and the DHCP lease |
| `switch` | Switch | LLDP, CDP and EDP neighbors |
| `vlan` | Switch | Native, tagged, voice and configured VLANs |
| `dns` | DNS | A forward and a reverse lookup, made for the export |
| `gateway` | Gateway | Ping statistics |
| `wifi` | Wi-Fi | The current association |
| `cable` | Cable | A cable test, made for the export |
| `speedtest`, `iperf` | Performance | The last result of each test |
| `publicIp` | Public IP | The last lookup |
| `healthChecks` | Health checks | Every enabled check with its newest result |
| `devices` | Network discovery | Every discovered device: addresses, name, vendor, operating system, how it was found and when it was last seen |

A health check that has not run yet has no `result`.

## Not in the export

| Data | Why |
| --- | --- |
| Path trace, path monitor, path MTU, multi-path, DSCP, multicast listen, Bonjour, Bluetooth, insecure ports, guest network audit | On-demand jobs; the result is read from the job |
| Packet capture | The capture is its own download |
| Device problems and probe anomalies | Licensed views with their own API |
| Interface error counters, neighbor cache, system health | Live reads of the Seed host, not test results |
| Logs, reports, report schedules, sign-in methods | Not test results |
| A device's open ports, SNMP data and vulnerabilities | Read them from `GET /api/v1/security/devices` |

`TestExportCoversEveryCard` fails when a new dashboard card is in neither list.
