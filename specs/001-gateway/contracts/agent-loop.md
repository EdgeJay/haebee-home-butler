# Contract: AgentLoop Interface

**Package**: `internal/gateway`
**File**: `internal/gateway/agentloop.go`
**Date**: 2026-04-05

---

## Purpose

`AgentLoop` is the boundary between the gateway and the AI agent processing layer. The gateway dispatches authenticated messages to the agent loop and receives a response. The agent loop implementation is a future feature; this interface and a stub are defined now so the gateway can be built and tested independently.

Dependency direction rule (Article VI): the `gateway` package defines this interface. The future `agent` package will implement it. `gateway` never imports from `agent`.

---

## Interface Definition

```go
// AgentLoop processes authenticated messages and returns responses.
// Implementations must be safe for concurrent use — the gateway may
// call Dispatch from multiple goroutines simultaneously.
type AgentLoop interface {
    // Dispatch sends an authenticated message to the agent for processing
    // and returns the agent's response. It blocks until the response is ready
    // or ctx is cancelled. A non-nil error signals a processing failure;
    // the gateway must log the error and send a user-facing fallback message.
    Dispatch(ctx context.Context, msg AuthenticatedMessage) (Response, error)
}
```

---

## Behaviour Contracts

| Guarantee | Detail |
|-----------|--------|
| Concurrency safety | Multiple `Dispatch` calls may be in-flight simultaneously for different sessions. |
| Context respect | If `ctx` is cancelled before a response is ready, `Dispatch` returns `ctx.Err()`. |
| Error semantics | A returned error means the agent could not produce a response. The gateway sends a canned fallback message to the user and logs the error. `Dispatch` must not panic. |
| No side-channel state | The gateway does not inspect the `Response.Text` — it delivers it verbatim. Formatting and safety filtering are the agent loop's responsibility. |

---

## Stub Implementation

The stub is used in unit and integration tests. It is defined in `internal/gateway/agentloop.go` alongside the interface.

```go
// StubAgentLoop is a test double for AgentLoop.
type StubAgentLoop struct {
    mu       sync.Mutex
    Calls    []AuthenticatedMessage
    Response Response
    Err      error
}

func (s *StubAgentLoop) Dispatch(ctx context.Context, msg AuthenticatedMessage) (Response, error) {
    s.mu.Lock()
    s.Calls = append(s.Calls, msg)
    s.mu.Unlock()
    return s.Response, s.Err
}
```

---

## Compile-Time Enforcement

```go
var _ AgentLoop = (*StubAgentLoop)(nil)
```

When the real `agent` package is implemented, it must include the equivalent check against its concrete type.
