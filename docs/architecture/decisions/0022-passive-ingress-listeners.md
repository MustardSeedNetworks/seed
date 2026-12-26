# ADR-0022: Passive-ingress listeners share the engine lifecycle and a sink seam

**Status:** Accepted — 2026-06-10 · as-built (documents `internal/listener`, shipped during the V1.0 NMS expansion)
· amended 2026-10-04 (SNMPv3 traps, P-B4; flow collector, P-C1)
· amended 2026-10-17 (SNMPv3 informs, P-B4)

## Context

The active diagnostics path _initiates_ network conversations: the SNMP poller
(ADR-0023) reaches out to targets, discovery probes hosts. But an NMS also has to
receive **unsolicited** signals — syslog messages, SNMP traps, later NetFlow/IPFIX
— that devices push at us over UDP with no request on our side. These arrive
continuously, from many sources, on privileged low ports, and must be persisted
without back-pressuring the receive loop.

These passive endpoints share a shape: bind a socket, parse a wire format, emit a
normalized record, and run for the lifetime of the daemon. The risk was that each
one grows its own ad-hoc goroutine, its own start/stop handling, and its own
database writes — the same "per-subsystem bucket" sprawl the re-architecture is
removing elsewhere. We already have a uniform lifecycle owner: the `engine.Engine`
registry that supervises the probe, retention, and snmp-poller engines (Name +
Start + Stop, with `Status` reporting). Passive listeners fit that shape exactly.

## Decision

A single small contract package, **`internal/listener`**, defines the passive
ingress seam; concrete listeners live in subpackages and persistence lives behind
a port.

- **`Listener` is `engine.Engine`-shaped** — `Name() string`, `Start(ctx) error`,
  `Stop(ctx) error`, both idempotent. Listeners register directly with the engine
  registry; there is **no listener-specific supervisor**. Start binds the socket
  and streams; Stop closes it and drains in-flight handlers within the context
  deadline.

- **Listeners own no persistence — they publish to a `Sink` port.** `Sink.Publish(
  ctx, Event) error` is the only outbound seam. The default implementation
  (`internal/listener/sink`) inserts into the `listener_events` table; tests inject
  a recording fake. A listener never imports the database.

- **`Event` is the normalized record** — `Kind` (which listener), `SourceAddr`,
  `Severity` (listener-native string), `Timestamp`, and an opaque listener-specific
  `Payload json.RawMessage` whose schema each subpackage documents. `ClientID`,
  `TargetKind`, and `TargetID` are **enrichment outputs**, not listener concerns:
  the listener emits the raw `SourceAddr` and a later step resolves it.

- **Concrete listeners (V1.0):** `internal/listener/syslog` (RFC 3164 / RFC 5424
  over UDP) and `internal/listener/snmptrap` (SNMPv2c traps over UDP/162).

- **Binding is opt-in and fail-soft.** The composition root wires listeners in
  `initListeners` (`internal/api/server.go`); a bind failure logs a warning and the
  listener is simply not registered, rather than aborting daemon startup — a busy
  `:514`/`:162` or an unprivileged deployment must not take the server down.

## Consequences

- A new passive source (NetFlow, IPFIX, a TLS syslog variant) is a new subpackage
  implementing `Listener` plus a registry registration — no new supervisor, no new
  persistence path, no change to `internal/listener` itself.
- Because `Sink` is the only write seam, the storage decision (currently one row
  per event in `listener_events`) can change in one place without touching any
  listener, and the alerts pipeline (`internal/alerts/pipeline/listener_pipeline.go`)
  consumes the same persisted stream.
- Publishing is decoupled from receiving: a slow sink must not block the UDP read
  loop, so sink errors are logged rather than propagated back into the hot path.
- Listeners inherit the engine registry's uniform `Status`/lifecycle, so the same
  health surface that covers the poller covers ingress — no bespoke monitoring.

## Implementation status (2026-06-10)

- **`internal/listener`** — `Listener`, `Event`, `Sink` contracts (no I/O).
- **`internal/listener/syslog`** — UDP listener, RFC 3164 + RFC 5424 parse,
  default bind `:514`, remappable for unprivileged hosts. **TLS/TCP syslog
  (RFC 5425) is deferred** — it is a separate `Listener` type, not a flag on this
  one.
