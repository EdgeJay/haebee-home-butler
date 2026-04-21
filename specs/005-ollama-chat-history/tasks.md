# Tasks: Ollama Chat History

**Input**: Design documents from `/specs/005-ollama-chat-history/`  
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, contracts/ ✅, quickstart.md ✅

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)

---

## Phase 1: Setup (Config Foundation)

**Purpose**: Extend the runtime configuration to expose the `max_history_turns` knob. Required before the foundational type can be wired up.

- [x] T001 Add `MaxHistoryTurns int \`yaml:"max_history_turns"\`` field to `RuntimeConfig` struct in `internal/config/loader.go`
- [x] T002 [P] Add `max_history_turns: 50` entry with descriptive comment to `config/runtime.yml`

**Checkpoint**: `go build ./...` passes; `LoadRuntimeConfig` decodes the new field without error.

---

## Phase 2: Foundational (Blocking Prerequisite)

**Purpose**: Implement the `ChatHistoryStore` — the core data structure all three user stories depend on.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T003 Create `internal/memory/history.go` defining `ChatTurn` struct (`Role`, `Content` string fields) and `ChatHistoryStore` with `NewChatHistoryStore(maxTurns int)`, `Get(sessionID string) []ChatTurn`, `Append(sessionID, userMsg, assistantReply string)`, and `Clear(sessionID string)` methods — apply sliding-window truncation in `Append` (drop oldest when `len > maxTurns`); default `maxTurns` to 50 when < 1; `Get` must return a defensive copy

**Checkpoint**: `go build ./internal/memory/...` passes.

---

## Phase 3: User Story 1 — Contextual Replies Using Conversation History (Priority: P1) 🎯 MVP

**Goal**: Every outbound Ollama request includes the full conversation history from the current session, enabling multi-turn contextual replies.

**Independent Test**: Send two related messages in a single session; verify the second response from Ollama refers to or builds upon context from the first message.

- [ ] T004 [P] [US1] Write unit tests `TestGet_EmptyStore`, `TestAppend_SingleExchange`, `TestAppend_MultipleExchanges`, `TestAppend_TruncatesAtMaxTurns`, `TestAppend_EmptyAssistantReply`, `TestNewChatHistoryStore_DefaultMaxTurns` in `internal/memory/history_test.go`
- [ ] T005 [US1] Add `historyStore *memory.ChatHistoryStore` field to `OllamaAgentLoop` struct and update `NewOllamaAgentLoop` to accept `historyStore *memory.ChatHistoryStore` as third parameter (before `logger`) in `internal/agent/loop.go`
- [ ] T006 [US1] Update `Dispatch` in `internal/agent/loop.go` to: (1) call `o.historyStore.Get(msg.SessionID)` before Chat; (2) build `[]ollamaapi.Message` from history turns followed by current user turn; (3) call `o.client.Chat` with the assembled slice; (4) call `o.historyStore.Append(msg.SessionID, msg.Text, reply)` only on success; add `slog.Int("history_turns", len(history))` to the existing DEBUG log line
- [ ] T007 [US1] Construct `memory.NewChatHistoryStore(cfg.MaxHistoryTurns)` after loading `RuntimeConfig` and pass it as the third argument to `NewOllamaAgentLoop` in `cmd/haebee/main.go`
- [ ] T008 [US1] Write agent loop unit tests in `internal/agent/loop_test.go` using a stub `OllamaClient` (in-package test double that records received `messages` slices): `TestDispatch_FirstMessage_NoHistory` (first call receives slice of length 1), `TestDispatch_SecondMessage_IncludesHistory` (second call receives slice of length 3: 2 history turns + 1 new user turn), `TestDispatch_OllamaError_HistoryUnchanged` (store not updated when Chat returns error)

**Checkpoint**: `go test ./internal/memory/... ./internal/agent/... ./cmd/haebee/... -race` passes. A real two-message conversation with a running Ollama instance shows the second reply referencing the first message's content.

---

## Phase 4: User Story 2 — Session Isolation (Priority: P2)

**Goal**: Each user session maintains an independent history; concurrent sessions cannot share or contaminate each other's history.

**Independent Test**: Initiate two separate session IDs simultaneously; verify history accumulated under one session ID does not appear in requests using the other session ID.

- [ ] T009 [P] [US2] Add unit tests `TestSessionIsolation_IndependentHistories` (two different session IDs accumulate separate histories without overlap) and `TestConcurrentAppend` (multiple goroutines calling `Append` on different session IDs simultaneously produces no race condition — run with `-race`) in `internal/memory/history_test.go`
- [ ] T010 [US2] Add `TestDispatch_SessionIsolation` integration test to `internal/agent/loop_test.go`: dispatch two messages using different `SessionID` values; assert that each stub-client call receives only the history belonging to its own session ID

**Checkpoint**: `go test ./internal/memory/... ./internal/agent/... -race` passes. No data races reported.

---

## Phase 5: User Story 3 — History Reset on New Session (Priority: P3)

**Goal**: A new session always starts with an empty history — no residual turns from any previous session appear in the first Ollama request.

**Independent Test**: Call `Clear` on a session then `Get`; verify nil is returned. Dispatch a message with a never-seen session ID; verify the stub client receives a messages slice of exactly length 1 (no history).

