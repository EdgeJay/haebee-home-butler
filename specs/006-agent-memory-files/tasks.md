# Tasks: Agent Memory Files

**Input**: Design documents from `/specs/006-agent-memory-files/`
**Prerequisites**: plan.md ✓, spec.md ✓, research.md ✓, data-model.md ✓, contracts/ ✓, quickstart.md ✓

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: Which user story this task belongs to (US1, US2, US3)
- Exact file paths are included in every task description

---

## Phase 1: Setup (Config Extension)

**Purpose**: Extend the existing `RuntimeConfig` with the new `memory_summary_threshold` field. Unblocks all user stories that depend on the configurable summary threshold.

- [ ] T001 Add `MemorySummaryThreshold int` field (YAML key `memory_summary_threshold`) to `RuntimeConfig` struct in `internal/config/loader.go`
- [ ] T002 [P] Add `memory_summary_threshold: 20` entry to `config/runtime.yml`
- [ ] T003 [P] Update `internal/config/loader_test.go` to assert `MemorySummaryThreshold` is parsed correctly from YAML (zero-value and explicit value cases)
- [ ] T004 Add validation for `MemorySummaryThreshold` in `internal/config/validator.go` — return an error if value is negative, following the same pattern as `MaxHistoryTurns`
- [ ] T005 [P] Update `internal/config/validator_test.go` to cover `MemorySummaryThreshold < 0` rejection and `MemorySummaryThreshold == 0` acceptance

---

## Phase 2: Foundational (UserMemoryStore)

**Purpose**: Implement the complete `UserMemoryStore` in `internal/memory/user_memory.go`. This is the single file I/O authority for all memory reads and writes, and it MUST be complete before any user story implementation can begin.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T006 Create `internal/memory/user_memory.go` — define `DurableFact` struct (`Date string`, `Content string`) and `SessionSummary` struct (`Time string`, `Bullets []string`) as documented in `specs/006-agent-memory-files/data-model.md`
- [ ] T007 Implement `UserMemoryStore` struct (fields: `workspaceDir string`, `summaryThreshold int`, `mutexes sync.Map`) and `NewUserMemoryStore(workspaceDir string, summaryThreshold int) *UserMemoryStore` constructor in `internal/memory/user_memory.go` — default `summaryThreshold` to 20 if the argument is < 1
- [ ] T008 Implement `SummaryThreshold() int` accessor, `MemoryFilePath(channelType, senderID string) string`, and `DailyLogFilePath(channelType, senderID, date string) string` on `*UserMemoryStore` in `internal/memory/user_memory.go` using path patterns `<workspaceDir>/memory/MEMORY_<channelType>_<senderID>.md` and `<workspaceDir>/memory/MEMORY_<channelType>_<senderID>_<date>.md`
- [ ] T009 Implement `ReadFacts(channelType, senderID string) string` on `*UserMemoryStore` in `internal/memory/user_memory.go` — return full file content; return empty string (no error) if file does not exist; log and return empty string on any other read error; safe for concurrent use without acquiring the per-user mutex
- [ ] T010 Implement `AppendFacts(channelType, senderID string, facts []DurableFact) error` on `*UserMemoryStore` in `internal/memory/user_memory.go` — call `os.MkdirAll` on the memory dir, open/create the file with `O_APPEND|O_WRONLY|O_CREATE`, write each non-empty `DurableFact` as `- [YYYY-MM-DD] <content>\n`; acquire the per-user mutex for the duration of open+write+close; if the file is new, write the header `# User Memory — <senderID> (<channelType>)\n\n` first
- [ ] T011 Implement `AppendDailySummary(channelType, senderID string, summary SessionSummary) error` on `*UserMemoryStore` in `internal/memory/user_memory.go` — open/create the dated log file, write `# Memory Log — YYYY-MM-DD\n\n` header if the file is new, append `## Session HH:MM\n` followed by bullet lines; acquire per-user mutex; skip if `summary.Bullets` is empty
- [ ] T012 [P] Create `internal/memory/user_memory_test.go` — unit tests covering: `NewUserMemoryStore` threshold defaulting, `MemoryFilePath`/`DailyLogFilePath` path format, `ReadFacts` absent file returns empty string, `ReadFacts` present file returns content, `AppendFacts` creates directory and appends correctly formatted bullets, `AppendDailySummary` creates dated log with header and session section

**Checkpoint**: `UserMemoryStore` is fully implemented and tested. User story implementation can now begin.

---

## Phase 3: User Story 1 — Durable Facts Persisted Across Sessions (Priority: P1) 🎯 MVP

**Goal**: After each exchange the agent extracts Durable Facts via a background LLM call and appends them to the user's permanent memory file. On every subsequent session the agent reads this file and injects it into the system prompt so it can recall the user's preferences.

