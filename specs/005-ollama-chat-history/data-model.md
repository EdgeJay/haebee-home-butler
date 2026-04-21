# Data Model: Ollama Chat History

**Branch**: `005-ollama-chat-history` | **Phase**: 1 | **Date**: 2026-04-21

## Entities

### ChatTurn

Represents a single message in a conversation — either a user message or an assistant reply.

| Field   | Type   | Constraints                              | Notes                              |
|---------|--------|------------------------------------------|------------------------------------|
| Role    | string | One of `"user"` or `"assistant"`; never empty | Matches Ollama chat API role vocabulary |
| Content | string | Non-empty; trimmed of leading/trailing whitespace at append time | The message text |

**Package:** `internal/memory`  
**Relationships:** Owned by `ChatHistoryStore`; ordered within a session by append sequence.

---

### ChatHistoryStore

In-memory store mapping session IDs to their ordered conversation history. Owns and manages the lifecycle of `[]ChatTurn` per session.

| Field      | Type                   | Constraints                     | Notes                                                       |
|------------|------------------------|---------------------------------|-------------------------------------------------------------|
| histories  | `map[string][]ChatTurn`| Keyed by `SessionID`; never nil | Populated lazily on first `Append` for a session            |
| maxTurns   | int                    | ≥ 1; default `50`               | Maximum number of turns retained per session (sliding window)|
| mu         | `sync.RWMutex`         | —                               | Guards all map operations; readers acquire RLock, writers Lock|

**Package:** `internal/memory`  
**Lifecycle:** Created once at process start; lives for the duration of the process.

---

## Public API (internal/memory package)

```
NewChatHistoryStore(maxTurns int) *ChatHistoryStore
    Constructs an empty store. If maxTurns < 1, defaults to 50.

(*ChatHistoryStore).Get(sessionID string) []ChatTurn
    Returns a copy of the history for sessionID, or nil if no history exists.
    Safe for concurrent use.

(*ChatHistoryStore).Append(sessionID, userMsg, assistantReply string)
    Appends the user turn then the assistant turn to the session history.
    Truncates the oldest turns if len(history) > maxTurns after appending.
    Safe for concurrent use.

(*ChatHistoryStore).Clear(sessionID string)
    Removes all history for sessionID. No-op if sessionID has no history.
    Safe for concurrent use.
```

---

## Config Extension

### RuntimeConfig (internal/config/loader.go)

New field added to the existing `RuntimeConfig` struct:

| Field          | YAML key           | Type | Default | Description                                          |
|----------------|--------------------|------|---------|------------------------------------------------------|
| MaxHistoryTurns| `max_history_turns`| int  | 50      | Max turns retained per session in ChatHistoryStore.  |

Zero value (absent from YAML) is treated as "use default (50)" inside `NewChatHistoryStore`.

---

## Relationships to Existing Entities

```
gateway.SessionStore         internal/gateway/session.go
  └── produces Session.ID ──► used as key in ChatHistoryStore

gateway.AuthenticatedMessage internal/gateway/types.go
  └── SessionID string ──────► passed to ChatHistoryStore.Get / Append

agent.OllamaAgentLoop        internal/agent/loop.go
  ├── holds *memory.ChatHistoryStore
  ├── calls Get(msg.SessionID) before Chat()
  └── calls Append(msg.SessionID, ...) after successful Chat()

memory.ChatHistoryStore      internal/memory/history.go  [NEW]
  └── []ChatTurn converted to []ollamaapi.Message in OllamaAgentLoop.Dispatch
```

---

## State Transitions

```
[Session created]
    │
    ▼
[ChatHistoryStore: no entry for sessionID]
    │  first user message
    ▼
[Append → history = [{user, msg1}, {assistant, reply1}]]
    │  subsequent messages
    ▼
[Append → history grows; oldest turns pruned when len > maxTurns]
    │  session ends / process restart
    ▼
[Clear(sessionID) called on session end  — OR —  map entry lost on restart]
```

---

## Validation Rules

- `ChatTurn.Role` must be `"user"` or `"assistant"`. Any other value is a programming error and should be caught by tests.
- `ChatTurn.Content` must be non-empty when appended (empty assistant replies are discarded).
- `maxTurns` must be ≥ 1; enforced in `NewChatHistoryStore` with a default fallback.
- `Get` returns a defensive copy — callers may not mutate the returned slice without a subsequent `Append`.
