# Quickstart: Agent Memory Files

**Branch**: `006-agent-memory-files` | **Phase**: 1 | **Date**: 2026-04-23

## Integration Scenarios

### Scenario 1 — First-Time User (No Memory File)

**Setup**: Fresh workspace with no `memory/` subdirectory. User sends their first message.

**Flow**:
1. `Dispatch` is called with `msg.ChannelType = "telegram"`, `msg.SenderID = "12345678"`.
2. `userMemoryStore.ReadFacts("telegram", "12345678")` returns `""` (file absent).
3. System prompt is assembled without a `## User Memory` section.
4. LLM replies normally.
5. Background goroutine: extraction LLM call returns `""` (no facts in a first greeting).
6. `AppendFacts` is not called. No files created.

**Verification**: `workspace/memory/` directory does not exist. No errors logged.

---

### Scenario 2 — User States Their Name (Fact Written)

**Setup**: User sends "By the way, you can call me Alex."

**Flow**:
1. `Dispatch` assembles system prompt (no memory yet → no `## User Memory` section).
2. LLM replies: "Of course, Alex! How can I help you today?"
3. `historyStore.Append(sessionID, "By the way, you can call me Alex.", "Of course, Alex! ...")`
4. Background goroutine: extraction prompt sent with the exchange.
5. LLM extraction returns: `- Preferred name: Alex`
6. `AppendFacts("telegram", "12345678", [{Date: "2026-04-23", Content: "Preferred name: Alex"}])` called.
7. `workspace/memory/` created (if needed). `MEMORY_telegram_12345678.md` created with:
   ```
   # User Memory — 12345678 (telegram)
   
   - [2026-04-23] Preferred name: Alex
   ```

**Verification**: File exists with correct bullet. User reply was not delayed.

---

### Scenario 3 — Returning User (Memory Loaded)

**Setup**: `MEMORY_telegram_12345678.md` exists with "Preferred name: Alex".

**Flow**:
1. New session starts (new epoch → new `sessionID`).
2. `Dispatch` is called.
3. `ReadFacts("telegram", "12345678")` returns the file content.
4. System prompt includes:
   ```
   ## User Memory
   
   # User Memory — 12345678 (telegram)
   
   - [2026-04-23] Preferred name: Alex
   ```
5. LLM sees "Preferred name: Alex" in context.
6. LLM greets: "Welcome back, Alex! What can I help you with today?"

**Verification**: LLM greets user by their stored name without being told again.

---

### Scenario 4 — Daily Summary Triggered (Turn Threshold Exceeded)

**Setup**: `memory_summary_threshold: 4` in `config/runtime.yml`. Session has accumulated 4 turns.

**Flow**:
1. User sends 3rd message. After `historyStore.Append`, turn count = 4.
2. Background goroutine: `len(historyStore.Get(sessionID)) = 4 > 4`? No (not yet exceeded).
3. User sends 4th message. After `historyStore.Append`, turn count = 6 (user + assistant × 3 messages = 6).
   Wait — let's use turns directly. `summaryThreshold = 4`. After 2 exchanges: 4 turns. `4 > 4` is false.
   After 3rd message exchange: 6 turns. `6 > 4` is true.
4. Background goroutine: summary extraction LLM call sent with full conversation history.
5. LLM returns: `- User updated grocery list (added oat milk).\n- User asked about bus schedules.`
6. `AppendDailySummary("telegram", "12345678", {Time: "14:35", Bullets: [...]})` called.
7. `MEMORY_telegram_12345678_2026-04-23.md` created:
   ```markdown
   # Memory Log — 2026-04-23
   
   ## Session 14:35
   - User updated grocery list (added oat milk).
   - User asked about bus schedules.
   ```

**Verification**: Daily log file exists with correct date and session time. Future threshold checks for this session still pass (`> threshold`) — the summary can be written multiple times if the session grows further, but each write appends a new section.

**Note**: To avoid writing the daily summary on every turn once the threshold is exceeded, the implementation should track whether a summary has already been written for the current session (e.g., a boolean flag or the last-written turn count).

---

### Scenario 5 — Write Failure (Disk Full)

**Setup**: Disk is full. `AppendFacts` returns an OS error.

**Flow**:
1. User sends a message stating their wake-up time.
2. LLM replies normally. User receives reply immediately.
3. Background goroutine: extraction returns a Durable Fact.
4. `AppendFacts` called → returns `"write /workspace/memory/...: no space left on device"`.
5. Error is logged at ERROR level with `component="agent.MemoryExtractor"`, `action="write_failed"`.
6. `ExtractAndPersist` returns without panicking.

**Verification**: User's reply was delivered successfully. Error appears in logs. No panic. No fact was persisted (user will need to repeat on next session).

---

### Scenario 6 — User Corrects a Previous Fact

**Setup**: Memory file already contains `- [2026-04-22] Favourite supermarket: Cold Storage`.

**Flow**:
1. User says: "Actually, I switched to FairPrice Xtra now."
2. LLM acknowledges the change.
3. Extraction returns: `- Favourite supermarket: FairPrice Xtra at Jurong Point`
4. `AppendFacts` appends `- [2026-04-23] Favourite supermarket: FairPrice Xtra at Jurong Point`.
5. Memory file now contains both facts:
   ```
   - [2026-04-22] Favourite supermarket: Cold Storage
   - [2026-04-23] Favourite supermarket: FairPrice Xtra at Jurong Point
   ```
6. In future sessions, the LLM sees both entries and uses the newer one (2026-04-23) as current.

**Verification**: Both facts are present. Old fact is not deleted. LLM in next session correctly uses FairPrice Xtra.
