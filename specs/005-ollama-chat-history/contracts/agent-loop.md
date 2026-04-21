# Contract: OllamaAgentLoop (Updated)

**Package:** `internal/agent`  
**File:** `internal/agent/loop.go`  
**Stability:** Internal — consumed by `cmd/haebee/main.go` and gateway router

## Change Summary

`OllamaAgentLoop` gains a `*memory.ChatHistoryStore` field and its constructor signature changes accordingly. The public `gateway.AgentLoop` interface is **unchanged** — callers outside the agent package see no API change.

---

## Constructor (changed)

**Before:**
```go
func NewOllamaAgentLoop(
    cfg    memory.WorkspaceConfig,
    client *providers.OllamaClient,
    logger *slog.Logger,
) *OllamaAgentLoop
```

**After:**
```go
func NewOllamaAgentLoop(
    cfg          memory.WorkspaceConfig,
    client       *providers.OllamaClient,
    historyStore *memory.ChatHistoryStore,
    logger       *slog.Logger,
) *OllamaAgentLoop
```

- `historyStore` must not be nil; passing nil is a programming error and will panic on first `Dispatch` call.

---

## Interface (unchanged)

```go
// gateway.AgentLoop — no change
type AgentLoop interface {
    Dispatch(ctx context.Context, msg AuthenticatedMessage) (Response, error)
}
```

All existing callers of `Dispatch` continue to work without modification.

---

## Dispatch Behaviour (updated)

1. Retrieve session history: `store.Get(msg.SessionID)` → `[]memory.ChatTurn`
2. Convert history to `[]ollamaapi.Message` (role + content mapping, one-to-one)
3. Append current user message as final turn
4. Call `client.Chat(ctx, systemPrompt, messages)` with the full assembled slice
5. On success: `store.Append(msg.SessionID, msg.Text, reply)`
6. On error: history is **not** updated; error propagates to caller unchanged

---

## Logging additions

New log field added to the existing `"agent dispatch"` log line:

```
slog.Int("history_turns", len(history))
```

Logged at `DEBUG` level to avoid verbosity in production.
