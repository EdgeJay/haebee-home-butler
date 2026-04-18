---
description: "Task list for 004-workspace-agent-files"
---

# Tasks: Workspace Agent Configuration Files

**Input**: Design documents from `/specs/004-workspace-agent-files/`  
**Prerequisites**: plan.md ✅ | spec.md ✅ | research.md ✅ | data-model.md ✅ | contracts/ ✅

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: US1–US5 maps to user stories in spec.md

---

## Phase 1: Foundational (Blocking Prerequisites)

**Purpose**: Module dependency and shared parsing utility that every user story phase depends on. No parser or agent work can begin until T002 compiles cleanly.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T001 Add `github.com/ollama/ollama/api` to `go.mod` and `go.sum` by running `go get github.com/ollama/ollama/api` from the repo root
- [x] T002 [P] Create `internal/memory/parser.go` implementing `parseSections(content string) map[string]string` using the line-by-line `## ` heading scanner pattern; add `internal/memory/parser_test.go` covering: normal multi-section content, empty string input, whitespace-only input, and `###` sub-headings (must not be treated as section boundaries)

**Checkpoint**: `go build ./...` passes. `parseSections` compiles and tests pass.

---

## Phase 2: User Story 1 — Operator Customises Agent Personality via SOUL.md (Priority: P1) 🎯 MVP

**Goal**: SOUL.md is loaded, parsed into `AgentSoul`, and its content is assembled into the LLM system prompt — including the identity preamble from IDENTITY.md.

**Independent Test**: Write a test that calls `parseSoul` on a SOUL.md with a known `## Tone` value and asserts the field is populated. Call `AssembleSystemPrompt` with a test `AgentIdentity` and assert the preamble ("You are…") appears at the start of the returned string.

- [x] T003 [P] [US1] Create `internal/memory/templates/SOUL.md` embedded template with all four sections (`## Who You Are`, `## Tone`, `## Hard Limits`, `## Capabilities`) filled with Haebee example text and inline HTML comments explaining each section's purpose and format
- [x] T004 [US1] Implement `AgentSoul` struct and `parseSoul(content string) AgentSoul` in `internal/memory/soul.go`: call `parseSections`, populate `WhoYouAre`, `Tone`, `HardLimits`, `Capabilities`, `RawContent`; implement `AssembleSystemPrompt(identity AgentIdentity) string` that prepends the identity preamble (`You are {Name} ({Role}). Your Agent ID is {AgentID}. Your local timezone is {Timezone}.`) followed by all non-empty sections joined with double newline
- [x] T005 [P] [US1] Unit tests in `internal/memory/soul_test.go`: valid SOUL.md parses all 4 section fields correctly; unknown `##` sections are stored in `RawContent` only and do not appear as typed fields; empty sections produce empty string fields; `AssembleSystemPrompt` starts with the identity preamble; `AssembleSystemPrompt` omits empty sections from output

**Checkpoint**: `go test ./internal/memory/...` passes. `AgentSoul` fields populated correctly from a test file.

---

## Phase 3: User Story 2 — Operator Configures Agent Procedures via AGENTS.md (Priority: P2)

**Goal**: AGENTS.md is loaded, parsed into `AgentProcedures`, and its assembled context block is ready for injection as the first message in LLM call message arrays.

**Independent Test**: Write a test that calls `parseAgentProcedures` with an AGENTS.md containing a known `## Every Session` checklist line and asserts the line is preserved verbatim in `EverySession`. Call `AssembleContextBlock` and assert the `# Agent Operating Instructions` header and non-empty sections appear; assert empty sections are omitted.

- [x] T006 [P] [US2] Create `internal/memory/templates/AGENTS.md` embedded template with all four sections (`## Every Session`, `## Task Workflows`, `## Memory Rules`, `## Escalation`) with commented examples; `## Every Session` MUST include a checklist item instructing the agent to greet and introduce itself with its configured name and capabilities on the user's first message
- [x] T007 [US2] Implement `AgentProcedures` struct and `parseAgentProcedures(content string) AgentProcedures` in `internal/memory/agents.go`: extract `EverySession`, `TaskWorkflows`, `MemoryRules`, `Escalation` from `parseSections` output; store `RawContent`; implement `AssembleContextBlock() string` that joins all non-empty sections under a `# Agent Operating Instructions` header, omitting empty ones
- [x] T008 [P] [US2] Unit tests in `internal/memory/agents_test.go`: all four sections parsed from a valid file; checklist lines (`- [ ]`, `- [x]`) preserved verbatim in `EverySession`; empty sections are empty strings; `AssembleContextBlock` includes only non-empty sections and always adds the header when any section is non-empty; empty file produces empty `ContextBlock`

