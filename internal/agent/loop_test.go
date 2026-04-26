package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	ollamaapi "github.com/ollama/ollama/api"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
	"github.com/EdgeJay/haebee-home-butler/internal/memory"
	"github.com/EdgeJay/haebee-home-butler/internal/users"
)

// stubOllamaClient is an in-package test double for ollamaChatClient.
// It records every messages slice passed to Chat and returns a fixed reply.
type stubOllamaClient struct {
	calls [][]ollamaapi.Message
	reply string
	err   error
}

func (s *stubOllamaClient) Chat(_ context.Context, _ string, messages []ollamaapi.Message) (string, error) {
	cp := make([]ollamaapi.Message, len(messages))
	copy(cp, messages)
	s.calls = append(s.calls, cp)
	return s.reply, s.err
}

func (s *stubOllamaClient) Generate(_ context.Context, _ string) (string, error) {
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

// systemPromptStub records the system prompt passed to Chat for assertion.
type systemPromptStub struct {
	lastSystemPrompt string
	reply            string
}

func (s *systemPromptStub) Chat(_ context.Context, systemPrompt string, _ []ollamaapi.Message) (string, error) {
	s.lastSystemPrompt = systemPrompt
	return s.reply, nil
}

func (s *systemPromptStub) Generate(_ context.Context, _ string) (string, error) {
	return s.reply, nil
}

// newTestLoopWithMemStore builds an OllamaAgentLoop wired with a real UserMemoryStore.
func newTestLoopWithMemStore(stub ollamaChatClient, histStore *memory.ChatHistoryStore, memStore *memory.UserMemoryStore) *OllamaAgentLoop {
	return &OllamaAgentLoop{
		cfg:          memory.WorkspaceConfig{},
		client:       stub,
		historyStore: histStore,
		memStore:     memStore,
		memExtractor: nil,
		logger:       slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})),
	}
}

func telegramMsg(sessionID, senderID, text string) gateway.AuthenticatedMessage {
	return gateway.AuthenticatedMessage{
		InboundMessage: gateway.InboundMessage{
			SenderID:    senderID,
			ChannelType: config.ChannelTelegram,
			Text:        text,
		},
		SessionID: sessionID,
	}
}

func TestDispatch_NamePresent_InjectsAddressInstruction(t *testing.T) {
	dir := t.TempDir()
	memStore := memory.NewUserMemoryStore(dir, 20)
	if err := memStore.WritePreferredName("telegram", "alice", "Alice"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}

	stub := &systemPromptStub{reply: "hello"}
	loop := newTestLoopWithMemStore(stub, memory.NewChatHistoryStore(50), memStore)

	_, err := loop.Dispatch(context.Background(), telegramMsg("s1", "alice", "hi"))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if !strings.Contains(stub.lastSystemPrompt, "Address them as Alice") {
		t.Errorf("system prompt missing address instruction; got:\n%s", stub.lastSystemPrompt)
	}
	if strings.Contains(stub.lastSystemPrompt, "Ask them what they would like to be called") {
		t.Errorf("system prompt must not contain ask-for-name when name is known; got:\n%s", stub.lastSystemPrompt)
	}
}

func TestDispatch_NamePresent_IncludesNameInIdentityBlock(t *testing.T) {
	dir := t.TempDir()
	memStore := memory.NewUserMemoryStore(dir, 20)
	if err := memStore.WritePreferredName("telegram", "bob", "Bobby"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}

	stub := &systemPromptStub{reply: "hi"}
	loop := newTestLoopWithMemStore(stub, memory.NewChatHistoryStore(50), memStore)

	_, err := loop.Dispatch(context.Background(), telegramMsg("s1", "bob", "hello"))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if !strings.Contains(stub.lastSystemPrompt, "Bobby") {
		t.Errorf("system prompt missing stored name; got:\n%s", stub.lastSystemPrompt)
	}
	if !strings.Contains(stub.lastSystemPrompt, "## User Identity") {
		t.Errorf("system prompt missing ## User Identity section; got:\n%s", stub.lastSystemPrompt)
	}
}

func TestDispatch_NameAbsent_InjectsAskInstruction(t *testing.T) {
	dir := t.TempDir()
	memStore := memory.NewUserMemoryStore(dir, 20)
	// Intentionally no WritePreferredName call — name unknown.

	stub := &systemPromptStub{reply: "hello"}
	loop := newTestLoopWithMemStore(stub, memory.NewChatHistoryStore(50), memStore)

	_, err := loop.Dispatch(context.Background(), telegramMsg("s1", "nobody", "hi"))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if !strings.Contains(stub.lastSystemPrompt, "Ask them immediately what they would like to be called") {
		t.Errorf("system prompt missing ask-for-name instruction; got:\n%s", stub.lastSystemPrompt)
	}
	if strings.Contains(stub.lastSystemPrompt, "Address them as") {
		t.Errorf("system prompt must not contain address instruction when name is unknown; got:\n%s", stub.lastSystemPrompt)
	}
}

