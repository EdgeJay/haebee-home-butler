# Tasks: Haebee Gateway

**Input**: Design documents from `/specs/001-gateway/`
**Prerequisites**: plan.md ✓, spec.md ✓, research.md ✓, data-model.md ✓, contracts/ ✓, quickstart.md ✓

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story. Tests included per project structure and testing strategy defined in plan.md and research.md.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3, US4)
- All file paths relative to repository root

---

## Phase 1: Setup (Project Initialization)

**Purpose**: Go module bootstrap, directory scaffolding, and development tooling

- [x] T001 Initialise Go module (`go mod init`) and add `go.yaml.in/yaml/v4` dependency in `go.mod` / `go.sum`
- [x] T002 Create directory structure per plan.md: `cmd/haebee/`, `internal/config/`, `internal/gateway/telegram/`, `internal/users/`, `internal/workspace/`, `config/`, `workspace/users/`
- [x] T003 [P] Create `Makefile` with targets: `build`, `test`, `test-integration`, `dev`, `down`, `lint` per quickstart.md
- [x] T004 [P] Create example config files `config/runtime.yml.example` and `config/channels.yml.example` with placeholder env-var refs matching the `RuntimeConfig` and `ChannelsConfig` schemas from data-model.md
- [x] T005 [P] Create workspace seed stub files: `workspace/SOUL.md`, `workspace/AGENTS.md`, `workspace/IDENTITY.md`, `workspace/USER.md`, `workspace/users/USER_template.md`

---

## Phase 2: Foundational (Blocking Prerequisites — US4: Configuration Loading)

**User Story 4 Goal**: The gateway reads YAML config at startup, substitutes env-var refs for secrets, validates against schema, and exits with a clear structured error on any misconfiguration.

**Independent Test**: Provide deliberately invalid or incomplete config files and confirm the gateway exits with a structured log error naming the file, field, and reason — no channel connection required.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T006 Define `RuntimeConfig` and `ChannelsConfig` Go structs (including nested `TelegramConfig` and `AllowlistEntry`) in `internal/config/loader.go` matching data-model.md Config Structures schema
- [x] T007 [P] Implement YAML loader with `go.yaml.in/yaml/v4` strict unmarshalling (`KnownFields(true)`) and `${ENV_VAR}` substitution that exits non-zero with a structured error if a referenced env var is unset, in `internal/config/loader.go`
- [x] T008 [P] Implement struct-based config validator (non-empty required fields, valid log-level values, valid port range) in `internal/config/validator.go` with exit-on-failure semantics
- [x] T009 Implement structured JSON logger with a secret-redacting `slog.Handler` wrapper in `internal/gateway/logger.go`; wrapper intercepts known secret key names and replaces values with `[REDACTED]` before passing to the underlying JSON handler
- [x] T010 [P] Write unit tests for config loader in `internal/config/loader_test.go`: env-var substitution, strict-field rejection of unknown keys, missing-required-var detection
- [x] T011 Create stub YAML configs: `config/providers.yml`, `config/tools.yml`, `config/services.yml` (empty/comment stubs for this feature)

**Checkpoint**: Config loading, validation, and structured logging are solid — user story implementation can now begin.

---

## Phase 3: User Story 1 — Authorised User Sends a Message (Priority: P1) 🎯 MVP

**Goal**: The owner sends a text message via Telegram. The gateway receives it via webhook, validates the `X-Telegram-Bot-Api-Secret-Token` header, confirms the sender is allowlisted, creates/retrieves a session, dispatches to the agent loop, and delivers the response back to the sender via the Telegram Bot API.

**Independent Test**: Start the gateway with a `StubAgentLoop`, simulate a Telegram webhook POST (valid secret token, allowlisted sender ID), and assert: structured log lines show receipt → auth pass → dispatch; `StubAgentLoop.Calls` has one entry; the fake Telegram API receives a `sendMessage` call.

### Data Model & Interfaces

