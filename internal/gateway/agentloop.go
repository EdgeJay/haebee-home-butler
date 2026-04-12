package gateway

import (
	"context"
	"sync"
)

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

// CallCount returns the number of times Dispatch has been called. Safe for concurrent use.
func (s *StubAgentLoop) CallCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.Calls)
}

// FirstCall returns the first AuthenticatedMessage dispatched, and whether one exists.
func (s *StubAgentLoop) FirstCall() (AuthenticatedMessage, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Calls) == 0 {
		return AuthenticatedMessage{}, false
	}
	return s.Calls[0], true
}

// compile-time enforcement that StubAgentLoop satisfies AgentLoop.
var _ AgentLoop = (*StubAgentLoop)(nil)
