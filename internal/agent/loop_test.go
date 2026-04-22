package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	ollamaapi "github.com/ollama/ollama/api"

	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
	"github.com/EdgeJay/haebee-home-butler/internal/memory"
)

// stubOllamaClient is an in-package test double for ollamaChatClient.
// It records every messages slice passed to Chat and returns a fixed reply.
type stubOllamaClient struct {
	calls   [][]ollamaapi.Message
	reply   string
	err     error
}

func (s *stubOllamaClient) Chat(_ context.Context, _ string, messages []ollamaapi.Message) (string, error) {
	cp := make([]ollamaapi.Message, len(messages))
	copy(cp, messages)
	s.calls = append(s.calls, cp)
	return s.reply, s.err
}

// newTestLoop builds an OllamaAgentLoop wired with the given stub client.
func newTestLoop(stub *stubOllamaClient, store *memory.ChatHistoryStore) *OllamaAgentLoop {
	return &OllamaAgentLoop{
		cfg:          memory.WorkspaceConfig{},
		client:       stub,
		historyStore: store,
		logger:       slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})),
	}
}

func msg(sessionID, text string) gateway.AuthenticatedMessage {
	return gateway.AuthenticatedMessage{
		InboundMessage: gateway.InboundMessage{SenderID: "user1", Text: text},
		SessionID:      sessionID,
	}
}

func TestDispatch_FirstMessage_NoHistory(t *testing.T) {
	stub := &stubOllamaClient{reply: "hello back"}
	store := memory.NewChatHistoryStore(50)
	loop := newTestLoop(stub, store)

	_, err := loop.Dispatch(context.Background(), msg("s1", "hello"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(stub.calls) != 1 {
		t.Fatalf("expected 1 Chat call, got %d", len(stub.calls))
	}
	if len(stub.calls[0]) != 1 {
		t.Errorf("first call: expected messages slice of length 1, got %d", len(stub.calls[0]))
	}
	if stub.calls[0][0].Role != "user" || stub.calls[0][0].Content != "hello" {
		t.Errorf("unexpected message: %+v", stub.calls[0][0])
	}
}

func TestDispatch_SecondMessage_IncludesHistory(t *testing.T) {
	stub := &stubOllamaClient{reply: "reply"}
	store := memory.NewChatHistoryStore(50)
	loop := newTestLoop(stub, store)

	// First dispatch seeds history
	_, err := loop.Dispatch(context.Background(), msg("s1", "first"))
	if err != nil {
		t.Fatalf("first dispatch error: %v", err)
	}

	// Second dispatch should include 2 history turns + 1 new user turn = 3
	_, err = loop.Dispatch(context.Background(), msg("s1", "second"))
	if err != nil {
		t.Fatalf("second dispatch error: %v", err)
	}
	if len(stub.calls) != 2 {
		t.Fatalf("expected 2 Chat calls, got %d", len(stub.calls))
	}
	secondCall := stub.calls[1]
	if len(secondCall) != 3 {
		t.Errorf("second call: expected messages slice of length 3 (2 history + 1 new), got %d", len(secondCall))
	}
	if secondCall[0].Role != "user" || secondCall[0].Content != "first" {
		t.Errorf("history[0] unexpected: %+v", secondCall[0])
	}
	if secondCall[1].Role != "assistant" || secondCall[1].Content != "reply" {
		t.Errorf("history[1] unexpected: %+v", secondCall[1])
	}
	if secondCall[2].Role != "user" || secondCall[2].Content != "second" {
		t.Errorf("new turn unexpected: %+v", secondCall[2])
	}
}

func TestDispatch_OllamaError_HistoryUnchanged(t *testing.T) {
	stub := &stubOllamaClient{err: errors.New("connection refused")}
	store := memory.NewChatHistoryStore(50)
	loop := newTestLoop(stub, store)

	_, err := loop.Dispatch(context.Background(), msg("s1", "hello"))
	if err == nil {
		t.Fatal("expected error from Dispatch, got nil")
	}
	if turns := store.Get("s1"); turns != nil {
		t.Errorf("expected history to remain empty after error, got %v", turns)
	}
}