- [x] T012 [P] [US1] Define gateway entity types `InboundMessage`, `AuthenticatedMessage`, `Response`, and `MessageType` / `UserRole` enums in `internal/gateway/types.go` per data-model.md Entities section
- [x] T013 [P] [US1] Define the `ChannelAdapter` interface (`RegisterRoutes`, `Start`, `Send`, `ChannelType`, `Healthy`) in `internal/gateway/adapter.go` exactly as specified in `contracts/channel-adapter.md`
- [x] T014 [P] [US1] Define the `AgentLoop` interface and `StubAgentLoop` implementation (mutex-protected call recording, configurable `Response` and `Err` fields) in `internal/gateway/agentloop.go` per `contracts/agent-loop.md`; add compile-time enforcement `var _ AgentLoop = (*StubAgentLoop)(nil)`

### Core Gateway Infrastructure

- [x] T015 [US1] Implement `AllowlistEntry` type and `Allowlist` struct with a `sync.RWMutex`-protected `Contains(senderID, channelType string) bool` lookup in `internal/gateway/allowlist.go`; load entries from `ChannelsConfig` at construction
- [x] T016 [US1] Implement `Session` struct and in-memory `SessionStore` with a `sync.RWMutex`-protected map keyed by `(channelType, senderID)` → `Session` in `internal/gateway/session.go`; `GetOrCreate` assigns ID in format `<channelType>-<senderID>-<epoch>`
- [x] T017 [US1] Implement `UserProfile` type and `Resolver` in `internal/users/resolver.go` that reads `workspace/users/USER_<senderID>.md`; if no file exists for an allowlisted sender, log a structured warning and return a default `invited` profile with no permissions
- [x] T018 [US1] Implement Markdown file reader utility `ReadFile(path string) (string, error)` in `internal/workspace/loader.go`
- [x] T019 [US1] Implement gateway router in `internal/gateway/router.go`: `allowlist.Contains` check → `session.GetOrCreate` → `users.Resolve` → `AgentLoop.Dispatch` → `adapter.Send` pipeline; emit structured log lines with `user_id`, `session_id`, `component` for every step per FR-009

### Telegram Adapter

- [X] T020 [US1] Implement Telegram Bot API HTTP client in `internal/gateway/telegram/client.go`: `SetWebhook(token, webhookURL, secret string) error` and `SendMessage(token, chatID, text string) error`; use `net/http`; log a warning on non-2xx response; never log the bot token value
- [X] T021 [US1] Implement webhook HTTP handler in `internal/gateway/telegram/webhook.go` for `POST /webhook/telegram`: (1) validate `X-Telegram-Bot-Api-Secret-Token` header → HTTP 401 + warn log on mismatch; (2) respond HTTP 200 immediately; (3) deduplicate by `update_id` via in-memory set; (4) parse Telegram Update JSON into `InboundMessage`; (5) write to `incoming chan<- InboundMessage`
- [x] T022 [US1] Implement `TelegramAdapter` struct in `internal/gateway/telegram/adapter.go` satisfying the `ChannelAdapter` interface: `RegisterRoutes` registers the webhook handler from T021; `Start` calls `client.SetWebhook` and fails fast with a non-nil error if Telegram responds `ok: false`; `Send` calls `client.SendMessage`; `Healthy` reads cached registration state without a network call
- [x] T023 [US1] Add compile-time interface enforcement `var _ gateway.ChannelAdapter = (*TelegramAdapter)(nil)` in `internal/gateway/telegram/adapter.go`

### Gateway Wiring & Entry Point

- [x] T024 [US1] Implement `Gateway` struct with `New(cfg Config, logger *slog.Logger, loop AgentLoop) *Gateway`, `RegisterAdapter(a ChannelAdapter)`, and `Run(ctx context.Context) error` in `internal/gateway/gateway.go`; `Run` calls `RegisterRoutes` on each adapter, starts the HTTP server, then starts each adapter via `Start`
- [ ] T025 [US1] Implement HTTP server setup in `internal/gateway/server.go`: create `http.ServeMux`, register `/health` and adapter routes, start `http.Server` with graceful shutdown on context cancellation
- [ ] T026 [US1] Implement `cmd/haebee/main.go` entry point: load `runtime.yml` and `channels.yml` via config loader, validate, build logger, construct `TelegramAdapter` + `StubAgentLoop`, construct and `Run` the gateway; call `os.Exit(1)` with a structured log error on any startup failure

