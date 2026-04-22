# Implementation Plan: Ollama Chat History

**Branch**: `005-ollama-chat-history` | **Date**: 2026-04-21 | **Spec**: [spec.md](spec.md)  
**Input**: Feature specification from `/specs/005-ollama-chat-history/spec.md`

## Summary

The butler service must maintain a per-session, in-memory conversation history and include it in every outbound Ollama request, enabling multi-turn contextual dialogue. A new `ChatHistoryStore` in `internal/memory` records user and assistant turns keyed by session ID; `OllamaAgentLoop.Dispatch` retrieves the history before each call and appends the exchange on success. Maximum turns per session is configurable via `config/runtime.yml`.

## Technical Context

**Language/Version**: Go 1.26  
**Primary Dependencies**: `github.com/ollama/ollama/api` (existing); Go stdlib `sync`, `strings` (existing)  
**Storage**: In-memory (`sync.RWMutex` + `map[string][]ChatTurn`); no new infrastructure  
**Testing**: `go test` (Go standard library only — Article VII)  
**Target Platform**: `linux/amd64`, `linux/arm64`, `darwin/arm64` (Article II)  
**Project Type**: Backend service (single Go binary)  
**Performance Goals**: Sub-millisecond history lookup; no I/O in the hot path  
**Constraints**: Memory bounded by `maxTurns × sessions`; concurrent session safety required  
**Scale/Scope**: 1–10 concurrent home-lab users; history bounded to ≤50 turns per session by default

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Article | Requirement | Status | Notes |
|---------|-------------|--------|-------|
| I — Primary Language | Go only | ✅ PASS | All new code is Go; no new languages introduced |
| II — Portability | No platform-specific code; no hardcoded paths | ✅ PASS | In-memory store; no OS calls; no paths |
| III — Config via Files | Behaviour-affecting settings in config files | ✅ PASS | `max_history_turns` added to `config/runtime.yml` and `RuntimeConfig` struct |
| IV — Docker-First | No new infrastructure services | ✅ PASS | In-memory only; no new Docker services required |
| V — Security | No secrets; no external data in system prompt | ✅ PASS | History is internal turn data; no PII logging; user content goes only to Ollama (already trusted) |
| VI — Modularity | New code in correct package; dependency direction respected | ✅ PASS | `ChatHistoryStore` in `internal/memory`; agent imports memory (existing edge); no new cross-package edges |
| VII — Testing | Unit + integration tests; `go test ./...` must pass | ✅ PASS | Unit tests for `ChatHistoryStore`; agent loop integration test verifying history forwarding |
| VIII — Observability | Log history turn count per dispatch | ✅ PASS | `history_turns` int field added to DEBUG log in `OllamaAgentLoop.Dispatch` |

**Post-design re-check**: No constitution violations introduced by Phase 1 design. No Complexity Tracking entries required.

## Project Structure

### Documentation (this feature)

```text
specs/005-ollama-chat-history/
├── plan.md              ← this file
├── research.md          ← Phase 0 output
├── data-model.md        ← Phase 1 output
├── quickstart.md        ← Phase 1 output
├── contracts/
│   ├── chat-history-store.md   ← Phase 1 output
│   └── agent-loop.md           ← Phase 1 output
└── tasks.md             ← Phase 2 output (/speckit.tasks — NOT created here)
```

### Source Code Changes

```text
internal/memory/
├── history.go           ← NEW: ChatTurn, ChatHistoryStore, NewChatHistoryStore
└── history_test.go      ← NEW: unit tests for ChatHistoryStore

internal/agent/
├── loop.go              ← MODIFIED: OllamaAgentLoop gains historyStore; Dispatch updated
└── loop_test.go         ← NEW (or modified if exists): integration test for history forwarding

internal/config/
└── loader.go            ← MODIFIED: MaxHistoryTurns int field added to RuntimeConfig

config/
└── runtime.yml          ← MODIFIED: max_history_turns: 50 added with comment

cmd/haebee/
└── main.go              ← MODIFIED: construct ChatHistoryStore; pass to NewOllamaAgentLoop
```

**Structure Decision**: Single-project layout retained. No new packages. Changes distributed across existing packages following the established dependency direction (`cmd` → `agent` → `memory`).

## Implementation Details

### 1. internal/memory/history.go (NEW)

