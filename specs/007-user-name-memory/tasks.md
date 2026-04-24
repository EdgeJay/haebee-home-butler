# Tasks: Agent User Name Memory

**Input**: Design documents from `/specs/007-user-name-memory/`
**Prerequisites**: plan.md ✅, spec.md ✅, research.md ✅, data-model.md ✅, quickstart.md ✅

**Organization**: Tasks are grouped by user story. Two user stories:
- **US1 (P1)**: Recognised Returning User — butler addresses user by stored name
- **US2 (P2)**: First-Time Name Collection — butler asks for name, saves it, uses it

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel with other [P] tasks in the same phase (different files, no shared dependency)
- **[Story]**: User story this task delivers

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: No new packages or project files are required. All changes extend existing files in `internal/memory` and `internal/agent`. This phase is a no-op — proceed directly to Phase 2.

*(No tasks — skip to Phase 2)*

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Add preferred-name read/write support to `UserMemoryStore`. Both user stories depend on this — nothing in Phase 3 or 4 can start until T001 is complete.

**⚠️ CRITICAL**: US1 and US2 both depend on the memory-layer methods created here.

- [ ] T001 Add pure function `upsertPreferredName(existing, senderID, channelType, name string) string` plus methods `ReadPreferredName(channelType, senderID string) string` and `WritePreferredName(channelType, senderID, name string) error` to `internal/memory/user_memory.go`. `upsertPreferredName` inserts or replaces a `## Preferred Name` section immediately after the `# User Memory` header line. `ReadPreferredName` calls `ReadFacts` then `parseSections` and returns the trimmed `## Preferred Name` body (empty string if absent). `WritePreferredName` trims the name, returns nil without writing for empty names or names over 100 chars, reads the current file, calls `upsertPreferredName`, writes back under the per-user mutex, and creates the memory directory if needed.

- [ ] T002 Add unit tests for `upsertPreferredName`, `ReadPreferredName`, and `WritePreferredName` in `internal/memory/user_memory_test.go`. Cover: new file (no header yet), existing file without `## Preferred Name` section, existing file with `## Preferred Name` section (update/upsert), empty name rejected, name over 100 chars rejected, file with existing facts preserved after upsert.

**Checkpoint**: `go test ./internal/memory/...` passes. `ReadPreferredName` and `WritePreferredName` are ready to use.

---

## Phase 3: User Story 1 — Recognised Returning User (Priority: P1) 🎯 MVP

**Goal**: When a user has a stored preferred name in their memory file, every response in every session addresses them by that name. No name-request prompt appears.

**Independent Test**: Set a `## Preferred Name` section in `workspace/memory/MEMORY_telegram_<id>.md`, send a message to the butler, and verify the reply uses the name without asking for it.

- [ ] T003 [US1] Extend `OllamaAgentLoop.Dispatch` in `internal/agent/loop.go`: after the existing `ReadFacts` block, call `o.memStore.ReadPreferredName(string(msg.ChannelType), msg.SenderID)` and conditionally prepend a `## User Identity` block to `systemPrompt`. When a name is found, the block reads: `"## User Identity\n\nThe user's preferred name is <name>. Address them as <name> throughout this conversation.\n\n"`. When no name is found (empty string), the block reads: `"## User Identity\n\nYou do not yet know this user's preferred name. Ask them what they would like to be called at a natural, early point in the conversation. Do not ask more than once per session.\n\n"`. Insert the `## User Identity` block after the soul+procedures prompt and before the `## User Memory` facts block. Add a `slog.Debug` log line recording whether a name was found.

- [ ] T004 [P] [US1] Add unit tests for the name-present and name-absent dispatch paths in `internal/agent/loop_test.go`. For name-present: stub `ReadPreferredName` to return a non-empty name, verify the system prompt passed to the Ollama client contains `"Address them as"` and the name. For name-absent: stub `ReadPreferredName` to return empty string, verify the system prompt contains the ask-for-name instruction. Use the existing `ollamaChatClient` test double pattern from the file.

**Checkpoint**: `go test ./internal/agent/...` passes. Users with a stored name are addressed by it; users without a name receive the ask-for-name instruction in the agent's context.

---

## Phase 4: User Story 2 — First-Time Name Collection (Priority: P2)

**Goal**: When the user provides their name in response to the agent's request, the name is detected, persisted to the memory file, and used from the next message onward (and in all future sessions).

