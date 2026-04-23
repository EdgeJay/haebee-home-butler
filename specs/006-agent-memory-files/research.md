# Research: Agent Memory Files

**Branch**: `006-agent-memory-files` | **Phase**: 0 | **Date**: 2026-04-23

## Decision Log

### 1. Shell scripts vs Go for memory file I/O

**Decision:** Implement all memory file operations in Go using the standard library (`os`, `bufio`, `path/filepath`, `sync`). No shell scripts.

**Rationale:** Constitution Article I explicitly restricts shell scripts to "Docker entrypoints and CI bootstrapping only — not for business logic." Reading, creating, and appending to memory files is business logic. The user's reference to "shell scripts" in the feature description was colloquial shorthand for "file operations."

**Alternatives considered:**
- Shell scripts invoked via `os/exec` — Rejected. Violates Article I. Adds process-launch overhead and makes testing harder.
- External file-management service — Rejected. Speculation. Article IV prohibits adding infrastructure speculatively.

---

### 2. How the LLM decides what constitutes a Durable Fact

**Decision:** After each successful exchange, fire a background goroutine that makes a second, lightweight LLM call with a focused extraction prompt: "Given this user–assistant exchange, list any new durable facts about the user as concise bullet points. Only include genuinely new personal information (name, preferences, habits). Return bullet points only, or nothing if nothing new was learned." The bullet points are appended to the permanent memory file.

**Rationale:** The LLM is best placed to decide semantic relevance — hardcoded parsing rules would produce false positives (e.g., flagging any message mentioning a name). A second call is accurate. Running it in a goroutine means the user's reply is never delayed (FR-010). The extraction call is cheap (short context, short output).

**Alternatives considered:**
- Parse structured tags in the agent's reply (e.g., `[MEMORY: ...]`) — Rejected. Fragile; breaks if the LLM forgets the tag convention or reformats its reply.
- Full tool-call infrastructure — Rejected for v1. Requires extending `OllamaClient.Chat` to handle tool-call response types, which is a separate feature. Over-engineered for this scope.
- Single pass (LLM writes facts in its visible reply) — Rejected. Pollutes the user-visible response with housekeeping output.

---

### 3. Memory injection into system prompt

**Decision:** Inject the permanent memory file content as a `## User Memory` section appended to the assembled system prompt inside `Dispatch`, immediately after the existing soul + procedures assembly. The content is read synchronously before the Chat call.

**Rationale:** The system prompt is assembled fresh on every `Dispatch` call. Appending user memory here requires no structural change to context assembly — just one additional file read. If the file is absent, the section is omitted silently (FR-004).

**Alternatives considered:**
- Add memory content to the chat messages array as a `system` turn — Rejected. Ollama uses a single system prompt field; adding a second system message would be non-standard.
- Load memory at session start and cache — Rejected. Sessions in this codebase are implicit (session ID changes each time, keyed by epoch). There is no explicit session-start event to hook into.

---

### 4. Daily log trigger: session end vs turn threshold

**Decision:** Trigger the daily log summary when the session's conversation turn count first exceeds a configurable `memory_summary_threshold` (new `RuntimeConfig` field, default 20 turns). Session-end triggered summarisation is deferred to a future feature because there is currently no explicit session-end event in the gateway.

**Rationale:** The `ChatHistoryStore` tracks per-session turns. After each `historyStore.Append`, the caller can check `len(historyStore.Get(sessionID))` against the threshold. The check is O(1) after the Get. No new event infrastructure is needed.

**Alternatives considered:**
- Daily cron job that summarises all sessions — Rejected. Requires a scheduler and knowledge of which sessions are "done." No scheduler infrastructure exists yet.
- Summarise on process shutdown — Rejected. Shutdown hooks are not part of the current architecture and could silently lose summaries on hard kills.

---

### 5. Permanent memory file format

**Decision:** Plain Markdown bullet list. Each Durable Fact is one bullet point prefixed with the ISO date it was learned:
```
- [2026-04-23] Preferred name: Alex
- [2026-04-23] Favourite supermarket: FairPrice Xtra at Jurong Point
```
When a new fact potentially contradicts an older one, both are retained. The LLM uses recency (date prefix) to determine which is current.