**Independent Test**: Open two separate sessions for the same user on the same channel. In session 1 state your preferred name and favourite supermarket. End the session. In session 2 verify the agent greets you by your preferred name and references the correct supermarket without being prompted again.

- [ ] T013 [US1] Create `internal/agent/memory_extractor.go` — define `MemoryExtractor` struct (fields: `client ollamaChatClient`, `memStore *memory.UserMemoryStore`, `historyStore *memory.ChatHistoryStore`, `logger *slog.Logger`, `summaryWrittenSessions sync.Map`) and `NewMemoryExtractor` constructor
- [ ] T014 [US1] Implement `ExtractAndPersist` Steps 1–2 in `internal/agent/memory_extractor.go` — call the LLM with the durable-fact extraction system prompt from `specs/006-agent-memory-files/contracts/memory-extractor.md`, parse the bullet-list response into `[]memory.DurableFact` (date = today's ISO date, content = trimmed bullet text), call `memStore.AppendFacts` if facts are non-empty; log all actions per Article VIII (`component="agent.MemoryExtractor"`, `session_id`, `user_id`, `action`, `fact_count`)
- [ ] T015 [US1] Add `memStore *memory.UserMemoryStore` and `memExtractor *MemoryExtractor` fields to `OllamaAgentLoop` struct in `internal/agent/loop.go`; update `NewOllamaAgentLoop` signature to accept `*memory.UserMemoryStore` and construct a `MemoryExtractor` from it
- [ ] T016 [US1] In `Dispatch` in `internal/agent/loop.go`: call `memStore.ReadFacts(msg.ChannelType, msg.SenderID)` and, if non-empty, append `"## User Memory\n\n" + facts` to the assembled system prompt before the `Chat` call; after `historyStore.Append` succeeds, fire `go e.memExtractor.ExtractAndPersist(ctx, msg.ChannelType, msg.SenderID, sessionID, userMsg, reply)`
- [ ] T017 [US1] Update `cmd/haebee/main.go` — construct `memory.NewUserMemoryStore(workspaceDir, cfg.MemorySummaryThreshold)` and pass it to `NewOllamaAgentLoop`; derive `workspaceDir` from the same config source used by other workspace file loaders
- [ ] T018 [P] [US1] Update `internal/agent/loop_test.go` — add a stub `*memory.UserMemoryStore` (returning empty string from `ReadFacts`) to all `TestDispatch_*` fixtures so tests compile with the updated `NewOllamaAgentLoop` signature
- [ ] T019 [P] [US1] Write unit tests in `internal/agent/memory_extractor_test.go` using stub `ollamaChatClient` and stub `UserMemoryStore`: `TestExtractAndPersist_NoFactsReturned` (LLM returns empty → `AppendFacts` not called), `TestExtractAndPersist_FactsWritten` (LLM returns bullet list → facts parsed and written), `TestExtractAndPersist_LLMError_NoWrite` (LLM returns error → neither `AppendFacts` nor `AppendDailySummary` called)

**Checkpoint**: User Story 1 is fully functional. The agent persists Durable Facts and greets returning users by name.

---

## Phase 4: User Story 2 — No Repeated Questions Within a Session (Priority: P2)

**Goal**: The agent never re-asks for information the user confirmed earlier in the same session, and it references prior-session memory naturally in at most one sentence rather than reciting the full file verbatim.

**Independent Test**: In a single session state your preferred wake-up time then continue with an unrelated task. Verify the agent never asks for your wake-up time again during that session. In a follow-up session verify the agent mentions the wake-up time naturally rather than asking.

- [ ] T020 [US2] Extend the system prompt memory section in `Dispatch` in `internal/agent/loop.go` — append a concise instruction paragraph immediately after the `## User Memory` content: tell the LLM (a) never to re-ask for information already confirmed this session (visible in chat history), and (b) to reference prior-session facts from the memory section naturally in at most one sentence per response, not by reading the file verbatim; satisfies FR-007 and FR-008

**Checkpoint**: User Story 2 is complete. In-session deduplication and natural memory reference behaviour are active.

---

## Phase 5: User Story 3 — Daily Conversation Summary Prevents Context Bloat (Priority: P3)

**Goal**: When a session's turn count exceeds `memory_summary_threshold`, a background LLM call produces a concise session summary that is appended to a dated daily log file. The permanent memory file accumulates only Durable Fact bullets — never raw conversation transcript.

**Independent Test**: Conduct a long session with multiple task exchanges (more than `memory_summary_threshold` turns). After the session verify a correctly named dated log file exists in `workspace/memory/` with a concise summary. Verify the permanent memory file contains only short Durable Fact bullets.

- [ ] T021 [US3] Implement `ExtractAndPersist` Steps 3–5 in `internal/agent/memory_extractor.go` — after Step 2, call `historyStore.Get(sessionID)` and compare `len(turns)` to `memStore.SummaryThreshold()`; if exceeded and the session has not yet had a summary written (check `summaryWrittenSessions sync.Map`), call the LLM with the session summary prompt from `specs/006-agent-memory-files/contracts/memory-extractor.md`, parse bullets into `memory.SessionSummary` with `Time` set to the current local `HH:MM`, call `memStore.AppendDailySummary` if bullets are non-empty, and mark the session as summary-written in `summaryWrittenSessions`; log `action="daily_summary_written"` on success and `action="write_failed"` on error per Article VIII
- [ ] T022 [P] [US3] Write unit tests in `internal/agent/memory_extractor_test.go`: `TestExtractAndPersist_ThresholdExceeded_SummaryWritten` (turn count > threshold → summary extraction and `AppendDailySummary` called), `TestExtractAndPersist_ThresholdNotExceeded_NoSummary` (turn count ≤ threshold → `AppendDailySummary` not called), `TestExtractAndPersist_WriteError_DoesNotPanic` (`AppendFacts` returns error → no panic, error is logged)

**Checkpoint**: All three user stories are independently functional. Permanent memory files accumulate only Durable Facts; daily logs capture session summaries.

---

## Final Phase: Polish & Cross-Cutting Concerns

**Purpose**: Verify correctness, observability compliance, and integration across all stories.

- [ ] T023 Run `go test ./...` from the repository root and confirm all existing and new tests pass with no compilation errors
- [ ] T024 [P] Audit every log call in `internal/agent/memory_extractor.go` against the Article VIII logging requirements in `specs/006-agent-memory-files/contracts/memory-extractor.md` — confirm `component="agent.MemoryExtractor"`, `session_id`, `user_id`, `action`, and `fact_count` fields are present at the correct log levels (DEBUG/INFO/ERROR)
- [ ] T025 [P] Walk through all six integration scenarios in `specs/006-agent-memory-files/quickstart.md` against the implemented code and confirm the described file-system state and log output match the implementation

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately; T001 must complete before T004
- **Foundational (Phase 2)**: Depends on Setup completion — BLOCKS all user stories; T006 → T007 → T008, T009, T010, T011 can proceed; T012 [P] can run alongside T006–T011
- **User Story Phases (3–5)**: All depend on Foundational (Phase 2) completion
  - US1 (Phase 3) must complete before US2 (Phase 4) and US3 (Phase 5), because both depend on the loop.go and memory_extractor.go scaffolding established in US1
  - US2 (Phase 4) and US3 (Phase 5) can proceed in parallel once US1 is done
- **Polish (Final Phase)**: Depends on all user story phases being complete

### Within Each User Story

- T013 → T014 (MemoryExtractor struct before method body)
- T015 → T016 (loop.go struct field before Dispatch changes)
- T016 and T017 can proceed in parallel once T015 is done
- T018 [P] and T019 [P] can proceed in parallel once T015 is done

### Parallel Opportunities

- T002, T003, T005 in Phase 1 can run in parallel after T001 is done
- T012 in Phase 2 can run in parallel with T006–T011 as the API stabilises
- T018 and T019 in Phase 3 can run in parallel once T015 is done
- T022 in Phase 5 can run in parallel with T021
- T024 and T025 in Final Phase can run in parallel with T023

---

## Parallel Example: User Story 1

```bash
# Once T015 is complete, these can run in parallel:
Task T016: "Inject ReadFacts into system prompt and fire goroutine in internal/agent/loop.go"
Task T017: "Construct UserMemoryStore in cmd/haebee/main.go"
Task T018: "Update loop_test.go stubs for new NewOllamaAgentLoop signature"
Task T019: "Write MemoryExtractor unit tests in internal/agent/memory_extractor_test.go"
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup (config extension)
2. Complete Phase 2: Foundational (UserMemoryStore)
3. Complete Phase 3: User Story 1 (fact extraction + persistence + system prompt injection)
4. **STOP and VALIDATE**: Run quickstart.md Scenarios 1–3 and confirm correct behaviour
5. Deploy/demo if ready — the core memory experience is live

### Incremental Delivery

1. Setup + Foundational → config and store ready
2. User Story 1 → test independently → deploy (MVP — facts remembered across sessions)
3. User Story 2 → test independently → deploy (in-session deduplication and natural references)
4. User Story 3 → test independently → deploy (daily summary logs, no transcript bloat)
5. Each story adds value without breaking previous stories

---

## Notes

- `[P]` tasks touch different files and have no blocking dependencies on in-progress tasks in the same phase
- `[Story]` labels map each task to its user story for traceability
- Write failures must never surface to users (FR-010) — always log errors from `AppendFacts`/`AppendDailySummary` and swallow them
- The `summaryWrittenSessions sync.Map` in `MemoryExtractor` prevents repeated daily-log writes once the threshold is exceeded for a session
- `workspaceDir` must come from the same runtime config source used by the existing workspace file loaders (soul, agents, identity) — not hardcoded
