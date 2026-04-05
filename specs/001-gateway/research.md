# Research: Haebee Gateway

**Phase**: 0 — Outline & Research
**Date**: 2026-04-05
**Branch**: `001-gateway`

---

## 1. Telegram Bot API: Webhook via Cloudflare Tunnel

> **Revised 2026-04-05**: Original decision was long-polling. Superseded by user
> directive following Article II amendment (v1.0.2) that explicitly permits tunneling
> services as a declared prerequisite. Webhook is now the preferred model.

**Decision**: Telegram webhook delivered via Cloudflare Tunnel (`cloudflared`)

**Rationale**: Webhook mode is strictly superior to long-polling for latency and
efficiency: Telegram pushes updates immediately on message receipt rather than Haebee
polling every 30 seconds. The previous blocker — requiring a public IP — is eliminated
by Cloudflare Tunnel. `cloudflared` establishes an outbound-only persistent connection
from the Docker network to Cloudflare's edge; Telegram's HTTPS POST is routed inward
through that tunnel. The host machine exposes no open inbound ports. This is *more*
secure than long-polling's outbound-only model while delivering lower latency.

Cloudflare Tunnel satisfies Article II because:
- It is a declared prerequisite (token via env var, per Article V)
- It runs as a Docker Compose sidecar — no host-level installation required
- It is portable: the same `docker-compose.yml` works on any machine with a
  Cloudflare tunnel token

**Alternatives considered**:
- Long-polling (original choice): Eliminated. Now that a tunnel is available, polling
  is strictly inferior (higher latency, wastes API quota, more complex offset tracking).
- ngrok: Similar to Cloudflare Tunnel but proprietary, rate-limited on free tier, and
  generates ephemeral URLs that change on restart. Rejected in favour of Cloudflare
  Tunnel which supports stable custom subdomains.
