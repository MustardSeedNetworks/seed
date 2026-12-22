# Outbound alert webhook

Seed detects, records and displays alerts. The webhook is the one way it
**sends** one: a signed JSON POST to a receiver you run, so Seed can be bridged
into the Slack, PagerDuty, or SIEM you already have.

It is one of four transports; the others are email through your own mail
relay ([ALERT_EMAIL.md](ALERT_EMAIL.md)), syslog to your collector
([ALERT_SYSLOG.md](ALERT_SYSLOG.md)) and SNMP traps to your trap receiver
([ALERT_TRAP.md](ALERT_TRAP.md)). Each records its own outcome on the
alert, so a working webhook cannot hide a relay that refuses every message. There is
no per-user delivery preference, no on-call schedule and no digest batching —
those belong to the notification system you already operate. An alert nobody
acknowledges can be sent again on a per-rule schedule
([ALERT_ESCALATION.md](ALERT_ESCALATION.md)).

## Enabling it

The webhook is off until an operator configures it, and nothing is sent, logged
or retried while it is off. An air-gapped install loses the feature, never
function.

Configure it in **Settings → Alert Delivery**:

| Field | Meaning |
| --- | --- |
| Receiver URL | Absolute `http`/`https` address. No userinfo (`https://user:pw@…` is refused). Clearing it turns delivery off. |
| Signing secret | Shared material for the HMAC. Required whenever a URL is set. |

The change takes effect immediately — the running daemon re-points itself, and
no restart is needed. To check the saved receiver end to end, an operator can
send it a test alert:

```text
POST /api/v1/settings/alerts/test   {"channel": "webhook"}
```

It answers `200 {"sent": true}`, or `502 DELIVERY_FAILED` carrying the
receiver's own answer (`receiver answered 401 for alert 0`), or `409` when no
receiver is saved. It tests the saved receiver only, never a URL named in the
request. A URL that could never receive a POST is refused at the
API with the reason, rather than stored as a setting that silently never
delivers.

The signing secret is stored as keyring ciphertext (the `enc:` prefix,
ADR-0015), so `config.json` and every backup of it hold the ciphertext and never
the key. It is never served back: the settings screen reports only that a secret
is set, and typing a new one replaces it. A new receiver URL needs its secret
entered again.

Seed read these from `SEED_ALERT_WEBHOOK_URL` and `SEED_ALERT_WEBHOOK_SECRET`
before v1. Those variables are gone and are not read as a fallback; configure
the receiver in Settings.

If a stored receiver is unusable — malformed, wrong scheme, or no secret — Seed
logs an error and runs without delivery. It does not refuse to start: a typo in
an optional integration must not take down the diagnostics the box was installed
for. Look for `alert webhook not configured` in the log. The same is true of a
secret this install cannot decrypt, which is what a profile imported from
another deployment carries: delivery stays off until the secret is set again
here.

On a successful start the log line is `alert webhook configured` with an
`endpoint` field holding scheme and host only. The path and query are withheld
because most receivers (Slack, Teams, PagerDuty) carry their per-channel secret
in the path.

Alert delivery rides on the alert pipelines, which are Pro-tier engines. On Free
and Starter the pipelines do not run, so there are no alerts to deliver.

## What arrives

One POST per alert, `Content-Type: application/json`:

```json
{
  "alert": {
    "id": 42,
    "type": "performance",
    "severity": "critical",
    "title": "Filesystem / critical on t-1",
    "message": "Usage crossed 95%: 97.0% of 1000 bytes",
    "source": "alert-observation-pipeline",
    "acknowledged": false,
    "resolved": false,
    "createdAt": "2026-09-14T12:00:00Z"
  },
  "sentAt": "2026-09-14T12:00:01Z"
}
```

The alert object is the same shape `GET /api/v1/alerts` returns, without the
`deliveries` field: the receiver is told about the alert, not about Seed's
bookkeeping for the delivery it is part of. It is nested under `alert` so later
envelope fields cannot collide with an alert field.

An alert that heads a cluster of correlated alerts, and has a rule Seed can
explain, also carries its narrative: the same summary, evidence and next check
the Alerts page shows, in English. It is a sibling of `alert`:

```json
{
  "alert": { "id": 43, "rule": "snmp-interface-down", "...": "..." },
  "narrative": {
    "summary": "Interface Gi0/3 on core-sw1 went down while it was administratively up.",
    "evidence": [
      "ifOperStatus went from up to down on ifIndex 3 at 2026-09-14T12:00:00Z.",
      "ifInErrors on Gi0/3 peaked at 12 per second in the 15 minutes before it went down."
    ],
    "nextCheck": "Gi0/3 was counting errors before it went down, so the link is failing physically. Replace or reseat the cable and the optic on Gi0/3, then read the error counters of the far-end port."
  },
  "sentAt": "2026-09-14T12:00:01Z"
}
```

`narrative` is absent when the alert has none: an alert another alert caused
(its `rootCauseId` names the one whose narrative covers it), or a rule with no
narrative. It is read when the alert is sent, so an escalation also names the
alerts correlated with it since it was first sent.

Headers:

| Header | Value |
| --- | --- |
| `X-Seed-Signature` | `sha256=<hex>` — HMAC-SHA256, described below |
| `X-Seed-Timestamp` | Unix seconds at which the attempt was signed |
| `X-Seed-Alert-Id` | The alert's numeric id, for de-duplicating retries |

## Verifying the signature

The signed message is the timestamp, a literal `.`, then the exact request body:

```text
HMAC-SHA256(secret, "<X-Seed-Timestamp>" + "." + <raw body bytes>)
```

Compare in **constant time** (`hmac.compare_digest` in Python, `hmac.Equal` in
Go, `crypto.timingSafeEqual` in Node) — a byte-by-byte `==` leaks the expected
value one character at a time. Verify against the raw bytes you received, before
any JSON re-encoding: re-serializing changes key order and whitespace and the
signature will not match.

The timestamp is inside the signed message so a captured delivery cannot be
replayed indefinitely. Reject anything older than a few minutes.

```python
import hashlib, hmac

def verify(body: bytes, headers, secret: str) -> bool:
    signed = headers["X-Seed-Timestamp"].encode() + b"." + body
    expected = "sha256=" + hmac.new(secret.encode(), signed, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, headers["X-Seed-Signature"])
```

## Delivery behaviour

- **Never blocks detection.** Deliveries are queued and sent on their own
  goroutine. If the receiver is slow enough to fill the queue (256 pending), the
  overflow is dropped and counted. The alert is already in the inbox; the
  pipeline tick does not wait on someone else's endpoint.
- **Bounded retry, not a queue.** Three attempts per alert with linear backoff
  (0s, 2s, 4s). A receiver that is down loses the delivery — Seed is a
  diagnostic appliance, not a message broker.
- **5xx, 408 and 429 are retried; other 4xx are not.** A receiver that rejects
  this body will reject it again, and retrying only duplicates the load.
- **2xx is success.** Any 2xx counts as delivered; the response body is ignored.

Answer quickly and do the work asynchronously. Each attempt times out after 10
seconds, and a receiver that takes longer than the queue drains costs
deliveries.

## Receiver checklist

- Terminate TLS; the signature proves origin, not confidentiality.
- Treat `X-Seed-Alert-Id` as the idempotency key — a retry after a timeout can
  arrive twice.
- Return 2xx as soon as the delivery is durable, before you process it.
- Return a 4xx you mean: it stops the retries.
