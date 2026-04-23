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
// memStore and memExtractor are intentionally nil — Dispatch nil-guards both,
// so ReadFacts returns "" and no background extraction is fired in tests.
func newTestLoop(stub *stubOllamaClient, store *memory.ChatHistoryStore) *OllamaAgentLoop {
	return &OllamaAgentLoop{
		cfg:          memory.WorkspaceConfig{},
		client:       stub,
		historyStore: store,
		memStore:     nil,
		memExtractor: nil,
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

func TestDispatch_NewSessionID_StartsEmpty(t *testing.T) {
	stub := &stubOllamaClient{reply: "reply"}
	store := memory.NewChatHistoryStore(50)
	loop := newTestLoop(stub, store)

	// Use a session ID that has never been touched
	_, err := loop.Dispatch(context.Background(), msg("brand-new-session", "first message"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(stub.calls) != 1 {
		t.Fatalf("expected 1 Chat call, got %d", len(stub.calls))
	}
	// Must receive exactly 1 message — the user turn only, no history prepended
	if len(stub.calls[0]) != 1 {
		t.Errorf("expected messages slice of length 1 for new session, got %d", len(stub.calls[0]))
	}
	if stub.calls[0][0].Role != "user" || stub.calls[0][0].Content != "first message" {
		t.Errorf("unexpected message: %+v", stub.calls[0][0])
	}
}

func TestDispatch_SessionIsolation(t *testing.T) {
	stub := &stubOllamaClient{reply: "reply"}
	store := memory.NewChatHistoryStore(50)
	loop := newTestLoop(stub, store)

	// Seed session A with one exchange
	_, err := loop.Dispatch(context.Background(), msg("sessionA", "msg-a1"))
	if err != nil {
		t.Fatalf("sessionA first dispatch: %v", err)
	}

	// Second dispatch for session A — should include 2 history turns + 1 new
	_, err = loop.Dispatch(context.Background(), msg("sessionA", "msg-a2"))
	if err != nil {
		t.Fatalf("sessionA second dispatch: %v", err)
	}

	// First dispatch for session B — should receive only its own user turn (length 1)
	_, err = loop.Dispatch(context.Background(), msg("sessionB", "msg-b1"))
	if err != nil {
		t.Fatalf("sessionB dispatch: %v", err)
	}

	if len(stub.calls) != 3 {
		t.Fatalf("expected 3 Chat calls total, got %d", len(stub.calls))
	}

	// stub.calls[2] is the sessionB call — must not contain sessionA history
	sessionBCall := stub.calls[2]
	if len(sessionBCall) != 1 {
		t.Errorf("sessionB call: expected messages slice of length 1 (no sessionA history), got %d", len(sessionBCall))
	}
	if sessionBCall[0].Content != "msg-b1" {
		t.Errorf("sessionB call: unexpected message content %q", sessionBCall[0].Content)
	}

	// stub.calls[1] is the second sessionA call — must not contain sessionB history
	sessionASecondCall := stub.calls[1]
	for _, m := range sessionASecondCall {
		if m.Content == "msg-b1" {
			t.Errorf("sessionA second call contains sessionB message: %+v", m)
		}
	}
}