### Tests

- [ ] T027 [P] [US1] Write unit tests for `Allowlist` in `internal/gateway/allowlist_test.go`: load from config, `Contains` hit/miss, concurrent read access under `go test -race`
- [ ] T028 [P] [US1] Write unit tests for `SessionStore` in `internal/gateway/session_test.go`: `GetOrCreate` returns existing session, creates new session with correct ID format, concurrent access under `go test -race`
- [ ] T029 [P] [US1] Write unit tests for user profile resolver in `internal/users/resolver_test.go`: file present returns profile, file absent returns default `invited` profile with warning log
- [ ] T030 [US1] Write integration test for `TelegramAdapter` in `internal/gateway/telegram/adapter_test.go` using `httptest.NewServer` to simulate both the Telegram Bot API (setWebhook, sendMessage) and the inbound webhook push; assert secret-token validation, deduplication, and `InboundMessage` channel output
- [ ] T031 [US1] Write gateway integration test in `internal/gateway/gateway_test.go`: start gateway with `StubAgentLoop`, POST a simulated webhook with valid secret and allowlisted sender, assert `StubAgentLoop.Calls` has one entry and the fake Telegram API receives a `sendMessage` call

**Checkpoint**: User Story 1 fully functional — authorised messages route end-to-end with the stub agent loop. Run `go test ./...` and follow quickstart.md steps 1–6 to validate.

---

## Phase 4: User Story 2 — Unauthenticated Sender Triggers Onboarding (Priority: P2)

**Goal**: An unknown sender messages Haebee. The gateway recognises the sender is not allowlisted, sends a holding reply to the unknown sender, notifies the owner, and never dispatches to the agent loop.

**Independent Test**: POST a webhook from an unlisted sender ID; assert: structured log shows auth failure; adapter's `sendMessage` is called with a holding reply; `StubAgentLoop.Calls` remains empty.

### Data Model

- [ ] T032 [P] [US2] Define `PendingRequest` struct with `PendingState` enum (`pending`, `approved`, `rejected`) and an in-memory `PendingStore` with a `sync.RWMutex`-protected map in `internal/gateway/pending.go` per data-model.md PendingRequest entity

### Implementation

- [ ] T033 [US2] Extend the gateway router in `internal/gateway/router.go` to handle the allowlist-miss path: check/upsert `PendingStore` entry, increment `MessageCount`, call `adapter.Send` with a holding reply to the unknown sender, log auth failure with `user_id` and `channel_type`; do not call `AgentLoop.Dispatch`
- [ ] T034 [US2] Implement owner notification in `internal/gateway/router.go`: on first contact from a pending sender (`MessageCount == 1`), call `adapter.Send` to deliver a notification to the owner's `SenderID` (identify owner as the `AllowlistEntry` with `label: "owner"`)
- [ ] T035 [US2] Handle unsupported message types (FR-012) in `internal/gateway/router.go`: if `InboundMessage.MessageType == unsupported`, call `adapter.Send` with an unsupported-type notice and log the event; do not call `AgentLoop.Dispatch` regardless of allowlist status

### Tests

- [ ] T036 [P] [US2] Write unit test for the router's auth-failure path in `internal/gateway/gateway_test.go`: pending sender receives holding reply, `StubAgentLoop.Calls` is empty, `PendingStore` entry exists
- [ ] T037 [P] [US2] Write unit test for subsequent messages from a pending sender in `internal/gateway/gateway_test.go`: `MessageCount` incremented on each message, still no dispatch, owner not re-notified
- [ ] T038 [P] [US2] Write unit test for unsupported message type in `internal/gateway/gateway_test.go`: sender receives unsupported-type notice, no dispatch even for allowlisted sender

**Checkpoint**: User Stories 1 AND 2 independently functional. All unauthenticated paths are blocked and verified.

---

## Phase 5: User Story 3 — Gateway Health Check (Priority: P3)

**Goal**: `GET /health` returns a JSON payload reporting the status of each configured channel adapter, including `webhook_registered` reflecting `TelegramAdapter.Healthy()`, within 200ms with no blocking network calls.

