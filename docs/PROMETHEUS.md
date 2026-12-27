# Prometheus metrics

`GET /api/v1/metrics` serves what Seed already measures in the Prometheus text
format (0.0.4), so an existing Prometheus or anything that reads its format
can scrape it. Seed pushes nothing and calls nothing; the scraper comes to it.

It is licensed with the REST API (Pro), and it authenticates like the rest of
the API: a personal-access token of any scope. A `viewer` token is enough and
is the one to use: the export never shows a scraper anything the token's
owner could not already read.

## Scraping it

Mint a token in Settings with Viewer access, on the host with
`seed token create --name prometheus`, or with
`POST /api/v1/tokens` (`{"name": "prometheus", "scope": "viewer"}`). Settings
asks for your password first; over the API, send it to
`POST /api/v1/auth/step-up` in the same signed-in session and pass the `token` it
returns in the `X-Seed-Step-Up` header. An API token cannot mint another one.
Give the new token to Prometheus as a bearer credential:

```yaml
scrape_configs:
  - job_name: seed
    scheme: https
    metrics_path: /api/v1/metrics
    authorization:
      credentials_file: /etc/prometheus/seed.token
    tls_config:
      ca_file: /etc/prometheus/seed-ca.pem # Seed's certificate, or its CA
    static_configs:
      - targets: ["seed.example.com:8443"]
```

A scrape that is not authenticated is a 401. A Seed below Pro answers 422.

## What is exported

Every series is labelled by something an operator configured: a probe, a
polling target, or an interface such a target reports. Devices Seed discovers
on the LAN are a count, never one series each, so who joins the network
cannot grow the series count.

A target that a scan added is polled on the network it was found on only, and
has no samples while this computer is on another one. Seed tells networks apart
by their address range and the MAC address of the router. Two sites with the
same range whose redundant routers also share the same virtual MAC address look
like one: there, add the targets by hand, or disable them at the other site.
If a router takes the place of another with the same IP address and range,
without a loss of the link, the change shows once this computer has learned the
new MAC address.

| Metric | Labels | Meaning |
| --- | --- | --- |
| `seed_probe_up` | `probe_id`, `kind`, `name` | 1 when the probe's most recent run succeeded. |
| `seed_probe_latency_seconds` | as above | Latency of that run, when it succeeded. |
| `seed_probe_last_run_timestamp_seconds` | as above | When the probe last ran. |
| `seed_device_up` | `target_id`, `name` | 1 when the polling target's last poll succeeded, 0 when it failed. |
| `seed_device_last_success_timestamp_seconds` | as above | When the target last answered a poll. |
| `seed_device_last_poll_timestamp_seconds` | as above | When the target was last polled: how old `seed_device_up` is. |
| `seed_interface_oper_up` | `target_id`, `device`, `if_index`, `interface` | 1 when the polled interface is operationally up. |
| `seed_interface_receive_bits_per_second`, `seed_interface_transmit_bits_per_second` | as above | Rates at the last poll. |
| `seed_interface_{receive,transmit}_{errors,discards}_per_second` | as above | Error and discard rates at the last poll. |
| `seed_interface_rates_timestamp_seconds` | as above | When those rates were computed: how old they are. |
| `seed_alerts_open` | `severity`, `state` | Unresolved alerts; `state` is `active` or `acknowledged`. Every combination has a sample, 0 when none. |
| `seed_link_up` | — | 1 when the interface Seed is attached through has carrier. |
| `seed_discovered_devices` | — | Devices the network discovery knows about. |
| `seed_scrape_source_up` | `source` | 0 for a source (`probes`, `devices`, `interfaces`, `alerts`) that could not be read on this scrape. |

The values are Seed's latest readings, so they are gauges. Interface rates are
the rates Seed computed at its last poll, not counters to `rate()`.

Polling-target and interface series fill only where Seed's SNMP poller runs
(Starter and up), and they keep their last values if polling stops. Alert on
`time() - seed_device_last_poll_timestamp_seconds` or
`time() - seed_interface_rates_timestamp_seconds` to catch that.

A series is absent, rather than 0, when there is nothing to report yet: a
probe that has not run, a target that has not been polled, an interface
before its second poll, or a link whose state is unknown.

Local interface byte counters of the machine Seed runs on are not exported;
`node_exporter` already does that well.