- Self-hosted reverse proxy (nginx + Let's Encrypt): Requires a public IP and DNS.
  Contradicts the home-lab portability requirement. Rejected.

**Implementation detail** (recorded for planning, not in spec):
- `cloudflared` Docker image: `cloudflare/cloudflared:latest` — pinned to a digest in
  production for reproducibility
- Tunnel token injected via `${CLOUDFLARE_TUNNEL_TOKEN}` env var; never in YAML
- Webhook URL: `https://<tunnel-domain>/webhook/telegram` — configured in
  `config/channels.yml` as `webhook_base_url: "${TELEGRAM_WEBHOOK_BASE_URL}"`
- Telegram webhook secret token: a randomly generated value stored as
  `${TELEGRAM_WEBHOOK_SECRET}` and passed to `setWebhook`; verified in the gateway
  on every incoming POST via `X-Telegram-Bot-Api-Secret-Token` header
- Webhook registration: `TelegramAdapter.Start` calls `setWebhook` once at startup;
  if registration fails, startup fails (non-zero exit) with a clear error log
- Deduplication: Telegram guarantees at-least-once delivery on webhook (it retries
  on non-200 responses); the adapter must respond HTTP 200 immediately and process
  asynchronously to prevent Telegram timeout retries from duplicating work
- On shutdown: optionally call `deleteWebhook` to cleanly deregister (best-effort;
  not required for correctness)

---

## 2. YAML Parsing Library

**Decision**: `go.yaml.in/yaml/v4`

**Rationale**: The constitution (Article I) prohibits other *runtime languages* in the core engine — it does not prohibit Go packages. `go.yaml.in/yaml/v4` is the official successor to `gopkg.in/yaml.v3`, maintained by the YAML organisation. The v3 module has been archived. v4 retains the same API surface (`yaml.Unmarshal`, struct tags, `KnownFields(true)` for strict unmarshalling to catch unrecognised config fields per FR-006), and has no transitive dependencies.

**Alternatives considered**:
- `gopkg.in/yaml.v3`: Original choice; archived and superseded by `go.yaml.in/yaml/v4`. Rejected in favour of the actively maintained official port.
- Hand-rolled YAML parser: Not feasible; Go stdlib has no YAML support.
- `github.com/goccy/go-yaml`: Capable, but `go.yaml.in/yaml/v4` is the canonical successor and sufficient for config-file parsing.

---

## 3. Structured Logging

**Decision**: `log/slog` (Go standard library, available since Go 1.21)

**Rationale**: `log/slog` produces structured JSON output via `slog.NewJSONHandler`, requires no third-party dependency, satisfies Article I (stdlib), and directly produces the log format required by Article VIII (`timestamp`, `level`, `component`, etc.). Custom attributes (`session_id`, `user_id`) are added with `slog.With`.

Secret redaction is implemented as a custom `slog.Handler` wrapper that inspects attribute values against a set of known-secret key names and replaces their values with `[REDACTED]` before passing to the underlying JSON handler.

**Alternatives considered**:
- `github.com/rs/zerolog`: Faster, but third-party and adds a dependency for functionality stdlib now covers.
- `go.uber.org/zap`: Same objection.

---

## 4. Hot-Reload Strategy for Channel Config

**Decision**: Periodic polling with a configurable interval (default 10s)

**Rationale**: A background goroutine re-reads `config/channels.yml` on a ticker, computes a checksum of the file contents, and on change atomically swaps the in-memory allowlist (`sync.RWMutex`). This approach:
- Has zero third-party dependencies (no `fsnotify`)
- Satisfies SC-006 (reload within 10 seconds)
- Works identically inside Docker containers where inotify events are sometimes unreliable
- Is safe under concurrent read access via `sync.RWMutex`

**Alternatives considered**:
- `github.com/fsnotify/fsnotify`: Event-driven, lower latency, but adds a dependency and has documented edge cases in Docker/overlay2 filesystems. Rejected in favour of simplicity.
- OS signal (SIGHUP): Requires operator action; does not satisfy automatic hot-reload requirement.

---

## 5. AgentLoop Interface (Stub Design)

**Decision**: Define `AgentLoop` as a Go interface in `internal/gateway/agentloop.go`; provide a `StubAgentLoop` implementation for testing.

**Rationale**: The agent loop is a future feature. The gateway must be independently testable without it (see spec User Story 1 Independent Test). A minimal interface with a single `Dispatch(ctx context.Context, msg AuthenticatedMessage) (Response, error)` method decouples the gateway from any future agent loop implementation. The stub returns a canned response and records calls for assertion in tests.

This also satisfies Article VI's dependency direction rule: `agent` package will implement the interface defined in `gateway`, meaning gateway does not import from agent.

---

## 6. Session Management

**Decision**: In-memory session map with mutex; no persistence for this feature.

**Rationale**: Sessions are keyed by `(channelType, senderID)`. The spec assumption explicitly defers database-backed session storage. An in-memory map protected by `sync.RWMutex` is sufficient to satisfy FR-011 (concurrent session handling) and SC-002 (50 concurrent sessions). Sessions survive as long as the process runs; on restart, new sessions are created for returning users with no data loss risk (there is no session state to lose in this feature's scope).

---

## 7. Dockerfile Design

**Decision**: Multi-stage build — `golang:1.26-alpine` builder → `scratch` runtime.

**Rationale**: Article IV mandates `scratch` or `alpine` for the runtime image. `scratch`
produces the smallest possible image (only the statically-linked binary and CA
certificates). The binary must be built with `CGO_ENABLED=0` and `GOARCH`/`GOOS` set
for the target platform. A non-root user is created in the builder stage and the
UID/GID is carried into the scratch image via `--chown`.

CA certificates (`ca-certificates` package from alpine builder) must be copied to the
scratch image so that outbound HTTPS calls to `api.telegram.org` (for `setWebhook` and
`sendMessage`) succeed.

---

## 9. Cloudflare Tunnel Sidecar Design

**Decision**: `cloudflared` runs as a Docker Compose sidecar service in the Core tier,
configured with a pre-provisioned tunnel token.

**Rationale**: Using a pre-provisioned tunnel (token-based) rather than a named tunnel
config file means no tunnel config YAML needs to be managed inside the repo. The token
encapsulates the tunnel identity and routing rules. It is injected via
`${CLOUDFLARE_TUNNEL_TOKEN}` and never written to disk or logged.

**Docker Compose service definition** (illustrative):
```yaml
cloudflared:
  image: cloudflare/cloudflared:latest
  restart: unless-stopped
  command: tunnel --no-autoupdate run
  environment:
    TUNNEL_TOKEN: "${CLOUDFLARE_TUNNEL_TOKEN}"
  depends_on:
    - butler
  networks:
    - internal
```

**Routing**: The Cloudflare dashboard maps `<tunnel-domain>/webhook/telegram` →
`http://butler:8080/webhook/telegram` within the Docker Compose internal network. The
`butler` container is never exposed on a host port in production — only `cloudflared`
makes outbound connections.

**Local development without a tunnel**: For unit and integration tests, no tunnel is
required. The `httptest.Server` simulates Telegram's push. For manual local testing, a
developer may temporarily use `cloudflared tunnel --url http://localhost:8080` with a
temporary tunnel (no token needed) and set `TELEGRAM_WEBHOOK_BASE_URL` accordingly.
This is not committed to `docker-compose.yml`.

---

## 8. Testing Strategy

**Decision**: Two tiers for the gateway package. No real Cloudflare Tunnel or Telegram
token required for any test tier.

**Unit tests** (no Docker, no network):
- Config loader: env-var substitution, strict field validation, missing-var exit
- Allowlist: load, lookup, concurrent read, hot-reload swap
- Logger: secret redaction (known key names produce `[REDACTED]`)
- Router: auth decision logic with mock allowlist
- Webhook handler: `X-Telegram-Bot-Api-Secret-Token` header validation (present/absent/wrong)

**Integration tests** (Docker-based, per Article VII):
- Telegram adapter: uses `net/http/httptest.Server` to simulate both the Telegram Bot
  API (for `setWebhook` and `sendMessage` calls) and the inbound webhook push. The test
  sends a POST to the gateway's `/webhook/telegram` endpoint directly — no real tunnel
  needed.
- Gateway end-to-end: brings up the gateway with a `StubAgentLoop`, sends a simulated
  Telegram webhook POST, asserts log output and stub call count, asserts the adapter
  calls the fake Telegram API's `sendMessage`.
- Health endpoint: asserts JSON structure, status values, and tunnel connectivity field.

**Contract tests**:
- `ChannelAdapter` interface: each concrete adapter must satisfy the interface contract
  verified at compile time (`var _ ChannelAdapter = (*TelegramAdapter)(nil)`)
- `AgentLoop` interface: same pattern for the stub

All tests run with `go test ./...`. Integration tests are gated behind a build tag
`//go:build integration` and are excluded from the fast unit-test pass.
