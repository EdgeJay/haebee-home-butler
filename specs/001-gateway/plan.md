# Implementation Plan: Haebee Gateway

**Branch**: `001-gateway` | **Date**: 2026-04-05 | **Spec**: [spec.md](spec.md)
**Input**: Feature specification from `/specs/001-gateway/spec.md`

> **Revision note (2026-04-05):** Plan updated to reflect Article II amendment to the
> constitution. Telegram long-polling replaced with Telegram webhooks delivered via
> Cloudflare Tunnel. This is now the preferred connectivity model.

## Summary

Build the `internal/gateway` package: an HTTP server that receives inbound Telegram
messages via webhook (pushed by Telegram to a Cloudflare Tunnel endpoint), authenticates
them against an allowlist, dispatches authenticated messages to the agent loop via a
defined interface, holds unauthenticated senders in a pending state, exposes `/health`,
hot-reloads channel config, and emits structured JSON logs for every significant event.

Cloudflare Tunnel (`cloudflared`) runs as a sidecar Docker service, creating an outbound
tunnel from the local gateway HTTP server to a stable Cloudflare-managed URL — no public
IP exposed on the host machine. The Telegram adapter registers the webhook URL with
Telegram at startup and handles incoming POST requests on `/webhook/telegram`.

The agent loop is represented by a Go interface with a stub so the gateway can be built
and tested independently.

## Technical Context

**Language/Version**: Go 1.26+
**Primary Dependencies**: Go standard library (`net/http`, `log/slog`, `encoding/json`,
`sync`, `context`, `os`); `go.yaml.in/yaml/v4` for YAML parsing; `cloudflared` binary
(Docker sidecar — not a Go dependency); no other third-party runtime Go dependencies
**Storage**: None — allowlist and user profiles are read from YAML/Markdown files; no
database for this feature
**Testing**: `go test ./...` (stdlib only, per Article VII); unit tests for pure
functions; integration tests using `net/http/httptest` to simulate Telegram webhook
pushes; no real Cloudflare Tunnel required for tests
**Target Platform**: linux/amd64, linux/arm64, darwin/arm64 (per Article II)
**Project Type**: Long-running service (daemon) packaged as a Docker container
**Performance Goals**: Dispatch authenticated messages to agent loop within 500ms;
`/health` response within 200ms; startup (including webhook registration) within 5s
**Constraints**: Single statically-linked Go binary; no OS-specific syscalls; secrets
never in logs; 50 concurrent sessions without data races; Cloudflare Tunnel token
injected via env var only

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Article | Requirement | Status | Notes |
|---------|-------------|--------|-------|
| I — Primary Language | Go only | PASS | All runtime code is Go; `cloudflared` is a declared external sidecar, not Haebee core code |
| II — Portability | Deployable on linux/amd64, linux/arm64, darwin/arm64; tunneling service declared as permitted prerequisite | PASS | Cloudflare Tunnel explicitly permitted by v1.0.2 amendment; token via env var per Article V |
| III — Config via Files | Runtime config in YAML; env var substitution for secrets; hot-reload | PASS | Webhook URL and tunnel token in `config/channels.yml` via `${...}` refs; hot-reload on allowlist |
| IV — Docker-First | Multi-stage build; non-root; `cloudflared` as Docker Compose sidecar | PASS | `cloudflared` added to docker-compose.yml as a Core-tier sidecar alongside `butler`; no host-level install required |
| V — Security | Allowlist auth before dispatch; secrets redacted; webhook secret token verified | PASS | Telegram webhook `X-Telegram-Bot-Api-Secret-Token` header validated on every inbound POST (FR-002 extended) |
| VI — Modularity | All gateway logic in `internal/gateway/`; nothing in `main.go` | PASS | Webhook handler is part of the Telegram adapter; registered via `RegisterRoutes` on the gateway mux |
| VII — Testing | `go test`; integration tests without mocks for external dependencies | PASS | Telegram adapter tested using `httptest.Server` to simulate webhook push; no real tunnel needed |
| VIII — Observability | Structured JSON logs; `/health` endpoint | PASS | Webhook registration outcome logged at startup; `/health` reports tunnel connectivity |

**No violations. No Complexity Tracking entries required.**

## Project Structure

### Documentation (this feature)

```text
specs/001-gateway/
├── plan.md              ← this file
├── research.md          ← Phase 0 output (revised)
├── data-model.md        ← Phase 1 output (revised)
├── quickstart.md        ← Phase 1 output (revised)
├── contracts/
│   ├── channel-adapter.md   ← revised: RegisterRoutes added; webhook notes
│   ├── agent-loop.md        ← unchanged
│   └── health-api.md        ← minor update: tunnel status in /health
└── tasks.md             ← Phase 2 output (/speckit.tasks — NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
cmd/
└── haebee/
    └── main.go                  ← entry point only; constructs and runs gateway

internal/
├── config/
│   ├── loader.go                ← YAML loader with env-var substitution
│   ├── validator.go             ← struct-based schema validation
│   └── loader_test.go
├── gateway/
│   ├── gateway.go               ← Gateway struct: wires HTTP server + adapters + router
│   ├── server.go                ← HTTP server; registers /health and adapter routes
│   ├── health.go                ← /health handler and service status checks
│   ├── router.go                ← authenticate → dispatch → respond pipeline
│   ├── session.go               ← Session creation and lookup (in-memory)
│   ├── allowlist.go             ← Allowlist load, lookup, and hot-reload watcher
│   ├── adapter.go               ← ChannelAdapter interface (incl. RegisterRoutes)
│   ├── agentloop.go             ← AgentLoop interface + StubAgentLoop
│   ├── logger.go                ← slog JSON handler setup and secret redaction
│   ├── gateway_test.go          ← integration tests (webhook push via httptest)
│   └── telegram/
│       ├── adapter.go           ← TelegramAdapter: registers webhook; implements interface
│       ├── webhook.go           ← HTTP handler for POST /webhook/telegram
│       ├── client.go            ← Telegram Bot API client (setWebhook, sendMessage)
│       └── adapter_test.go      ← tests using httptest.Server as fake Telegram API
├── users/
│   ├── resolver.go              ← maps sender ID → USER_<id>.md profile
│   └── resolver_test.go
└── workspace/
    └── loader.go                ← reads workspace Markdown files (shared utility)

config/
├── runtime.yml                  ← gateway port, log level, config reload interval
├── channels.yml                 ← Telegram token ref, webhook URL, secret token ref, allowlist
├── providers.yml                ← (stub/empty for this feature)
├── tools.yml                    ← (stub/empty for this feature)
└── services.yml                 ← (stub/empty for this feature)

workspace/
├── SOUL.md
├── AGENTS.md
├── IDENTITY.md
├── USER.md
└── users/
    └── USER_template.md

Dockerfile
docker-compose.yml               ← Core tier: butler + cloudflared
Makefile
```

**Structure Decision**: Single Go project layout. `internal/` enforces package
boundaries per Article VI. `cmd/haebee/main.go` is the sole binary entry point.
`cloudflared` is a Docker Compose sidecar — not part of the Go source tree.
The `poller.go` from the original design is replaced by `webhook.go`.