**Independent Test**: Remove or blank the `## Preferred Name` section from the memory file, send a message, reply with a name when asked, wait ~2 seconds, then verify the `## Preferred Name` section is written to the memory file. Start a new session and confirm the agent addresses you by name from the first response.

- [ ] T005 [P] [US2] Add pure helper function `extractNameFromFacts(facts []DurableFact) string` in `internal/agent/memory_extractor.go`. The function iterates extracted fact strings and returns the first name it finds using case-insensitive prefix matching on these patterns: `"preferred name is "`, `"name is "`, `"called "`, `"goes by "`, `"wants to be called "`, `"likes to be called "`. Strip the matched prefix and trim the remainder; discard if empty or over 100 characters; return the first valid match or empty string if none found.

- [ ] T006 [US2] Extend `MemoryExtractor.ExtractAndPersist` in `internal/agent/memory_extractor.go` to call name persistence after Step 2 (facts written). After `AppendFacts` succeeds (or when facts were extracted but none are new), call `extractNameFromFacts(facts)`. If a non-empty name is returned AND `e.memStore.ReadPreferredName(channelType, senderID)` is currently empty, call `e.memStore.WritePreferredName(channelType, senderID, name)` and log an Info event `"preferred name saved"` with `user_id` and `name` fields. On write error, log and continue (do not abort the rest of extraction).

- [ ] T007 [P] [US2] Add unit tests for `extractNameFromFacts` patterns and the name-save pipeline in `internal/agent/memory_extractor_test.go`. Cover: each recognised prefix pattern returns the name; unrecognised fact returns empty string; name over 100 chars is discarded; name already stored does not trigger a second write; write error is logged and does not panic. Use a stub `UserMemoryStore` or table-driven approach consistent with existing tests.

**Checkpoint**: `go test ./internal/agent/...` passes. After an exchange where the user gives their name, `WritePreferredName` is called and the `## Preferred Name` section appears in the memory file.

---

## Phase 5: Polish & Cross-Cutting Concerns

**Purpose**: Full suite validation and end-to-end smoke test.

- [ ] T008 Run `go test ./...` from the repository root. Fix any test failures introduced by this feature before marking complete.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Phase 2 (Foundational)**: No dependencies — start immediately
  - T001 → T002 (tests after implementation)
- **Phase 3 (US1)**: Depends on T001 completing
  - T003 → T004 (tests after implementation); T004 [P] with T005
- **Phase 4 (US2)**: Depends on T001 completing; T005 and T006 can start in parallel with T003/T004
  - T005 [P] with T003 and T004 (different file: memory_extractor.go)
  - T006 → T007 (tests after implementation); T007 [P] with T004 (different files)
- **Phase 5 (Polish)**: Depends on T002, T004, T006, T007 all complete

### User Story Dependencies

- **US1 (P1)**: Depends on T001 (ReadPreferredName). Independent of US2.
- **US2 (P2)**: Depends on T001 (WritePreferredName). Can be worked in parallel with US1 (different files).

### Parallel Opportunities

After T001 completes, these groups can run concurrently:

```
Group A (US1):       T003 → T004
Group B (US2):       T005 → T006 → T007
Group C (memory):    T002
```

T004 (loop_test.go) and T007 (memory_extractor_test.go) can run in parallel with each other.
T002 (user_memory_test.go) can run in parallel with T003 and T005.

---

## Implementation Strategy

### MVP (User Story 1 Only)

1. Complete T001 — memory layer methods
2. Complete T002 — memory layer tests
3. Complete T003 — loop.go dispatch changes
4. Complete T004 — loop tests
5. **STOP and VALIDATE**: set a name in the memory file, send a message, confirm the butler uses it
6. Ship US1 — users with known names are always addressed correctly

### Incremental Delivery

1. T001 + T002 → Memory layer ready
2. T003 + T004 → US1 functional (name recognition + ask instruction both live)
3. T005 + T006 + T007 → US2 functional (name saved after exchange)
4. T008 → Full suite green

---

## Notes

- No new packages, no new Go module dependencies, no Docker changes
- The `## User Identity` block is only injected when `o.memStore != nil` (same guard as existing `## User Memory` injection)
- `extractNameFromFacts` is a pure function — test it exhaustively with table-driven tests
- `WritePreferredName` uses `os.WriteFile` (atomic overwrite) under the existing per-user mutex — no partial-write risk
- Commit after each task or logical group; `go test ./...` must stay green throughout