**Checkpoint**: `go test ./internal/memory/...` passes. `AgentProcedures.ContextBlock` contains expected content from test file.

---

## Phase 4: User Story 3 — Operator Sets Agent Routing Identity via IDENTITY.md (Priority: P3)

**Goal**: IDENTITY.md is loaded, parsed into `AgentIdentity` with correct defaults for missing fields, and available for use throughout the service (including in `AgentSoul.AssembleSystemPrompt`).

**Independent Test**: Write a test that calls `parseIdentity` on an IDENTITY.md missing the `Timezone` field and asserts `Timezone` defaults to `"UTC"`. Write a test with duplicate `Name` keys and assert the last value wins.

- [x] T009 [P] [US3] Create `internal/memory/templates/IDENTITY.md` embedded template with `## Identity` section containing `Name`, `Agent ID`, `Role`, `Emoji`, `Timezone` fields with Haebee example values (`Name: Haebee`, `Agent ID: haebee-001`, `Role: home-butler`, `Emoji: 🏠`, `Timezone: Asia/Singapore`) and inline HTML comments explaining each field
- [x] T010 [US3] Implement `AgentIdentity` struct and `parseIdentity(content string) AgentIdentity` in `internal/memory/identity.go`: scan `## Identity` section lines for `- **Key**: Value` pattern; apply defaults: `Name="Haebee"`, `AgentID="haebee-001"`, `Role="home-butler"`, `Timezone="UTC"`; last-wins on duplicate keys
- [x] T011 [P] [US3] Unit tests in `internal/memory/identity_test.go`: all five fields parsed from a valid file; missing `Name` defaults to `"Haebee"`; missing `AgentID` defaults to `"haebee-001"`; missing `Role` defaults to `"home-butler"`; missing `Timezone` defaults to `"UTC"`; duplicate keys — last occurrence wins; empty/whitespace file returns struct with all defaults

**Checkpoint**: `go test ./internal/memory/...` passes. `AgentIdentity` fields and defaults verified.

---

## Phase 5: User Story 4 — Operator Uses Template Files as Starting Points (Priority: P4)

**Goal**: `WorkspaceConfig.Load()` ties all three parsers together with fallback/copy-to-disk logic, structured logging, and operator-facing workspace template files are written with correct content.

**Independent Test**: Write a `Load()` test with an empty temp directory (all files missing) — assert all three files are created on disk, all three `status` log fields are `"created_from_template"`, and the returned `WorkspaceConfig` has non-empty content in all three entities. Write a second test with one file empty — assert `status="fallback_to_default"` and the file is NOT overwritten.

- [ ] T012 [US4] Implement `WorkspaceConfig` struct and `Load(workspaceDir string, logger *slog.Logger) (WorkspaceConfig, error)` in `internal/memory/loader.go`: declare `//go:embed templates/SOUL.md`, `//go:embed templates/AGENTS.md`, `//go:embed templates/IDENTITY.md`; for each workspace file — (1) if missing: copy embedded template to disk, log structured WARN with `component="memory.Loader"`, `file`, `status="created_from_template"`, then parse; (2) if empty/whitespace: log WARN with `status="fallback_to_default"`, parse in-memory template without overwriting; (3) otherwise: parse from disk, log INFO with `status="loaded_from_disk"`; return populated `WorkspaceConfig`; return error only on unrecoverable IO failures
- [ ] T013 [P] [US4] Unit tests for `Load()` in `internal/memory/loader_test.go` using `t.TempDir()`: all three files present → all log `loaded_from_disk`; all three missing → files created on disk + all log `created_from_template`; SOUL.md empty → logs `fallback_to_default` and file is not overwritten; returned `WorkspaceConfig` has non-zero `Soul.WhoYouAre`, `Procedures.EverySession`, `Identity.Name` in all cases
- [ ] T014 [P] [US4] Write operator-facing `workspace/SOUL.md` (replaces empty placeholder): fill all four sections with Haebee example personality text, tone descriptor ("warm and helpful"), hard limits, and capabilities list; include inline HTML comments explaining each section
- [ ] T015 [P] [US4] Write operator-facing `workspace/AGENTS.md` (replaces empty placeholder): fill all four sections with practical examples; `## Every Session` MUST include `- [ ] Greet the user by name, introduce yourself as {Name}, describe your capabilities, and suggest at least one thing they can try`
- [ ] T016 [P] [US4] Write operator-facing `workspace/IDENTITY.md` (replaces empty placeholder): fill `## Identity` with `Name: Haebee`, `Agent ID: haebee-001`, `Role: home-butler`, `Emoji: 🏠`, `Timezone: Asia/Singapore`; include inline HTML comments on each field

