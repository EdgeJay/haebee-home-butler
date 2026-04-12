# Data Model: OpenObserve Log Monitoring

**Phase**: 1 — Design  
**Date**: 2026-04-12  
**Branch**: `002-openobserve-logging`

---

## Log Entry

The atomic unit of data flowing through the pipeline. Produced by butler's
`slog.NewJSONHandler`, forwarded by Vector, and stored in OpenObserve.

### Required fields (always present)

| Field | Type | Description |
|-------|------|-------------|
| `time` | RFC3339 string | Log record timestamp, e.g. `2026-04-12T10:00:00.123Z` |
| `level` | string | Severity: `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `msg` | string | Human-readable log message |

### Optional context fields (present when applicable)

| Field | Type | Description |
|-------|------|-------------|
| `session_id` | string | Active session identifier, present when handling an inbound message |
| `user_id` | string | Telegram user ID of the inbound sender, present when authenticated |
| `update_id` | integer | Telegram update ID, present on webhook receipt |
| `component` | string | Source Go package name (e.g. `gateway`, `router`, `telegram`) |
| `webhook_registered` | boolean | Present in health-check related log entries |

### Enrichment fields added by Vector

These fields are injected by Vector before delivery to OpenObserve and are NOT present
in butler's raw output:

| Field | Type | Description |
|-------|------|-------------|
| `container_name` | string | Docker container name (e.g. `haebee-home-butler-butler-1`) |
| `service` | string | Always `butler` — derived from the Docker label |
| `stream` | string | `stdout` or `stderr` |

---

## OpenObserve Stream

The logical destination inside OpenObserve where butler log entries are stored.

| Attribute | Value |
|-----------|-------|
| Organisation | `default` (OpenObserve default org, used for single-tenant setup) |
| Stream name | `butler` |
| Stream type | `logs` |
| Ingestion endpoint | `POST /api/default/butler/_json` |
| Retention | OpenObserve default (no explicit TTL set; disk-based retention) |

OpenObserve creates the stream automatically on first successful ingest — no manual
stream creation is required.

---

## Vector Pipeline

The Vector data pipeline has three stages:

### Source: `butler_docker_logs`
- **Type**: `docker_logs`
- **Filters**: `label_include: { haebee.service: butler }` — captures only butler's container logs
- **Output event**: One event per log line, with the raw JSON string in the `.message` field

### Transform: `parse_butler_json`
- **Type**: `remap` (VRL — Vector Remap Language)
- **Operation**: Parse `.message` as JSON and promote all fields to the event root
- **Error handling**: On parse failure, retain the raw message and add an `_parse_error` field
- **Output event**: Structured event with all butler slog fields at the root level

### Sink: `openobserve_ingest`
- **Type**: `http`
- **Destination**: `http://openobserve:5080/api/default/butler/_json`
- **Auth**: HTTP Basic Auth using `${OPENOBSERVE_ROOT_EMAIL}` / `${OPENOBSERVE_ROOT_PASSWORD}`
- **Encoding**: JSON array (NDJSON batch)
- **Batching**: Up to 100 events or 10 seconds, whichever comes first

---

## Service Dependencies

```
butler (produces JSON logs to stdout)
  └── Docker daemon (captures container stdout)
        └── vector (reads via docker socket, transforms, POSTs)
              └── openobserve (stores + indexes, serves UI)
                    └── cloudflared (routes observe.<tunnel-domain> → openobserve:5080)
```

Vector depends on the Docker daemon (host socket) and OpenObserve being reachable.
Butler has no dependency on Vector or OpenObserve — log shipping is entirely decoupled
from the butler process.
