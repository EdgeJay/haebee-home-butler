package gateway

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/users"
)

// stubAdapter is a test double for ChannelAdapter.
type stubAdapter struct {
	mu      sync.Mutex
	sent    []stubSentCall
	sendErr error
	channel string
}

type stubSentCall struct {
	senderID string
	response Response
}

func (a *stubAdapter) RegisterRoutes(_ *http.ServeMux, _ chan<- InboundMessage) {}
func (a *stubAdapter) Start(_ context.Context) error {
	return nil
}
func (a *stubAdapter) Send(_ context.Context, senderID string, resp Response) error {
	a.mu.Lock()
	a.sent = append(a.sent, stubSentCall{senderID: senderID, response: resp})
	a.mu.Unlock()
	return a.sendErr
}
func (a *stubAdapter) ChannelType() string { return a.channel }
func (a *stubAdapter) Healthy() bool       { return true }

// compile-time check that stubAdapter satisfies ChannelAdapter.
var _ ChannelAdapter = (*stubAdapter)(nil)

// helpers

func newTestRouter(t *testing.T, entries []config.AllowlistEntry, loop AgentLoop) *Router {
	t.Helper()
	cfg := &config.ChannelsConfig{
		Telegram: config.TelegramConfig{Allowlist: entries},
	}
	allowlist := NewAllowlist(cfg)
	sessions := NewSessionStore()
	resolver := users.NewResolver(t.TempDir(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(allowlist, sessions, resolver, loop, NewPendingStore(), logger)
}

func newInboundMsg(senderID, channelType string) InboundMessage {
	return InboundMessage{
		ID:          "upd-1",
		SenderID:    senderID,
		ChannelType: channelType,
		MessageType: MessageTypeText,
		Text:        "hello",
	}
}

// --- Tests ---

func TestRouter_Route_AllowlistMiss_HoldingReplyNoDispatch(t *testing.T) {
	loop := &StubAgentLoop{}
	router := newTestRouter(t, nil, loop) // empty allowlist
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("unknown", "telegram"), adapter)

	if len(loop.Calls) != 0 {
		t.Errorf("Dispatch must not be called for unlisted sender: got %d call(s)", len(loop.Calls))
	}
	if len(adapter.sent) != 1 {
		t.Fatalf("expected 1 holding-reply Send call for unlisted sender, got %d", len(adapter.sent))
	}
	if adapter.sent[0].senderID != "unknown" {
		t.Errorf("holding reply senderID: want %q, got %q", "unknown", adapter.sent[0].senderID)
	}
	if adapter.sent[0].response.Text == "" {
		t.Error("holding reply text must not be empty")
	}
}

func TestRouter_Route_HappyPath_DispatchAndSend(t *testing.T) {
	loop := &StubAgentLoop{Response: Response{Text: "pong"}}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("user1", "telegram"), adapter)

	if len(loop.Calls) != 1 {
		t.Fatalf("expected 1 Dispatch call, got %d", len(loop.Calls))
	}
	dispatched := loop.Calls[0]
	if dispatched.SenderID != "user1" {
		t.Errorf("dispatched SenderID: want %q, got %q", "user1", dispatched.SenderID)
	}
	if dispatched.SessionID == "" {
		t.Error("SessionID must not be empty in dispatched AuthenticatedMessage")
	}
	if dispatched.AuthenticatedAt.IsZero() {
		t.Error("AuthenticatedAt must not be zero")
	}

	if len(adapter.sent) != 1 {
		t.Fatalf("expected 1 Send call, got %d", len(adapter.sent))
	}
	sent := adapter.sent[0]
	if sent.senderID != "user1" {
		t.Errorf("Send senderID: want %q, got %q", "user1", sent.senderID)
	}
	if sent.response.Text != "pong" {
		t.Errorf("Send response.Text: want %q, got %q", "pong", sent.response.Text)
	}
}

func TestRouter_Route_SessionReuse(t *testing.T) {
	loop := &StubAgentLoop{}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("user1", "telegram"), adapter)
	router.Route(context.Background(), newInboundMsg("user1", "telegram"), adapter)

	if len(loop.Calls) != 2 {
		t.Fatalf("expected 2 Dispatch calls, got %d", len(loop.Calls))
	}
	if loop.Calls[0].SessionID != loop.Calls[1].SessionID {
		t.Errorf("session must be reused on second message: first=%q second=%q",
			loop.Calls[0].SessionID, loop.Calls[1].SessionID)
	}
}