**Rationale:** Append-only semantics are safe from concurrent-write corruption (even without file locking, a failed append doesn't corrupt existing facts). Contradiction detection is delegated to the LLM, which can reason about dates. The format is human-readable and inspectable by the operator.

**Alternatives considered:**
- JSON or YAML for structured storage — Rejected. The file is loaded as raw text into the LLM context. Markdown bullet points are natural language; JSON requires the LLM to parse schema rather than reading naturally.
- Replace contradicting facts in-place — Rejected. Requires detecting which existing fact conflicts (semantic matching), which is LLM-level reasoning, not string matching. Append-only is simpler and safer.

---

### 6. Daily log file format

**Decision:** Each daily log is a Markdown file with a header and one timestamped session-summary section per session that occurred on that day:
```markdown
# Memory Log — 2026-04-23

## Session 14:35
- Discussed grocery list update; user added oat milk and removed cereal.
- User confirmed preferred supermarket remains FairPrice Xtra.
```
If a second session occurs on the same day, a new `## Session HH:MM` section is appended.

**Rationale:** Append-only with section headers makes it easy for a human operator to inspect. The LLM extraction prompt for daily logs asks for a 3–5 bullet summary of the session, keeping files compact.

**Alternatives considered:**
- Single flat file accumulating all sessions — Not a daily log; risks unbounded growth.
- One file per session — Creates too many files; harder to browse.

---

### 7. File path and directory handling

**Decision:**
- Permanent memory: `<workspaceDir>/memory/MEMORY_<channelType>_<senderID>.md`
- Daily log: `<workspaceDir>/memory/MEMORY_<channelType>_<senderID>_<YYYY-MM-DD>.md`
- The `memory/` subdirectory is created with `os.MkdirAll` on first write. An absent directory is not an error on read (returns empty string).
- `channelType` is taken from `msg.ChannelType` (e.g., `"telegram"`); `senderID` from `msg.SenderID`.

**Rationale:** Matches the filename patterns specified in the spec and AGENTS.md. `MkdirAll` is idempotent and safe to call on every write. Using `channelType` from the existing message struct means no new identity plumbing is needed.

**Alternatives considered:**
- Hash-based filenames — Rejected. Human-unreadable; harder for operators to inspect.
- Flat directory (no `memory/` subdir) — Rejected. Mixing memory files with SOUL.md, AGENTS.md, etc. in the same workspace directory makes the workspace harder to manage.

---

### 8. Concurrency and file safety (v1)

**Decision:** For v1, file writes are protected by a per-user `sync.Mutex` keyed by `"<channelType>_<senderID>"` inside `UserMemoryStore`. The store holds a `sync.Map` of mutexes. Reads are unprotected (file reads are atomic at OS level for append-only files of the sizes expected here).

**Rationale:** Concurrent writes from two sessions of the same user are out of scope per spec Assumptions. However, the background goroutine for fact extraction and the main dispatch goroutine could theoretically race if two messages from the same user arrive in close succession. A per-user mutex prevents corruption without the overhead of file-level locking (which would require platform-specific syscalls).

**Alternatives considered:**
- `sync/atomic` + retry loop — Over-engineered for this use case.
- No locking (rely on spec's out-of-scope assumption) — Rejected. The background goroutines are real concurrency within the process, regardless of the out-of-scope assumption about external concurrent sessions.

---

### 9. New runtime config field

**Decision:** Add `memory_summary_threshold: 20` to `config/runtime.yml` and a corresponding `MemorySummaryThreshold int` field to `RuntimeConfig`. Zero value → default 20 (applied in `UserMemoryStore` constructor). Negative value → validation error (same pattern as `MaxHistoryTurns`).

**Rationale:** The threshold is an operator-level setting (spec Assumptions). Consistent with the `MaxHistoryTurns` pattern already established in feature 005.

**Alternatives considered:**
- Hardcoded constant — Rejected. Article III prohibits behaviour-affecting settings that exist only in source code.
