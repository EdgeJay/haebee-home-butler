# Data Model: Agent Memory Files

**Branch**: `006-agent-memory-files` | **Phase**: 1 | **Date**: 2026-04-23

## Entities

### DurableFact (in-memory representation)

A single piece of user information extracted from a conversation exchange, ready to be appended to a permanent memory file.

| Field      | Type   | Constraints                          | Notes                                    |
|------------|--------|--------------------------------------|------------------------------------------|
| Date       | string | ISO date `YYYY-MM-DD`; never empty   | The date the fact was extracted          |
| Content    | string | Non-empty; trimmed whitespace        | The fact text (e.g., "Preferred name: Alex") |

**Package:** `internal/memory`  
**Storage:** Written as a Markdown bullet: `- [YYYY-MM-DD] <content>`

---

### SessionSummary (in-memory representation)

A concise multi-bullet summary of a single session's key exchanges, ready to be appended to a daily memory log file.

| Field      | Type   | Constraints                          | Notes                                        |
|------------|--------|--------------------------------------|----------------------------------------------|
| Time       | string | HH:MM (local time of first message)  | Becomes the `## Session HH:MM` heading       |
| Bullets    | []string | 1–5 non-empty bullet strings       | Summary of what occurred in the session      |

**Package:** `internal/memory`  
**Storage:** Written as a Markdown section appended to `MEMORY_<platform>_<senderID>_<YYYY-MM-DD>.md`

---

### UserMemoryStore

In-memory registry tracking per-user write mutexes and the workspace memory directory path. Owns all file I/O for permanent memory files and daily logs.

| Field       | Type              | Constraints                 | Notes                                                    |
|-------------|-------------------|-----------------------------|----------------------------------------------------------|
| workspaceDir| string            | Non-empty; set at startup   | Absolute path to workspace root (e.g., `workspace`)     |
| summaryThreshold | int          | ≥ 1; default 20             | Turn count above which daily summary is triggered        |
| mutexes     | sync.Map          | —                           | Per-user `sync.Mutex` keyed by `<channelType>_<senderID>` |

**Package:** `internal/memory`  
**Lifecycle:** Created once at process start alongside `ChatHistoryStore`; lives for the duration of the process.

---

## Public API (`internal/memory` package additions)

```
NewUserMemoryStore(workspaceDir string, summaryThreshold int) *UserMemoryStore
    Constructs an empty store. If summaryThreshold < 1, defaults to 20.

(*UserMemoryStore).ReadFacts(channelType, senderID string) string
    Returns the raw content of the permanent memory file for this user,
    or an empty string if the file does not exist.
    Safe for concurrent use.

(*UserMemoryStore).AppendFacts(channelType, senderID string, facts []DurableFact) error
    Appends Durable Fact bullets to the permanent memory file, creating the file
    and the memory/ directory if needed. Safe for concurrent use (per-user mutex).
    Returns an error only for logging — callers MUST NOT surface write errors to users.

(*UserMemoryStore).AppendDailySummary(channelType, senderID string, summary SessionSummary) error
    Appends a Session summary section to the dated daily log file, creating it if needed.
    Safe for concurrent use (per-user mutex).
    Returns an error only for logging — callers MUST NOT surface write errors to users.

(*UserMemoryStore).MemoryFilePath(channelType, senderID string) string
    Returns the absolute path to the permanent memory file for this user.

(*UserMemoryStore).DailyLogFilePath(channelType, senderID, date string) string
    Returns the absolute path to the dated daily log file (date format: YYYY-MM-DD).
```

---

## Config Extension

### RuntimeConfig (`internal/config/loader.go`)

New field added to the existing `RuntimeConfig` struct:

| Field                  | YAML key                   | Type | Default | Description                                         |
|------------------------|----------------------------|------|---------|-----------------------------------------------------|
| MemorySummaryThreshold | `memory_summary_threshold` | int  | 20      | Session turn count that triggers a daily log write. |

Zero value (absent from YAML) is treated as "use default (20)" inside `NewUserMemoryStore`. Negative values produce a validation error in `ValidateRuntimeConfig`.

---

## File Formats

### Permanent Memory File (`MEMORY_<channelType>_<senderID>.md`)

```markdown
# User Memory — <senderID> (<channelType>)

- [2026-04-23] Preferred name: Alex
- [2026-04-23] Favourite supermarket: FairPrice Xtra at Jurong Point
- [2026-04-24] Usual wake-up time: 07:00
```

- One bullet per Durable Fact, prefixed with ISO date.
- New facts are appended; old facts are never deleted programmatically.
- The LLM reads this file as part of the system prompt context and determines which facts supersede others using the date prefix.

### Daily Memory Log (`MEMORY_<channelType>_<senderID>_<YYYY-MM-DD>.md`)

```markdown
# Memory Log — 2026-04-23

## Session 14:35
- Discussed grocery list update; user added oat milk and removed cereal.
- User confirmed preferred supermarket remains FairPrice Xtra.

## Session 19:10
- User asked for tomorrow's weather; no new personal facts learned.
```

- One `## Session HH:MM` section per session that occurred on the day.
- New sessions are appended; existing sessions are not modified.
- 1–5 bullet points per session summary (conciseness enforced by extraction prompt).

---

## Relationships to Existing Entities

```
config.RuntimeConfig           internal/config/loader.go
  └── MemorySummaryThreshold ──► passed to NewUserMemoryStore

gateway.AuthenticatedMessage   internal/gateway/types.go
  ├── ChannelType string ───────► used as <channelType> in filenames
  └── SenderID string ──────────► used as <senderID> in filenames

agent.OllamaAgentLoop          internal/agent/loop.go
  ├── holds *memory.UserMemoryStore
  ├── calls ReadFacts(channelType, senderID) before Chat → injects into system prompt
  └── after successful Chat: fires goroutine → extracts facts → AppendFacts/AppendDailySummary

memory.UserMemoryStore         internal/memory/user_memory.go  [NEW]
  └── manages MEMORY_*.md files in <workspaceDir>/memory/
```

---

## State Transitions

```
[Session starts — new sessionID]
    │
    ▼
[ReadFacts(channelType, senderID) → file absent: empty string]
    │  OR
    │  file present: Durable Facts bullet list
    ▼
[Facts injected into system prompt; Dispatch proceeds]
    │
    ▼
[LLM replies; historyStore.Append called]
    │
    ▼
[Background goroutine: extraction LLM call → []DurableFact]
    │  zero facts: no write
    │  ≥1 fact: AppendFacts → MEMORY_<platform>_<senderID>.md updated
    ▼
[After Append: check len(history) > summaryThreshold]
    │  below threshold: no daily log
    │  exceeds threshold: background goroutine → AppendDailySummary → MEMORY_..._YYYY-MM-DD.md updated
    ▼
[Process restart / session ends / session ID changes with next user message]
```

---

## Validation Rules

- `DurableFact.Date` must be a non-empty ISO date string (`YYYY-MM-DD`); enforced at construction.
- `DurableFact.Content` must be non-empty after whitespace trimming; empty facts are discarded.
- `SessionSummary.Bullets` must contain at least one non-empty bullet; empty summaries are discarded.
- `summaryThreshold` must be ≥ 1; enforced in `NewUserMemoryStore` with a default fallback of 20.
- `ValidateRuntimeConfig` returns an error if `MemorySummaryThreshold < 0`.