- [ ] T011 [P] [US3] Add unit tests `TestClear_RemovesHistory` (after `Append` + `Clear`, `Get` returns nil), `TestClear_NoOpOnUnknownSession` (calling `Clear` on an unknown session ID does not panic or error), and `TestGet_NewSessionID_ReturnsNil` (calling `Get` on a session ID that has never had `Append` called returns nil) in `internal/memory/history_test.go`
- [ ] T012 [US3] Add `TestDispatch_NewSessionID_StartsEmpty` integration test to `internal/agent/loop_test.go`: dispatch a single message using a session ID that has never been used; assert the stub client receives a messages slice of length exactly 1 (the user turn only, no history prepended)

**Checkpoint**: `go test ./internal/memory/... ./internal/agent/... -race` passes. All three user stories independently verified.

---

## Phase 6: Polish & Cross-Cutting Concerns

**Purpose**: Config validation, test coverage completeness, and final end-to-end verification.

- [ ] T013 [P] Add validation for `max_history_turns` to `ValidateRuntimeConfig` in `internal/config/validator.go`: if `cfg.MaxHistoryTurns < 0`, return a descriptive error; zero value is allowed (treated as "use default" in `NewChatHistoryStore`)
- [ ] T014 [P] Add unit test `TestValidateRuntimeConfig_NegativeMaxHistoryTurns` to `internal/config/validator_test.go` asserting that a negative `MaxHistoryTurns` value returns an error from `ValidateRuntimeConfig`
- [ ] T015 Run `go test ./... -race` from repository root and confirm all tests pass with no race conditions or failures

**Checkpoint**: Full test suite green with `-race`. Feature complete.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 1 (Setup)**: No dependencies — start immediately
- **Phase 2 (Foundational)**: Depends on Phase 1 (uses `MaxHistoryTurns` from config) — BLOCKS all user stories
- **Phase 3 (US1)**: Depends on Phase 2 — provides core dispatch behaviour
- **Phase 4 (US2)**: Depends on Phase 2 — tests built on top of the same `ChatHistoryStore`; can run in parallel with Phase 3 if desired
- **Phase 5 (US3)**: Depends on Phase 2 — can run in parallel with Phases 3 and 4
- **Phase 6 (Polish)**: Depends on Phases 3, 4, 5

### User Story Dependencies

- **US1 (P1)**: Depends only on Foundational (Phase 2) — no dependency on US2 or US3
- **US2 (P2)**: Depends only on Foundational (Phase 2) — no dependency on US1 or US3; shares `ChatHistoryStore` but tests different behaviour
- **US3 (P3)**: Depends only on Foundational (Phase 2) — no dependency on US1 or US2

### Within Each Phase

- T005 must complete before T006 (`OllamaAgentLoop` struct change before `Dispatch` update)
- T006 must complete before T007 (constructor signature change must land before wiring in main)
- T008 must complete after T006 (tests verify the updated `Dispatch` behaviour)
- All `[P]`-marked tasks within a phase can proceed in parallel

---

## Parallel Execution Examples

### Phase 3: User Story 1

```
Parallel group A (can start immediately after T003):
  T004 — Unit tests for ChatHistoryStore (different file from implementation)
  T005 — OllamaAgentLoop struct update (internal/agent/loop.go)

Sequential chain (must follow A):
  T006 — Update Dispatch (depends on T005)
  T007 — Wire in main.go (depends on T006)
  T008 — Agent loop tests (depends on T006)
```

### Phases 4 & 5 (after Phase 2 completes)

```
Can all start simultaneously (different test functions in different files):
  T009 — Session isolation unit tests (internal/memory/history_test.go)
  T010 — Session isolation dispatch test (internal/agent/loop_test.go)
  T011 — Clear + new session unit tests (internal/memory/history_test.go)
  T012 — New session dispatch test (internal/agent/loop_test.go)
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (T001, T002)
2. Complete Phase 2: Foundational (T003) — **CRITICAL BLOCKER**
3. Complete Phase 3: US1 (T004–T008)
4. **STOP and VALIDATE**: Two-message conversation against real Ollama shows contextual reply
5. Feature is usable at this point

### Incremental Delivery

1. Setup + Foundational → `ChatHistoryStore` available
2. US1 → Multi-turn conversations work → **Ship as MVP**
3. US2 → Concurrent session safety verified → Confidence in correctness
4. US3 → Session reset behaviour verified → Full spec coverage
5. Polish → Validation and final test pass

---

## Notes

- `[P]` tasks operate on different files or distinct test functions — no merge conflicts
- `ChatHistoryStore` is decoupled from `ollamaapi.Message` by design (research decision #2) — conversion happens only in `internal/agent/loop.go`
- The stub `OllamaClient` in loop tests should be defined as an unexported in-package interface implementation — no mock framework, per Article VII
- Session ID format (`<channelType>-<senderID>-<epoch>`) guarantees US3 correctness by construction: different epochs → different keys → empty history
- `Clear` is implemented and tested but not called in the hot path (no session-end event exists yet in the gateway) — it is there for future use and completeness
- Run all tests with `-race` flag — concurrent correctness is a first-class requirement for US2