- **`internal/listener/snmptrap`** — SNMP traps over UDP/162: v1, v2c and
  SNMPv3 traps and informs (see the 2026-10-04 and 2026-10-17 amendments
  below). Event kind
  `snmp-trap` for every version.
- **`internal/listener/sink`** — default `Sink` over `database.ListenerEvents()`
  (`listener_events`, migration `00001_init.sql`).
- **Wiring** — `initListeners` in `internal/api/server.go` constructs the persist
  sink and both listeners and registers them with the engine registry.
- **Enrichment is NOT wired yet (Stage A4).** `ClientID` is `"default"` and
  `TargetKind`/`TargetID` are empty/`"unknown_ip"` on every event until the step
  that resolves `SourceAddr` against `polling_targets` / `devices`
  lands. Events persist and flow to the alerts pipeline; they are simply not yet
  attributed to a known device.

## Amendment 2026-10-04: SNMPv3 traps (P-B4, seed#1376)

The original cut left SNMPv3 out because gosnmp's trap code was flagged as
unreliable for v3. The parity program puts v3 trap receipt in v1, so we
re-tested gosnmp v1.44.0 against net-snmp 5.9.4's `snmptrap` and `snmpinform`.

**USM decoding is sound and is kept.** Traps at authPriv with SHA/AES-128,
SHA-256/AES-256-C and SHA/DES, and at authNoPriv with SHA-512, all
authenticate and decrypt. Keys are localized against each sender's engine ID,
and a wrong passphrase is rejected.

**`gosnmp.TrapListener` is not a safe v3 receiver, so it is no longer used.**
The re-test found three gaps:

1. It authenticates at whatever level the message claims. A noAuthNoPriv trap
   that names an authPriv user is accepted without authentication. Anyone who
   knows a user name can inject traps under it.
2. It does not check the time window (RFC 3414 3.2.7). An authenticated trap
   captured once can be replayed indefinitely.
3. With more than one user configured, it drops the RFC 3414 §4 discovery
   probe, so a v3 inform sender never learns an engine ID and times out.

`internal/listener/snmptrap` now owns the UDP socket and calls gosnmp only to
decode. It also:

- **Takes users from the credential vault.** The v3 rows of
  `device_credentials` are resolved through the provider discovery uses, with
  the same single-client rule. Seed has no second place to configure SNMPv3
  users. The table is re-read at most every 30 seconds, so a credential added
  after start is honoured without a restart.
- **Enforces the stored security level.** A message is accepted only at a
  level one of its user's stored credentials has. A noAuthNoPriv trap for an
  authPriv user is dropped.
- **Checks the time window.** It keeps the non-authoritative clock cache of
  RFC 3414 3.2.7 b for each sending engine ID. A trap more than 150 seconds
  behind the receiver's running estimate of that engine's clock, or from an
  earlier boot, is dropped. Replays inside the window are still accepted, as
  the RFC allows.
- **Dropped v3 informs.** For an inform, Seed is the authoritative engine,
  which this slice did not build. The 2026-10-17 amendment below replaces this
  point. Informs at v1 and v2c were acknowledged.

A dropped datagram is logged at debug level with its reason and is never
persisted. The trap listener's event kind is now `snmp-trap` for every
version. Migration `00016` renames stored events and alert rules that used the
old `snmp-trap-v2c`.

## Amendment 2026-10-17: SNMPv3 informs (P-B4, seed#1376)

For an inform the receiver is the authoritative engine (RFC 3414 1.5.1).
gosnmp has no authoritative-engine support, so the listener adds it around
gosnmp's decoder (`internal/listener/snmptrap/engine.go`).

- **Seed has a persisted engine.** `snmp_engine` (migration `00036`) holds one
  snmpEngineID and the snmpEngineBoots count. The ID is generated on the trap
  listener's first start in RFC 3411's octets format under Mustard Seed
  Networks' IANA enterprise number 67249 (`80 01 06 B1 05` and 12 random
  octets), and it never changes after that. Boots is incremented on every
  start and latches at 2147483647. snmpEngineTime counts seconds since that
  start. A store that fails at start disables v3 informs and leaves the rest
  of the listener running.