**Independent Test**: Call `GET /health` against a running gateway; assert HTTP 200, JSON structure matches `contracts/health-api.md`, `services.telegram.webhook_registered` reflects actual adapter state, response arrives within 200ms.

### Implementation

- [ ] T039 [US3] Implement `GET /health` handler in `internal/gateway/health.go`: iterate registered adapters, call `adapter.Healthy()` for each, build JSON response per `contracts/health-api.md` schema (`status`, `timestamp`, `services.<name>.status`, `webhook_registered`, optional `webhook_registered_at` and `error`)
- [ ] T040 [US3] Register `/health` route on the gateway mux in `internal/gateway/server.go` (no authentication required per health-api.md)
- [ ] T041 [US3] Add `webhookRegisteredAt time.Time` field to `TelegramAdapter` health state in `internal/gateway/telegram/adapter.go`: set on successful `setWebhook` response; included in `Healthy()` cached state; surface in health response via a `HealthDetail()` method or exported fields
- [ ] T042 [US3] Add Docker Compose `healthcheck` directive to the `butler` service in `docker-compose.yml` per `contracts/health-api.md` (`wget -qO- http://localhost:8080/health`, interval 30s, timeout 5s, retries 3, start_period 10s)

### Tests

- [ ] T043 [P] [US3] Write unit tests for the `/health` handler in `internal/gateway/health_test.go`: all-healthy response returns `status: "ok"` with `webhook_registered: true`; degraded response when adapter `Healthy()` returns false returns `status: "degraded"` with `status: "error"` for that service
- [ ] T044 [P] [US3] Write unit test confirming `/health` handler completes without blocking: stub adapter `Healthy()` returns immediately; assert handler returns before a 200ms deadline

**Checkpoint**: All three user stories independently functional. Health endpoint operational for Docker monitoring.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Hot-reload, reconnection, Docker packaging, and edge case hardening across all stories.

- [ ] T045 Implement allowlist hot-reload watcher in `internal/gateway/allowlist.go`: background goroutine with a ticker at the `ConfigReloadInterval` from `runtime.yml` (default 10s), SHA-256 checksum of `channels.yml` to detect changes, atomic `sync.RWMutex` swap of the in-memory allowlist on change (satisfies FR-010, SC-006)
- [ ] T046 [P] Implement exponential backoff reconnection in `internal/gateway/telegram/adapter.go`: if `setWebhook` fails after successful startup, retry with backoff (initial 1s, max 60s) until `ctx` is cancelled; log each attempt with attempt count and backoff duration (satisfies FR-013, SC-007)
- [ ] T047 [P] Write `Dockerfile`: multi-stage build `golang:1.26-alpine` builder → `scratch` runtime; `CGO_ENABLED=0` for a static binary; copy CA certificates from builder; create and use a non-root user (`uid=1000`) per research.md §7; target `linux/amd64` and `linux/arm64`
- [ ] T048 [P] Write `docker-compose.yml`: `butler` service (non-root user, healthcheck, no host-port exposure in production) + `cloudflared` sidecar (`cloudflare/cloudflared:latest`, `tunnel --no-autoupdate run`, `TUNNEL_TOKEN: "${CLOUDFLARE_TUNNEL_TOKEN}"`, `depends_on: butler`) on a shared `internal` network per research.md §9
- [ ] T049 [P] Add `go test -race ./...` to the `test` Makefile target to surface data races under concurrent load (satisfies FR-011, SC-002)
- [ ] T050 Run quickstart.md validation end-to-end: `go test ./...` passes, `make build` produces a static binary, `config/*.yml.example` files match data-model.md schemas, all structured log lines include required fields per FR-009

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: No dependencies — start immediately
- **Phase 2 (Foundational/US4)**: Depends on Phase 1 completion — **BLOCKS all user story phases**
- **Phase 3 (US1)**: Depends on Phase 2 — MVP delivery target
- **Phase 4 (US2)**: Depends on Phase 2 and T019 (router) from Phase 3
- **Phase 5 (US3)**: Depends on Phase 2 and T022 (TelegramAdapter) from Phase 3
- **Phase 6 (Polish)**: Depends on Phases 3, 4, and 5 being complete