**Checkpoint**: `go test -race ./internal/memory/...` passes. Fresh-deployment scenario verified in tests. Template files in `workspace/` contain meaningful operator-readable content.

---

## Phase 6: User Story 5 — End-to-End Verification via Messaging Channel (Priority: P5)

**Goal**: Replace `StubAgentLoop` with `OllamaAgentLoop` backed by a live Ollama instance. The agent uses workspace file content to construct LLM calls that produce greeting responses reflecting the configured identity, personality, and capabilities.

**Independent Test**: Start the butler with all three workspace files configured. Send any text message from an authorised user. Verify: (1) the Ollama health check succeeds at startup; (2) the reply includes the agent name from IDENTITY.md; (3) structured logs show `provider="ollama"`, `model`, and latency fields on the LLM call.

- [ ] T017 [US5] Implement `internal/providers/ollama.go`: `OllamaClient` struct with `baseURL`, `model`, `logger` fields; `NewOllamaClient(baseURL, model string, logger *slog.Logger) *OllamaClient`; `HealthCheck(ctx context.Context) error` that calls the Ollama API tags endpoint to verify the instance is reachable; `Chat(ctx context.Context, systemPrompt string, messages []api.Message) (string, error)` using `github.com/ollama/ollama/api`; log every `Chat` call with `component="providers.OllamaClient"`, `provider="ollama"`, `model`, input token estimate, latency per Article VIII
- [ ] T018 [P] [US5] Unit tests for `OllamaClient` in `internal/providers/ollama_test.go` using `httptest.NewServer`: `HealthCheck` returns nil when server returns 200; `HealthCheck` returns a descriptive error when server is unreachable; `Chat` returns the response text from a mocked Ollama response payload; `Chat` propagates context cancellation correctly
- [ ] T019 [US5] Implement `OllamaAgentLoop` in `internal/agent/loop.go` implementing `gateway.AgentLoop`: `NewOllamaAgentLoop(cfg memory.WorkspaceConfig, client *providers.OllamaClient, logger *slog.Logger) *OllamaAgentLoop`; `Dispatch(ctx, msg AuthenticatedMessage) (Response, error)` assembles system prompt via `cfg.Soul.AssembleSystemPrompt(cfg.Identity)`, builds messages array (prepend `cfg.Procedures.AssembleContextBlock()` as first `user`-role message if non-empty, then append user message text), calls `client.Chat`, returns `Response{Text: reply, SessionID: msg.SessionID}`; log per Article VIII with `component="agent.OllamaAgentLoop"`, `session_id`, `user_id`
- [ ] T020 [US5] Update `cmd/haebee/main.go`: (1) after config loading, resolve `workspaceDir` from runtime config or default to `"workspace"`; call `memory.Load(workspaceDir, logger)`, log structured ERROR and exit on failure; (2) read `OLLAMA_BASE_URL` env var (default `"http://localhost:11434"`) and model (default `"qwen3.5:4b"`); (3) create `providers.NewOllamaClient`; (4) call `client.HealthCheck`, log structured ERROR and exit with message `"Ollama not reachable at {url} — start Ollama or set OLLAMA_BASE_URL"` on failure; (5) construct `agent.NewOllamaAgentLoop(workspaceConfig, ollamaClient, logger)`; (6) replace `&gateway.StubAgentLoop{}` with the real loop

**Checkpoint**: `go build ./...` passes. Service starts against a live Ollama instance, logs show workspace files loaded and Ollama health check passed. Sending a Telegram message produces a reply that includes the agent's configured name.

---

## Phase 7: Polish & Cross-Cutting Concerns

