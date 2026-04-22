# Research: Ollama Chat History

**Branch**: `005-ollama-chat-history` | **Phase**: 0 | **Date**: 2026-04-21

## Decision Log

### 1. Package placement for ChatHistoryStore

**Decision:** Place `ChatHistoryStore` in `internal/memory/`.

**Rationale:** The constitution (Article VI) explicitly maps the memory package to "Workspace file loader, context trimmer, session store." Chat history is in-memory session-scoped context — it belongs here alongside other context assembly concerns. The agent loop already imports `internal/memory`, so no new cross-package edge is introduced.

**Alternatives considered:**
- `internal/agent/` — Rejected. The history store is a data structure, not orchestration logic. Keeping data and logic separate follows the single-responsibility principle and makes the store unit-testable in isolation.
- `internal/gateway/` — Rejected. Gateway-level sessions track identity and routing. Chat history is agent reasoning context; mixing them would couple two distinct concerns.

---

### 2. ChatTurn type: own struct vs. ollamaapi.Message directly

**Decision:** Define `ChatTurn` as an independent struct in `internal/memory/` (Role string, Content string). Convert to `ollamaapi.Message` in `internal/agent/loop.go` at dispatch time.

**Rationale:** The memory package must not import `github.com/ollama/ollama/api`. Coupling a storage type to a vendor SDK type would make the history store unusable if the LLM provider changes. The conversion is trivial (one-line field mapping) and lives in the agent loop which already owns the Ollama dependency.

**Alternatives considered:**
- Store `ollamaapi.Message` directly in `ChatHistoryStore` — Rejected. Would force `internal/memory` to import an Ollama-specific type, violating provider-neutrality and muddying package responsibilities.

---

### 3. History truncation strategy

**Decision:** Sliding window — drop the oldest turns when history exceeds `maxTurns`. A "turn" is one message (user or assistant), so 50 turns = 25 full exchanges by default.

**Rationale:** Ollama has a context window limit (model-dependent, typically 2k–128k tokens). The simplest safe strategy is to keep the most recent N turns, which ensures the most contextually relevant messages are always present. The default of 50 turns gives ~25 exchanges before any trimming — ample for typical home-butler sessions.

**Alternatives considered:**
- Token-count-based truncation — Rejected for v1. Requires estimating token counts per turn (non-trivial, model-dependent). Can be added as a future enhancement if needed.
- Summarisation of older turns — Rejected for v1. Adds complexity and an extra LLM call. Not proportionate to home-lab scale.

---

### 4. Config key for max history turns

**Decision:** Add `max_history_turns: 50` to `config/runtime.yml` and map it to a new `MaxHistoryTurns int` field in `RuntimeConfig`. Use a sentinel default of `50` if the field is absent (zero value → default applied at construction time in `NewChatHistoryStore`).

**Rationale:** Constitution Article III mandates that behaviour-affecting settings live in config files, not source code. The maximum history length affects context assembly behaviour and therefore must be operator-controllable without a rebuild.

**Alternatives considered:**
- Hardcoded constant — Rejected. Violates Article III. Operators on resource-constrained hardware may want to lower this; power users may want to raise it.
- Environment variable — Rejected. Runtime configuration not secret-related belongs in `config/runtime.yml` per Article III.

---

### 5. Session identity for history keying

**Decision:** Use `AuthenticatedMessage.SessionID` (format `<channelType>-<senderID>-<epoch>`) as the map key in `ChatHistoryStore`.

**Rationale:** `SessionID` is already threaded through the entire dispatch pipeline from `SessionStore.GetOrCreate()` through to `gateway.Response`. It is unique per session creation event, so a user who reconnects gets a new session ID and therefore a fresh history — matching the spec requirement FR-005 and User Story 3.

**Alternatives considered:**
- Key by `<channelType>:<senderID>` — Rejected. This would persist history across session boundaries (same key reused for same sender forever), breaking the requirement that new sessions start with empty history.

---

### 6. Thread safety

**Decision:** `ChatHistoryStore` uses a single `sync.RWMutex` guarding the full history map. Reads (`Get`) acquire a read lock; writes (`Append`, `Clear`) acquire a write lock.

**Rationale:** Multiple goroutines can process messages from different sessions concurrently (one goroutine per inbound message in the router). The RWMutex allows concurrent reads for different sessions while serialising writes to the map. Per-session locking would add complexity without meaningful throughput benefit at home-lab scale (1–10 users).

**Alternatives considered:**
- `sync.Map` — Considered. Avoids explicit locking but provides weaker guarantees and is harder to reason about for the Append-then-truncate pattern. Standard RWMutex is clearer.
- Per-session mutex — Rejected. Over-engineered for the expected concurrency level.

---

### 7. History persistence across service restarts

**Decision:** In-memory only. No persistence across restarts.

**Rationale:** Spec assumption explicitly states persistence across restarts is out of scope. Adding a persistence layer would require Article IV compliance (Docker Compose service for storage), schema design, and migration tooling — disproportionate for the feature as described. This can be revisited in a future feature if needed.

**Alternatives considered:**
- Write history to workspace Markdown files on each append — Rejected for v1. File I/O in the hot path, locking complexity, and restart-recovery logic all out of scope.
- PostgreSQL (Article IV Persistence tier) — Rejected for v1. Adds a new Docker service speculatively, which Article IV explicitly prohibits.

---

### 8. Logging of history context

**Decision:** Log history turn count at DEBUG level on each `Dispatch` call.

**Rationale:** Article VIII requires observability of every LLM call. Knowing how many historical turns were included in a request is useful for debugging context-window issues without logging full message content (which could include PII).

**Alternatives considered:**
- Log full history content — Rejected. PII risk; DEBUG-level token estimates in `OllamaClient.Chat` already capture approximate input size.
