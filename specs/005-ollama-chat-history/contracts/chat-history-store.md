# Contract: ChatHistoryStore

**Package:** `internal/memory`  
**File:** `internal/memory/history.go`  
**Stability:** Internal — consumed by `internal/agent` only

## Purpose

`ChatHistoryStore` maintains an ordered per-session conversation history that is prepended to each outbound Ollama request, giving the model context for multi-turn dialogue.

---

## Type: ChatTurn

```go
type ChatTurn struct {
    Role    string // "user" | "assistant"
    Content string
}
```

Invariants:
- `Role` is always `"user"` or `"assistant"`.
- `Content` is always non-empty.

---

## Constructor

```go
func NewChatHistoryStore(maxTurns int) *ChatHistoryStore
```

- `maxTurns < 1` → silently defaults to `50`.
- Returns a non-nil, empty store ready for concurrent use.

---

## Methods

### Get

```go
func (s *ChatHistoryStore) Get(sessionID string) []ChatTurn
```

- Returns a **copy** of the turns for `sessionID`, ordered oldest-first.
- Returns `nil` (not an empty slice) if no history exists for that session.
- Callers MUST NOT mutate the returned slice.
- Safe for concurrent use.

### Append

```go
func (s *ChatHistoryStore) Append(sessionID, userMsg, assistantReply string)
```

- Appends a `{Role: "user", Content: userMsg}` turn, then a `{Role: "assistant", Content: assistantReply}` turn.
- If `assistantReply` is empty after trimming whitespace, only the user turn is appended.
- After appending, if `len(history) > maxTurns`, the **oldest** turns are dropped until `len(history) == maxTurns`.
- Truncation always preserves a whole number of exchanges where possible (drops from the front).
- Safe for concurrent use.

### Clear

```go
func (s *ChatHistoryStore) Clear(sessionID string)
```

- Removes all history entries for `sessionID`.
- No-op if `sessionID` has no history.
- Safe for concurrent use.

---

## Usage Contract (agent loop)

The agent loop **MUST** follow this sequence on every `Dispatch` call:

```
1. history := store.Get(msg.SessionID)          // before Chat call
2. messages := toOllamaMessages(history)        // convert ChatTurn → ollamaapi.Message
3. messages = append(messages, userTurn)        // append new user message last
4. reply, err := client.Chat(ctx, sys, messages)
5. if err == nil:
       store.Append(msg.SessionID, msg.Text, reply)  // record exchange
```

The agent loop **MUST NOT** call `Append` when `Chat` returns an error (partial/failed exchanges must not pollute history).

---

## Error Handling

`ChatHistoryStore` methods do not return errors. All failure modes are either:
- Prevented by constructor invariants (`maxTurns` defaulting), or
- Handled silently (empty reply skipped on `Append`).

Callers are not expected to handle errors from this type.