func TestRouter_Route_DispatchError_FallbackSent(t *testing.T) {
	loop := &StubAgentLoop{Err: errors.New("agent unavailable")}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("user1", "telegram"), adapter)

	if len(loop.Calls) != 1 {
		t.Fatalf("expected 1 Dispatch call, got %d", len(loop.Calls))
	}
	if len(adapter.sent) != 1 {
		t.Fatalf("expected 1 fallback Send call, got %d", len(adapter.sent))
	}
	sent := adapter.sent[0]
	if sent.senderID != "user1" {
		t.Errorf("fallback Send senderID: want %q, got %q", "user1", sent.senderID)
	}
	if sent.response.Text == "" {
		t.Error("fallback response text must not be empty")
	}
}

func TestRouter_Route_DispatchError_FallbackSendError_NoPanic(t *testing.T) {
	loop := &StubAgentLoop{Err: errors.New("agent down")}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	// Both dispatch AND fallback send fail — must not panic.
	adapter := &stubAdapter{channel: "telegram", sendErr: errors.New("send failed")}

	router.Route(context.Background(), newInboundMsg("user1", "telegram"), adapter)

	if len(loop.Calls) != 1 {
		t.Errorf("expected 1 Dispatch call, got %d", len(loop.Calls))
	}
}

func TestRouter_Route_SendError_NoPanic(t *testing.T) {
	loop := &StubAgentLoop{Response: Response{Text: "ok"}}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram", sendErr: errors.New("network failure")}

	// Must not panic when Send returns an error after successful dispatch.
	router.Route(context.Background(), newInboundMsg("user1", "telegram"), adapter)

	if len(loop.Calls) != 1 {
		t.Errorf("expected 1 Dispatch call, got %d", len(loop.Calls))
	}
}

func TestRouter_Route_UserProfileInjectedInDispatch(t *testing.T) {
	loop := &StubAgentLoop{}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("user1", "telegram"), adapter)

	if len(loop.Calls) != 1 {
		t.Fatalf("expected 1 Dispatch call, got %d", len(loop.Calls))
	}
	// No profile file in temp dir → default invited profile.
	profile := loop.Calls[0].UserProfile
	if profile.SenderID != "user1" {
		t.Errorf("UserProfile.SenderID: want %q, got %q", "user1", profile.SenderID)
	}
	if profile.Role != "invited" {
		t.Errorf("UserProfile.Role: want %q, got %q", "invited", profile.Role)
	}
}

func TestRouter_Route_InboundMessagePreservedInDispatch(t *testing.T) {
	loop := &StubAgentLoop{}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	msg := InboundMessage{
		ID:          "upd-42",
		SenderID:    "user1",
		ChannelType: "telegram",
		SenderName:  "Alice",
		Text:        "what time is it?",
		MessageType: MessageTypeText,
	}
	router.Route(context.Background(), msg, adapter)

	if len(loop.Calls) != 1 {
		t.Fatalf("expected 1 Dispatch call, got %d", len(loop.Calls))
	}
	got := loop.Calls[0].InboundMessage
	if got.ID != "upd-42" {
		t.Errorf("InboundMessage.ID: want %q, got %q", "upd-42", got.ID)
	}
	if got.Text != "what time is it?" {
		t.Errorf("InboundMessage.Text: want %q, got %q", "what time is it?", got.Text)
	}
	if got.SenderName != "Alice" {
		t.Errorf("InboundMessage.SenderName: want %q, got %q", "Alice", got.SenderName)
	}
}

func TestRouter_Route_Concurrent(t *testing.T) {
	loop := &StubAgentLoop{Response: Response{Text: "ok"}}
	entries := []config.AllowlistEntry{
		{SenderID: "alice", ChannelType: "telegram"},
		{SenderID: "bob", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	const goroutines = 20
	var wg sync.WaitGroup
	for i := range goroutines {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			senderID := "alice"
			if idx%2 == 1 {
				senderID = "bob"
			}
			router.Route(context.Background(), newInboundMsg(senderID, "telegram"), adapter)
		}(i)
	}
	wg.Wait()

	if len(loop.Calls) != goroutines {
		t.Errorf("expected %d Dispatch calls, got %d", goroutines, len(loop.Calls))
	}
	if len(adapter.sent) != goroutines {
		t.Errorf("expected %d Send calls, got %d", goroutines, len(adapter.sent))
	}
}