- [ ] T021 [P] Run `go test -race ./...` from the repo root and fix any compilation errors, test failures, or data-race warnings introduced by this feature
- [ ] T022 [P] Audit all new structured log calls in `internal/memory/loader.go`, `internal/agent/loop.go`, and `internal/providers/ollama.go`; confirm each log line includes `slog.String("component", ...)` and `slog.String("session_id", ...)`/`slog.String("user_id", ...)` where applicable per Article VIII
- [ ] T023 [P] Fix stale `AnthropicAgentLoop` reference in `specs/004-workspace-agent-files/data-model.md` entity relationships diagram — replace with `OllamaAgentLoop`

---

## Dependencies & Execution Order

### Phase Dependencies

- **Foundational (Phase 1)**: No dependencies — start immediately
- **US1 (Phase 2)**: Depends on Phase 1 (needs `parseSections` from T002; embedded template T003 must exist before T004 `//go:embed` compiles)
- **US2 (Phase 3)**: Depends on Phase 1 (same `parseSections` utility); can start in parallel with US1
- **US3 (Phase 4)**: Depends on Phase 1; can start in parallel with US1 and US2
- **US4 (Phase 5)**: Depends on US1 (T004), US2 (T007), US3 (T010) — `Load()` calls all three parsers
- **US5 (Phase 6)**: Depends on US4 (T012 for `WorkspaceConfig`) and Phase 1 (T001 for Ollama module)
- **Polish (Phase 7)**: Depends on all user stories complete

### Within Each Phase

| Task | Depends on |
|------|-----------|
| T002 | T001 (module in go.mod before `go build` checks) |
| T003 | T001 |
| T004 | T002 (parseSections), T003 (embedded template) |
| T005 | T004 |
| T006 | T001 |
| T007 | T002 (parseSections), T006 (embedded template) |
| T008 | T007 |
| T009 | T001 |
| T010 | T002 (parseSections), T009 (embedded template) |
| T011 | T010 |
| T012 | T004, T007, T010 (all three parsers), T003, T006, T009 (all templates for go:embed) |
| T013 | T012 |
| T014, T015, T016 | T003, T006, T009 (reference template content) |
| T017 | T001 (Ollama module) |
| T018 | T017 |
| T019 | T012 (WorkspaceConfig), T017 (OllamaClient) |
| T020 | T012, T017, T019 |
| T021, T022, T023 | T020 (all feature code complete) |

### Parallel Opportunities

```bash
# Phase 1 — T001 then T002 starts immediately:
T002   # parseSections utility

# Phase 2 (US1) — after T002:
T003   # embedded SOUL.md template (must complete before T004)
T004 → T005  # sequential: implement then test

# Phase 2, 3, 4 can all start after Phase 1:
T003 & T006 & T009   # all three embedded templates (different files)
T004 & T007 & T010   # parsers (after respective templates; different files)
T005 & T008 & T011   # unit tests (after respective parsers; different files)

# Phase 5 (US4) — after T004 + T007 + T010:
T012          # Load() implementation
T013          # Load() tests (after T012)
T014 & T015 & T016   # operator workspace templates (different files)

# Phase 6 (US5) — T017 can start after T001:
T017 → T018   # Ollama client then tests
T019          # after T012 + T017
T020          # after T019

# Phase 7 — all parallel:
T021 & T022 & T023
```

---

## Implementation Strategy

### MVP (User Story 1 only)

1. Complete Phase 1 (T001–T002)
2. Complete Phase 2 / US1 (T003–T005)
3. **STOP AND VALIDATE**: `go test ./internal/memory/...` passes; `AgentSoul` parses correctly
4. Demo: SOUL.md sections parse into typed struct; system prompt assembly returns identity preamble + content

### Incremental Delivery

1. Phase 1 complete → all parser stories can begin
2. US1 → SOUL.md system prompt assembly verified → MVP
3. US2 → AGENTS.md context block assembly verified
4. US3 → IDENTITY.md fields + defaults verified
5. US4 → `Load()` ties all three together + operator templates written → fresh-deployment scenario works
6. US5 → real Ollama dispatch replaces stub → end-to-end Telegram greeting verified

### Parallel Team Strategy

After Phase 1:
- Developer A: US1 (T003→T004→T005)
- Developer B: US2 (T006→T007→T008) ← independent of US1 parser
- Developer C: US3 (T009→T010→T011) ← independent of US1/US2
- US4 (T012) only starts after Developer A, B, C converge
