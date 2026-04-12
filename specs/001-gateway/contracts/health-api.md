# Contract: Health API

**Endpoint**: `GET /health`
**Package**: `internal/gateway`
**File**: `internal/gateway/health.go`
**Date**: 2026-04-05 (revised 2026-04-05 — webhook_registered replaces last_poll_at)

---

## Purpose

Exposes the operational status of the gateway and all its configured services. Used by Docker Compose health checks, monitoring dashboards, and operators verifying a deployment.

---

## Request

```
GET /health HTTP/1.1
Host: <gateway-host>:<port>
```

No authentication required. No request body.

---

## Response — All Healthy

**HTTP Status**: `200 OK`
**Content-Type**: `application/json`

```json
{
  "status": "ok",
  "timestamp": "2026-04-05T12:00:00Z",
  "services": {
    "telegram": {
      "status": "ok",
      "webhook_registered": true,
      "webhook_registered_at": "2026-04-05T11:58:00Z"
    }
  }
}
```

---

## Response — Degraded (one or more services unhealthy)

**HTTP Status**: `200 OK`  *(health endpoints always return 200 so Docker health checks parse the body)*
**Content-Type**: `application/json`

```json
{
  "status": "degraded",
  "timestamp": "2026-04-05T12:00:00Z",
  "services": {
    "telegram": {
      "status": "error",
      "webhook_registered": false,
      "error": "setWebhook failed: Telegram responded with ok=false"
    }
  }
}
```

---

## Field Definitions

| Field | Type | Description |
|-------|------|-------------|
| `status` | string | Top-level summary: `"ok"` if all services healthy, `"degraded"` otherwise. |
| `timestamp` | string | RFC3339 UTC timestamp of this health check. |
| `services` | object | Map of service name → service status. Keys are stable identifiers (e.g., `"telegram"`). |
| `services.<name>.status` | string | `"ok"` or `"error"`. |
| `services.<name>.webhook_registered` | bool | `true` if the webhook was successfully registered with Telegram at startup. |
| `services.<name>.webhook_registered_at` | string | (optional) RFC3339 UTC timestamp of successful webhook registration. Present when `webhook_registered` is `true`. |
| `services.<name>.error` | string | (optional) Human-readable error description. Present when `status` is `"error"`. |

---

## Behaviour Contracts

| Contract | Detail |
|----------|--------|
| Response time | Must respond within 200ms (SC-003). No blocking network calls in the handler — service status is read from cached adapter state via `Healthy()`. |
| Always 200 | Returns HTTP 200 regardless of service health so Docker HEALTHCHECK can parse the body (Docker treats non-200 as container-level failure). |
| No secrets | Response body must not include tokens, credentials, or internal error traces. |
| Service list | The services map includes exactly the channels configured in `config/channels.yml`. Unconfigured services are not reported. |

---

## Docker Compose Health Check

```yaml
healthcheck:
  test: ["CMD", "wget", "-qO-", "http://localhost:8080/health"]
  interval: 30s
  timeout: 5s
  retries: 3
  start_period: 10s
```
