# Contract: MemoryExtractor

**Package:** `internal/agent`  
**File:** `internal/agent/memory_extractor.go`  
**Stability:** Internal — used exclusively by `OllamaAgentLoop.Dispatch`

## Purpose

`MemoryExtractor` makes a lightweight secondary LLM call after each successful exchange to determine what Durable Facts (if any) should be persisted, and what daily summary content (if any) should be written.  It runs in a background goroutine so the user's reply is never delayed.

---

## Constructor

```go
func NewMemoryExtractor(
    client      ollamaChatClient,
    memStore    *memory.UserMemoryStore,
    historyStore *memory.ChatHistoryStore,
    logger      *slog.Logger,
) *MemoryExtractor
```

- `client`: the same `ollamaChatClient` interface used by `OllamaAgentLoop` — allows test doubles.
- `memStore`: the `UserMemoryStore` to write extracted facts and summaries into.
- `historyStore`: used to check current turn count against the summary threshold.
- `logger`: structured logger; all operations logged with `component="agent.MemoryExtractor"`.

---

## Primary Method

### ExtractAndPersist

```go
func (e *MemoryExtractor) ExtractAndPersist(
    ctx         context.Context,
    channelType string,
    senderID    string,
    sessionID   string,
    userMsg     string,
    agentReply  string,
)
```

- **Step 1 — Fact extraction**: Calls the LLM with a focused system prompt asking it to list any new Durable Facts from `(userMsg, agentReply)`. Parses the response into `[]memory.DurableFact`. If no facts returned (empty response), skips AppendFacts.
- **Step 2 — Write facts**: If facts were extracted, calls `memStore.AppendFacts(channelType, senderID, facts)`. Logs any error; does not propagate it.
- **Step 3 — Summary threshold check**: Calls `historyStore.Get(sessionID)` to get the current turn count. If `len(turns) > memStore.SummaryThreshold()`, proceeds to Step 4; otherwise returns.
- **Step 4 — Summary extraction**: Calls the LLM with a focused system prompt asking it to summarise the session in 1–5 bullet points. Parses the response into `memory.SessionSummary`. If summary is empty, skips AppendDailySummary.
- **Step 5 — Write daily log**: Calls `memStore.AppendDailySummary(channelType, senderID, summary)`. Logs any error; does not propagate it.

**Caller contract**: This method is called exclusively via `go e.ExtractAndPersist(...)` from `OllamaAgentLoop.Dispatch`. It must never panic. All errors are logged and swallowed.

---

## Extraction System Prompts (fixed, not operator-configurable)

### Durable Fact Extraction Prompt

```
You are a memory recorder. Given the following user–assistant exchange, extract any new,
durable facts about the user (e.g., preferred name, preferences, habits, schedule).
Return ONLY a Markdown bullet list of concise facts (one fact per bullet).
If no new facts were learned, return an empty response.
Do not include conversational filler, greetings, or task results.
```

### Session Summary Prompt

```
You are a session summariser. Given the following conversation history, write a concise
Markdown bullet list (1 to 5 bullets) summarising the key facts or decisions from this
session. Focus on what is useful to remember for future sessions.
Return ONLY bullet points. Do not include headings or explanations.
```

---

## Logging Requirements (Article VIII)

Every invocation of `ExtractAndPersist` must log:
- At DEBUG level on entry: `component`, `session_id`, `user_id` (senderID), `action="extract_and_persist"`
- At DEBUG level if no facts extracted: `action="no_facts_extracted"`
- At INFO level on successful fact write: `action="facts_written"`, `fact_count=N`
- At INFO level on successful daily log write: `action="daily_summary_written"`
- At ERROR level on any LLM error during extraction: `action="extraction_failed"`, `error=...`
- At ERROR level on any file write error: `action="write_failed"`, `error=...`

---

## Test Requirements

- **TestExtractAndPersist_NoFactsReturned**: LLM returns empty string → `AppendFacts` is not called.
- **TestExtractAndPersist_FactsWritten**: LLM returns bullet list → facts are parsed and written.
- **TestExtractAndPersist_LLMError_NoWrite**: LLM returns error → neither `AppendFacts` nor `AppendDailySummary` is called.
- **TestExtractAndPersist_ThresholdExceeded_SummaryWritten**: turn count > threshold → summary extraction and write occur.
- **TestExtractAndPersist_ThresholdNotExceeded_NoSummary**: turn count ≤ threshold → `AppendDailySummary` is not called.
- **TestExtractAndPersist_WriteError_DoesNotPanic**: `AppendFacts` returns error → no panic, error is logged.
