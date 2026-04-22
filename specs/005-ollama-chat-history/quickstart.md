# Quickstart: Ollama Chat History

**Branch**: `005-ollama-chat-history` | **Date**: 2026-04-21

## What This Feature Does

After this feature, the butler service maintains a per-session conversation history. Every message sent to Ollama includes all prior turns from the current session, enabling multi-turn contextual dialogue (e.g., Ollama can refer back to earlier questions or user preferences stated earlier in the conversation).

## Files Changed

| File | Change |
|------|--------|
| `internal/memory/history.go` | **New** — `ChatTurn`, `ChatHistoryStore` |
| `internal/memory/history_test.go` | **New** — unit tests |
| `internal/agent/loop.go` | **Modified** — history retrieval + recording in `Dispatch` |
| `internal/agent/loop_test.go` | **New/modified** — integration tests |
| `internal/config/loader.go` | **Modified** — `MaxHistoryTurns` field in `RuntimeConfig` |
| `config/runtime.yml` | **Modified** — `max_history_turns: 50` added |
| `cmd/haebee/main.go` | **Modified** — construct `ChatHistoryStore`, pass to agent loop |

## Configuration

One new key in `config/runtime.yml`:

```yaml
# Maximum turns retained per session. Default: 50.
max_history_turns: 50
```

- **50 turns = 25 full exchanges** before oldest turns are dropped.
- Lower this value on memory-constrained hardware.
- Raise it if users have very long sessions and you want more context.
- Removing the key entirely → default of 50 is used.

## How Sessions Map to History

Each user on each messaging channel has exactly one active session at a time. The session ID (`<channelType>-<senderID>-<epoch>`) is created when the user's first message arrives and reused for all subsequent messages until the service restarts.

- **New session** (restart or first connection) → empty history.
- **Reconnection without restart** → history from existing in-memory session is reused.
- **Service restart** → all in-memory history is lost; fresh start.

## Testing

```bash
# Run unit tests (no Docker, no network)
go test ./internal/memory/... -run TestChatHistory -v -race

# Run agent loop tests
go test ./internal/agent/... -run TestDispatch -v -race

# Run full suite
go test ./... -race
```

## Observability

History inclusion is logged at `DEBUG` level on every dispatch:

```json
{
  "level": "DEBUG",
  "component": "agent.OllamaAgentLoop",
  "session_id": "telegram-123456-1745000000",
  "user_id": "123456",
  "history_turns": 4,
  "msg": "agent dispatch"
}
```

Set `log_level: debug` in `config/runtime.yml` to see this output.
