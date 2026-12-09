# logging

Seed's process logger, built on `log/slog`.

## Redaction

Every record is redacted before it reaches a sink. The mechanism is foundation
`pkg/redact` (ADR 0008 in foundation); this package only wires it. The
redactor:

- masks the value under any attribute key that names a credential
  (`password`, `token`, `session_id`, `apiKey`, ...);
- removes credential shapes from messages and string values, including
  `password=...`, `Bearer ...`, URL passwords, private keys, JWTs, licence keys,
  password hashes, email addresses and card numbers;
- walks maps, slices, headers and structs.

Log values as attributes, not by formatting them into the message:

```go
logging.InfoContext(ctx, "login failed", "user", name, "error", err)
```

To change what is redacted, change foundation `pkg/redact` and bump the
dependency. Do not add a redaction rule here.

## Pipeline

`InitLogger` / `InitLoggerWithBroadcaster` build:

```text
redact.Handler -> StreamingHandler (UI log stream) -> text/JSON encoder -> stdout + rotated file
```

The UI stream sits inside the redactor, so it never sees a secret
(`TestStreamedLogsAreRedacted`). An unknown `logging.level` or
`logging.format` is an error, not a silent default.

## Log injection

Every sink encodes values (`slog` text or JSON, `encoding/json` for the
stream), so a value carrying a newline cannot forge an entry. See
`log_injection_test.go`.