```go
package memory

import "sync"

type ChatTurn struct {
    Role    string  // "user" | "assistant"
    Content string
}

type ChatHistoryStore struct {
    mu        sync.RWMutex
    histories map[string][]ChatTurn
    maxTurns  int
}

func NewChatHistoryStore(maxTurns int) *ChatHistoryStore
    // maxTurns < 1 → default 50
    // returns non-nil empty store

func (s *ChatHistoryStore) Get(sessionID string) []ChatTurn
    // returns defensive copy; nil if no history

func (s *ChatHistoryStore) Append(sessionID, userMsg, assistantReply string)
    // appends user turn, then assistant turn
    // skips assistant turn if assistantReply is blank after trimming
    // truncates oldest turns if len > maxTurns

func (s *ChatHistoryStore) Clear(sessionID string)
    // removes session entry; no-op if absent
```

### 2. internal/agent/loop.go (MODIFIED)

`OllamaAgentLoop` struct adds:
```go
historyStore *memory.ChatHistoryStore
```

`NewOllamaAgentLoop` signature updated (new parameter after `client`, before `logger`):
```go
func NewOllamaAgentLoop(
    cfg          memory.WorkspaceConfig,
    client       *providers.OllamaClient,
    historyStore *memory.ChatHistoryStore,
    logger       *slog.Logger,
) *OllamaAgentLoop
```

`Dispatch` updated — core change:
```go
// 1. retrieve history
history := o.historyStore.Get(msg.SessionID)

// 2. build messages slice: history turns + current user message
messages := make([]ollamaapi.Message, 0, len(history)+1)
for _, t := range history {
    messages = append(messages, ollamaapi.Message{Role: t.Role, Content: t.Content})
}
messages = append(messages, ollamaapi.Message{Role: "user", Content: msg.Text})

// 3. existing Chat call (unchanged)
reply, err := o.client.Chat(ctx, systemPrompt, messages)

// 4. record exchange only on success
if err == nil {
    o.historyStore.Append(msg.SessionID, msg.Text, reply)
}
```

New DEBUG log field added: `slog.Int("history_turns", len(history))`

### 3. internal/config/loader.go (MODIFIED)

Add to `RuntimeConfig`:
```go
MaxHistoryTurns int `yaml:"max_history_turns"`
```

### 4. config/runtime.yml (MODIFIED)

Add after `workspace_dir`:
```yaml
# Maximum number of message turns (user + assistant) retained per session for
# Ollama context. Oldest turns are dropped when this limit is exceeded.
# Defaults to 50 if absent (25 full exchanges).
max_history_turns: 50
```

### 5. cmd/haebee/main.go (MODIFIED)

After loading `RuntimeConfig`, before constructing `OllamaAgentLoop`:
```go
historyStore := memory.NewChatHistoryStore(cfg.MaxHistoryTurns)
```

Pass `historyStore` to `NewOllamaAgentLoop`.

---

## Testing Plan

### Unit: internal/memory/history_test.go

| Test | Verifies |
|------|----------|
| `TestGet_EmptyStore` | `Get` returns nil for unknown session |
| `TestAppend_SingleExchange` | After one `Append`, `Get` returns 2 turns (user + assistant) in order |
| `TestAppend_MultipleExchanges` | After N appends, `Get` returns 2N turns ordered correctly |
| `TestAppend_TruncatesAtMaxTurns` | After maxTurns+2 appends, `Get` returns exactly maxTurns turns (oldest dropped) |
| `TestAppend_EmptyAssistantReply` | Blank `assistantReply` appends only user turn |
| `TestClear_RemovesHistory` | `Clear` removes session; subsequent `Get` returns nil |
| `TestClear_NoOp` | `Clear` on unknown session doesn't panic |
| `TestNewChatHistoryStore_DefaultMaxTurns` | Constructor with maxTurns=0 defaults to 50 |
| `TestConcurrentAppend` | Concurrent `Append` from multiple goroutines doesn't race (run with `-race`) |

### Integration: internal/agent/loop_test.go

| Test | Verifies |
|------|----------|
| `TestDispatch_FirstMessage_NoHistory` | First `Dispatch` calls Ollama with only the user message (no history) |
| `TestDispatch_SecondMessage_IncludesHistory` | Second `Dispatch` includes first exchange as history turns before new user message |
| `TestDispatch_OllamaError_HistoryUnchanged` | When `Chat` returns error, `ChatHistoryStore` is not updated |
| `TestDispatch_SessionIsolation` | Two different sessionIDs accumulate independent histories |

> Integration tests use a stub `OllamaClient` (in-package test double via interface) — not a mock framework. The stub records received `messages` slices for assertion. Real Ollama not required for these tests (unit-style integration test within package).