- **Discovery is answered.** A GetRequest or inform that names any engine
  other than Seed's, including the empty-engine probe of RFC 3414 §4, gets a
  noAuthNoPriv `usmStatsUnknownEngineIDs` report. The report carries Seed's
  engine ID, boots and time. A probe names no user, so a second decoder with
  no credentials reads it. Nothing it decodes is published.
- **Seed's own clock is enforced.** An authenticated inform is admitted only
  when its boots equals Seed's and its time is within 150 seconds of Seed's
  (RFC 3414 3.2.7 a). Otherwise Seed answers with an authNoPriv
  `usmStatsNotInTimeWindows` report, from which the sender resynchronizes and
  resends. The stale copy is never published. The vault users and stored
  security level apply exactly as they do for traps.
- **The response is Seed's own message.** An admitted inform is published and
  answered with a Response at its own security level, signed and encrypted
  under keys localized to Seed's engine. The security parameters that sign
  replies live for one boot per credential, not one message. gosnmp starts
  every copy's privacy salt counter at the same value, and a repeated salt
  under one key within a boot repeats the AES keystream (RFC 3826 3.1.2.1).
- **The event names the sender.** A v3 inform's authoritative engine is Seed,
  so its event's `engineId` is the contextEngineID (RFC 3413 3.3), the
  originator's own engine.

Verified against net-snmp 5.9.4's `snmpinform` at authPriv (SHA-256/AES)
and authNoPriv (SHA-512): discovery, then inform, then response. With `-Z`
set to an earlier boot or an old time, the sender got the report, resent and
was answered, and the event was stored once. After a daemon restart, boots
was 2 under the same engine ID. A wrong privacy passphrase, or an authPriv
user sending at noAuthNoPriv, timed out and stored nothing.

