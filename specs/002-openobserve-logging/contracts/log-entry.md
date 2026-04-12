# Contract: Butler Log Entry Format

**Type**: Producer/Consumer Interface  
**Producer**: `butler` container (Go `slog.NewJSONHandler` writing to stdout)  
**Consumer**: `vector` container (reads via Docker daemon, ships to OpenObserve)  
**Date**: 2026-04-12

---

## Contract

Butler emits one JSON object per line to stdout. Vector treats each line as a single
log event. The contract between butler and Vector is the JSON structure of each line.

### Minimum valid entry

```json
{
  "time": "2026-04-12T10:00:00.123456789Z",
  "level": "INFO",
  "msg": "webhook received"
}
```

### Full entry with all optional context fields

```json
{
  "time": "2026-04-12T10:00:00.123456789Z",
  "level": "INFO",
  "msg": "authentication passed",
  "session_id": "sess_7f3a2b",
  "user_id": "123456789",
  "update_id": 987654321,
  "component": "router"
}
```

---

## Field Constraints

| Field | Type | Required | Constraints |
|-------|------|----------|-------------|
| `time` | RFC3339Nano string | Yes | Go `time.Time` marshalled by `slog.JSONHandler`; always UTC |
| `level` | string | Yes | One of: `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `msg` | string | Yes | Non-empty; must never contain raw secret values (enforced by `redactingHandler`) |
| `session_id` | string | No | Present only when a session is active |
| `user_id` | string | No | Telegram user ID as string; present only when sender is authenticated |
| `update_id` | number | No | Telegram update ID (integer); present only on webhook events |
| `component` | string | No | Identifies the source Go package |

---

## Secret Redaction Guarantee

Butler's `redactingHandler` (see `internal/gateway/logger.go`) ensures that the
`TELEGRAM_BOT_TOKEN` and any field value matching the webhook secret pattern are
replaced with `[REDACTED]` before the log line is written. Downstream consumers
(Vector, OpenObserve) will never receive raw secret values in log entries.

---

## Vector Processing Contract

Vector MUST:
1. Parse each line as JSON. If parsing fails, emit the raw line with an added
   `_parse_error: true` field rather than dropping the event.
2. Preserve all original fields from butler's JSON output without modification.
3. Deliver events to OpenObserve within 10 seconds of receipt (batch timeout).
4. Retry failed deliveries to OpenObserve with exponential back-off; do not drop events
   on transient HTTP errors.
5. Never log OpenObserve credentials to its own output.