### User Story Dependencies

- **US4 (P2)**: Foundational — must be complete before all other stories
- **US1 (P1)**: Starts after Phase 2; no dependency on US2 or US3
- **US2 (P2)**: Extends router from US1 (T019/T033); can start after T019 is merged
- **US3 (P3)**: Needs `Healthy()` from TelegramAdapter (T022); can start after T022 is merged

### Within Each User Story

- Interfaces and types before implementations
- Core infrastructure before adapters
- Adapters before gateway wiring
- Unit tests can be written in parallel with their implementation targets

### Parallel Opportunities

- T003, T004, T005 (Phase 1) in parallel after T002
- T007, T008, T010 (Phase 2) in parallel after T006
- T012, T013, T014 (Phase 3 interfaces) in parallel at phase start
- T015, T016, T017, T018 (Phase 3 infrastructure) in parallel after T012
- T027, T028, T029 (Phase 3 unit tests) in parallel with their implementation targets
- T030, T031 (Phase 3 integration tests) in parallel after T022–T025
- T036, T037, T038 (Phase 4 tests) in parallel with Phase 4 implementation
- T043, T044 (Phase 5 tests) in parallel with Phase 5 implementation
- T046, T047, T048, T049 (Phase 6) in parallel

---

## Parallel Example: User Story 1 (Phase 3)

```bash
# Launch interface definitions together (no dependencies between them):
Task T012: "Define entity types in internal/gateway/types.go"
Task T013: "Define ChannelAdapter interface in internal/gateway/adapter.go"
Task T014: "Define AgentLoop interface and StubAgentLoop in internal/gateway/agentloop.go"

# Then launch core infrastructure together (after T012):
Task T015: "Implement Allowlist in internal/gateway/allowlist.go"
Task T016: "Implement SessionStore in internal/gateway/session.go"
Task T017: "Implement UserProfile Resolver in internal/users/resolver.go"
Task T018: "Implement workspace loader in internal/workspace/loader.go"

# Unit tests can run in parallel with implementation:
Task T027: "Unit tests for Allowlist" (alongside T015)
Task T028: "Unit tests for SessionStore" (alongside T016)
Task T029: "Unit tests for UserProfile Resolver" (alongside T017)
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (US4) — CRITICAL, blocks all stories
3. Complete Phase 3: User Story 1 (authorised message flow end-to-end)
4. **STOP and VALIDATE**: Run `go test ./...`; follow quickstart.md steps 1–6
5. Demo: send a real Telegram message and receive the stub response

### Incremental Delivery

1. Setup + Foundational (US4) → Config loading and logging solid
2. US1 → Authorised message routing live (MVP)
3. US2 → Unauthenticated senders blocked, onboarding triggered
4. US3 → Health endpoint operational for Docker monitoring
5. Phase 6 → Hot-reload, reconnection, Docker packaging production-ready

### Suggested MVP Scope

Complete Phases 1, 2, and 3 (T001–T031). This delivers a fully functional gateway that:
- Loads and validates YAML config at startup
- Accepts Telegram webhook messages via Cloudflare Tunnel endpoint
- Validates webhook secret tokens
- Authenticates senders against the allowlist
- Creates sessions and resolves user profiles
- Dispatches to the `StubAgentLoop` and returns responses to Telegram
- Is fully testable with `go test ./...` — no real Cloudflare Tunnel or Telegram token required

---

## Notes

- `[P]` tasks operate on different files with no outstanding dependencies — safe to parallelise
- `[US1]`/`[US2]`/`[US3]` labels map tasks to specific user stories for traceability
- All tests use `net/http/httptest` — no real Telegram token or Cloudflare Tunnel required for any test tier
- Integration tests use build tag `//go:build integration` and are gated behind `make test-integration`
- Secrets must never appear in log output — the redacting logger from T009 is non-optional infrastructure
- `go test -race ./...` must pass before any phase is considered complete (SC-002: 50 concurrent sessions, no data races)
- Commit after each task or logical group; stop at any checkpoint to validate the story independently