func TestDispatch_NilMemStore_NoUserIdentityBlock(t *testing.T) {
	stub := &systemPromptStub{reply: "hello"}
	loop := &OllamaAgentLoop{
		cfg:          memory.WorkspaceConfig{},
		client:       stub,
		historyStore: memory.NewChatHistoryStore(50),
		memStore:     nil,
		memExtractor: nil,
		logger:       slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})),
	}

	_, err := loop.Dispatch(context.Background(), telegramMsg("s1", "user1", "hi"))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if strings.Contains(stub.lastSystemPrompt, "## User Identity") {
		t.Errorf("nil memStore must not inject ## User Identity; got:\n%s", stub.lastSystemPrompt)
	}
}

// newTestLoopWithRuntimeCfg builds an OllamaAgentLoop with a custom RuntimeConfig and optional memStore.
func newTestLoopWithRuntimeCfg(stub ollamaChatClient, histStore *memory.ChatHistoryStore, runtimeCfg config.RuntimeConfig, memStore *memory.UserMemoryStore) *OllamaAgentLoop {
	return &OllamaAgentLoop{
		cfg:          memory.WorkspaceConfig{},
		runtimeCfg:   runtimeCfg,
		client:       stub,
		historyStore: histStore,
		memStore:     memStore,
		memExtractor: nil,
		logger:       slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError})),
	}
}

func telegramMsgWithProfile(sessionID, senderID, text, displayName string) gateway.AuthenticatedMessage {
	return gateway.AuthenticatedMessage{
		InboundMessage: gateway.InboundMessage{
			SenderID:    senderID,
			ChannelType: config.ChannelTelegram,
			Text:        text,
		},
		SessionID:   sessionID,
		UserProfile: users.UserProfile{DisplayName: displayName},
	}
}

func TestDispatch_AutoInjectUserName_InjectsDisplayNameFromProfile(t *testing.T) {
	stub := &systemPromptStub{reply: "hello"}
	runtimeCfg := config.RuntimeConfig{AutoInjectUserName: true}
	loop := newTestLoopWithRuntimeCfg(stub, memory.NewChatHistoryStore(50), runtimeCfg, nil)

	_, err := loop.Dispatch(context.Background(), telegramMsgWithProfile("s1", "user1", "hi", "Charlie"))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if !strings.Contains(stub.lastSystemPrompt, "## User Identity") {
		t.Errorf("system prompt missing ## User Identity section; got:\n%s", stub.lastSystemPrompt)
	}
	if !strings.Contains(stub.lastSystemPrompt, "The user's name is Charlie") {
		t.Errorf("system prompt missing name statement; got:\n%s", stub.lastSystemPrompt)
	}
	if !strings.Contains(stub.lastSystemPrompt, "Address them as Charlie") {
		t.Errorf("system prompt missing address instruction; got:\n%s", stub.lastSystemPrompt)
	}
}

func TestDispatch_AutoInjectUserName_BypassesMemStore(t *testing.T) {
	dir := t.TempDir()
	memStore := memory.NewUserMemoryStore(dir, 20)
	if err := memStore.WritePreferredName("telegram", "user1", "StoredName"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}

	stub := &systemPromptStub{reply: "hello"}
	runtimeCfg := config.RuntimeConfig{AutoInjectUserName: true}
	loop := newTestLoopWithRuntimeCfg(stub, memory.NewChatHistoryStore(50), runtimeCfg, memStore)

	_, err := loop.Dispatch(context.Background(), telegramMsgWithProfile("s1", "user1", "hi", "ProfileName"))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if !strings.Contains(stub.lastSystemPrompt, "ProfileName") {
		t.Errorf("system prompt should contain profile display name; got:\n%s", stub.lastSystemPrompt)
	}
	// memStore's preferred name must not appear — auto-inject bypasses the memStore path
	if strings.Contains(stub.lastSystemPrompt, "StoredName") {
		t.Errorf("system prompt must not contain memStore name when auto_inject_user_name is true; got:\n%s", stub.lastSystemPrompt)
	}
}

func TestDispatch_AutoInjectUserName_False_FallsThroughToMemStore(t *testing.T) {
	dir := t.TempDir()
	memStore := memory.NewUserMemoryStore(dir, 20)
	if err := memStore.WritePreferredName("telegram", "user1", "StoredName"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}

	stub := &systemPromptStub{reply: "hello"}
	runtimeCfg := config.RuntimeConfig{AutoInjectUserName: false}
	loop := newTestLoopWithRuntimeCfg(stub, memory.NewChatHistoryStore(50), runtimeCfg, memStore)

	_, err := loop.Dispatch(context.Background(), telegramMsgWithProfile("s1", "user1", "hi", "ProfileName"))
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}

	if !strings.Contains(stub.lastSystemPrompt, "StoredName") {
		t.Errorf("system prompt should contain memStore preferred name when auto_inject_user_name is false; got:\n%s", stub.lastSystemPrompt)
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