v3 traps that Seed _sends_ (P-B3's alert channel) could reuse this engine.
They are not built.

## Amendment 2026-10-04: the flow collector (P-C1, seed#3082)

`internal/listener/flow` receives NetFlow v5, NetFlow v9 and IPFIX on one UDP
socket (`SEED_FLOW_BIND`, conventionally `:2055`) and picks the decoder from
each datagram's version field. It is a `Listener` and registers like the
others, at the Pro tier.

**Flows do not go through `Sink`.** `Sink.Publish` takes one `Event` with a
JSON payload and writes one `listener_events` row per call. A datagram holds up
to 30 flows, and an exporter sends thousands of datagrams a minute. A row per
flow with a JSON body would make every later reader parse JSON to sum bytes,
and a write per flow would cap ingest at the database's single-row insert rate.
The flow package therefore defines its own port, `flow.Store`, which takes a
batch of typed `flow.Record`s. `database.FlowRecordsRepository` writes each
batch in one transaction into `flow_records` (migration `00019`), with one
typed column per field. The rest of the decision holds: the listener owns no
SQL, and the composition root binds the port.

**Memory is bounded on both paths an exporter controls.**

- _Records._ The read loop decodes each datagram and offers its records to a
  queue of 8,192. A record that does not fit is dropped and counted. The read
  loop never waits on the database. One writer goroutine drains the queue in
  batches of up to 512, or each second. Stop closes the socket, and the writer
  flushes what is queued before it returns.
- _Templates._ v9 and IPFIX templates are keyed by exporter address, version,
  observation domain and template ID (RFC 7011 §8). The cache holds at most
  4,096 templates of at most 256 fields. When it is full, the least recently
  refreshed template is evicted. A template that has not been refreshed for an
  hour expires.

**Template loss is counted, not buffered.** A data set whose template is not
known is dropped and counted. This happens when the collector starts after
the exporter sent its templates, or after the template expires. Exporters
resend templates on a timer, so flows decode again from the next refresh.
Holding data sets until their template arrives would put an exporter-controlled
buffer back into memory. A redefinition of the same template ID, as after an
exporter restart, replaces the old template. IPFIX withdrawals, of one
template or of all of them, are honoured.

The listener logs one summary a minute while it is losing records: queue-full
drops, data sets without a template, malformed datagrams and failed batches.
The retention engine purges `flow_records` at the tier's raw horizon, and
rolls it up into `flow_conversations_hourly` and `flow_conversations_daily`
(P-C3): one row per source, destination and protocol per bucket, with ports
dropped. Those tables keep the hourly and daily horizons of the metric and probe
rollups. Top talkers and top conversations
(`/api/v1/flows/top-talkers`, `/api/v1/flows/top-conversations`) read raw rows
for a window the raw horizon covers and a rollup table past it, by the same
window resolution as the history series.

Each flow is stored with the application its protocol and ports suggest
(P-C4, `internal/appid`), named against an operator-editable signature table
when the flow arrives. The name is stored rather than derived on read so the
hourly and daily `flow_applications_*` rollups can carry it past the raw
horizon. The cost is that an edit to the table names later flows only.
`/api/v1/flows/top-applications` reads them, and
[FLOW_APPLICATIONS.md](../../FLOW_APPLICATIONS.md) documents the table.

Each batch is also checked against the operator's threat indicator list
(P-C5, `internal/indicators`) after it is offered to the store. Flows
otherwise bypass the `listener.Sink` seam. A match is the exception: it is
rare and needs an alert, so the collector publishes one `flow-indicator`
event per host and listed address in the batch through the same sink as
syslog and traps. The listener alert pipeline raises it with a pinned rule,
which operator alert rules do not replace. Seed ships no list and fetches
none. [FLOW_THREAT_INDICATORS.md](../../FLOW_THREAT_INDICATORS.md)
documents it.

Options records carry exporter metadata, not flows. The collector reads one
value from them: `systemInitTimeMilliseconds`. softflowd, nProbe and several
Cisco images send IPFIX flow times relative to exporter uptime and send the
boot time this way. The boot time is kept per exporter and observation domain,
and expires with the templates. A 32-bit millisecond uptime wraps every 49.7
days, so an uptime resolves to the instant nearest the export time that it can
denote. Without it, an uptime-relative IPFIX record is
stamped with its export time.

Stored byte and packet counts are estimates of the traffic observed, not the
sampled counts. v5 counters are scaled by the header's sampling interval. v9
and IPFIX exporters announce their rate in options records, as a 1-in-N
interval (elements 34 and 50) or as RFC 5476's selected interval and skipped
space (305 and 306). The collector keeps each rate by what it covers, most
specific first: a sampler (an options record carrying sampler ID 48 or
selector ID 302, which data records then name), an ingress interface (a v9
Interface scope or an IPFIX `ingressInterface` scope), or the whole domain.
softflowd scopes its v9 rate to an interface and its IPFIX rate to the
metering process; Cisco names a sampler. A rate carried in the data record
itself wins over all of them. Rates share the template cache's bound and
lifetime. A flow decoded before its exporter's options record arrives keeps
its sampled counts, the same trade the template cache makes for data ahead of
its template.

## Amendment 2026-10-04: sFlow on the flow collector (P-C2, seed#3090)

The flow collector also takes sFlow(R) version 5. It shares the NetFlow socket rather
than adding a second listener: a NetFlow or IPFIX datagram opens with a
two-byte version of 5, 9 or 10, and an sFlow datagram with a four-byte version,
so its first two bytes are zero. The decoder dispatches on them. An operator
points sFlow agents at the `SEED_FLOW_BIND` port, not at 6343.

An sFlow flow sample is one packet the agent sampled 1-in-N. Each sample of an
IP packet becomes one `flow_records` row standing for N packets: `packets` is
the sampling rate and `bytes` the packet's IP length times the rate. That is
the layer-3 length NetFlow counts, so rows from both protocols sum together.
The IP length comes from the header itself (the IPv4 total length, or the IPv6
payload length plus 40), not from the frame length, so it is right for a
header the agent truncated. The decoder reads the flow key from a
`sampled_header` record holding an Ethernet (with up to four VLAN tags), IPv4
or IPv6 header, or from a `sampled_ipv4` or `sampled_ipv6` record, which wins
when an agent sends both. It walks IPv6 extension headers to the transport
header and reads no ports from a non-first fragment. A sample of a packet that
is not IP is skipped. Counter samples and other enterprises' structures are
skipped too.

sFlow carries no wall clock, only agent uptime, so a row's start and end are
the time the datagram arrived. The exporter is the agent address the datagram
names, falling back to the UDP source when it names none. The observation
domain is the sub-agent ID. An interface that is not a single ifIndex
(discarded, several outputs, or unknown) is stored as 0, the NetFlow
convention.

`flow_records.version` became `format` (migration `00021`): `netflow5`,
`netflow9`, `ipfix` or `sflow5`. sFlow v5 and NetFlow v5 share version 5, so
the number alone could not say which protocol a row came from.

sFlow is a registered trademark of InMon Corp.

## Amendment 2026-10-05: the microburst listener (P-A6, seed#3029)

`internal/listener/microburst` measures sub-second saturation on the probe's
own link. It is opt-in (`SEED_MICROBURST_IFACE` names the interface), because
it reads every frame on that link, and it registers at the Pro tier like the
flow collector.

**It captures; it does not poll.** The 2026-05-29 design polled
`ifHCInOctets` at 100 ms and 10 ms. Agents refresh those counters every few
seconds (net-snmp 5.9.4 every ~3 s, measured in #3029), so a short poll reads
zero and then one jump far above line rate. The owner chose capture-timed bins
instead (OA-11, 2026-10-04):

- The listener opens the interface through the `capture.Opener` port with a
  64-byte snaplen. It reads only each frame's source MAC and original length.
  A frame sourced from the interface's own MAC is outbound, and every other
  frame is inbound.
- Each frame occupies the wire for its serialization time at the negotiated
  link speed: the captured length padded to the 60-byte minimum, plus 24 bytes
  of FCS, preamble and inter-frame gap. It starts at its capture timestamp or
  when the previous frame in that direction finished, whichever is later. A
  batch of frames the kernel stamped together, or one TSO/GRO super-frame, is
  spread at line rate instead of piling into one bin, so no bin reads above
  100 %.
- Wire time is summed into 1 ms bins per direction. Two or more consecutive
  bins at or above 90 % of line rate are one row in `microburst_events`, with
  `sampling_mode` `capture-1ms`. A single bin can be a timestamping artefact
  and is not reported.
- Like flows, bursts bypass `Sink` through their own batch port,
  `microburst.Store`. Rows age out on the metrics retention window.

It does not measure a SPAN port: a mirror carries both directions of another
port as inbound frames, which this model would sum against one direction's
capacity. Frames the kernel drops under load are not counted, so a burst can be
missed, but never invented. Estate-wide utilization stays with the SNMP
pipeline ([ADR-0033](0033-interface-counter-pipeline.md)).

## Amendment 2026-10-05: the VoIP analyser (P-A7)

`internal/listener/voip` scores the voice quality of RTP calls seen on one
interface. It is opt-in (`SEED_VOIP_IFACE` names the interface) and registers
at the Pro tier. Unlike the microburst listener it works on a SPAN port as well
as the probe's own link, because its analysis is per stream and does not depend
on direction, so it opens the interface in promiscuous mode with a `udp` filter.

- **Streams are found without signalling.** A UDP flow counts as RTP once ten
  packets in a row carry version 2, one SSRC, one scored payload type and
  consecutive sequence numbers. Seed does not parse SIP, so without the call's
  SDP only the static narrowband payload types are scored: PCMU, PCMA and
  G.729. Dynamic types and the wideband G.722 are ignored.
- **Loss and jitter follow RFC 3550.** Extended sequence numbers give
  cumulative loss (A.1, A.3), and the interarrival jitter estimate is A.8.
  Each stream is scored every minute and when it ends (5 s idle). Each window
  is one row in `voip_streams`, its own table (the old `voip_calls` had no
  writer and was dropped in `00024`).
- **The score is the E-model reduced to its delay and loss terms.** With every
  other ITU-T G.107 parameter at its default, R = 93.2 − Id − Ie,eff. Id
  is the Cole and Rosenbluth fit, which stays within 0.25 R of the full G.107
  equations up to 300 ms. Ie,eff is G.107 equation 7-29 with the codec's
  G.113 Appendix I Ie and Bpl. The delay is packetization, encoder lookahead
  and a jitter buffer of twice the mean jitter. A passive probe cannot see the
  network's one-way delay, so the score omits it and is an upper bound for a
  long path.
- **A poor window alerts.** A window at or below MOS 3.6 (R 70, the G.109
  boundary below which many users are dissatisfied) is published to `Sink` as
  a `voip-quality` event. The `voip.quality` listener rule is pinned like the
  threat indicator rule, because the operator who enabled the analyser asked
  for its alerts. Rows age out on the metrics retention window.
