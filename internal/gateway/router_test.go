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

// newTestRouterWithStore builds a Router and returns it together with its PendingStore so
// tests can inspect pending-sender state after routing.
func newTestRouterWithStore(t *testing.T, entries []config.AllowlistEntry, loop AgentLoop) (*Router, *PendingStore) {
	t.Helper()
	cfg := &config.ChannelsConfig{
		Telegram: config.TelegramConfig{Allowlist: entries},
	}
	allowlist := NewAllowlist(cfg)
	sessions := NewSessionStore()
	pendingStore := NewPendingStore()
	resolver := users.NewResolver(t.TempDir(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return NewRouter(allowlist, sessions, resolver, loop, pendingStore, logger), pendingStore
}

func newTestRouter(t *testing.T, entries []config.AllowlistEntry, loop AgentLoop) *Router {
	t.Helper()
	r, _ := newTestRouterWithStore(t, entries, loop)
	return r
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
	router, pendingStore := newTestRouterWithStore(t, nil, loop) // empty allowlist
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("unknown", "telegram"), adapter)

	// No dispatch to agent loop.
	if len(loop.Calls) != 0 {
		t.Errorf("Dispatch must not be called for unlisted sender: got %d call(s)", len(loop.Calls))
	}

	// Holding reply sent to the unknown sender.
	if len(adapter.sent) != 1 {
		t.Fatalf("expected 1 holding-reply Send call for unlisted sender, got %d", len(adapter.sent))
	}
	if adapter.sent[0].senderID != "unknown" {
		t.Errorf("holding reply senderID: want %q, got %q", "unknown", adapter.sent[0].senderID)
	}
	if adapter.sent[0].response.Text == "" {
		t.Error("holding reply text must not be empty")
	}

	// PendingStore has an entry for the sender.
	entry, ok := pendingStore.Get("telegram", "unknown")
	if !ok {
		t.Fatal("PendingStore must have an entry for the unlisted sender after first contact")
	}
	if entry.MessageCount != 1 {
		t.Errorf("MessageCount: want 1, got %d", entry.MessageCount)
	}
	if entry.State != PendingStatePending {
		t.Errorf("State: want %q, got %q", PendingStatePending, entry.State)
	}
}

// TestRouter_Route_PendingMessageCount_Incremented verifies that MessageCount rises on every
// subsequent message from a pending sender, dispatch is still skipped, and only one holding
// reply is sent per call (owner is not re-notified after first contact).
func TestRouter_Route_PendingMessageCount_Incremented(t *testing.T) {
	loop := &StubAgentLoop{}
	router, pendingStore := newTestRouterWithStore(t, nil, loop)
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("stranger", "telegram"), adapter) // first
	router.Route(context.Background(), newInboundMsg("stranger", "telegram"), adapter) // second
	router.Route(context.Background(), newInboundMsg("stranger", "telegram"), adapter) // third

	if len(loop.Calls) != 0 {
		t.Errorf("Dispatch must never be called for pending sender: got %d call(s)", len(loop.Calls))
	}

	entry, ok := pendingStore.Get("telegram", "stranger")
	if !ok {
		t.Fatal("PendingStore must have an entry for the sender")
	}
	if entry.MessageCount != 3 {
		t.Errorf("MessageCount: want 3 after three messages, got %d", entry.MessageCount)
	}

	// Three holding replies sent (one per call), none to an owner (no owner in allowlist).
	if len(adapter.sent) != 3 {
		t.Errorf("expected 3 holding-reply sends (one per message), got %d", len(adapter.sent))
	}
	for i, s := range adapter.sent {
		if s.senderID != "stranger" {
			t.Errorf("sent[%d].senderID: want %q, got %q", i, "stranger", s.senderID)
		}
	}
}

// TestRouter_Route_OwnerNotifiedOnFirstContact verifies that the owner receives exactly one
// notification when an unknown sender contacts the gateway for the first time.
func TestRouter_Route_OwnerNotifiedOnFirstContact(t *testing.T) {
	loop := &StubAgentLoop{}
	entries := []config.AllowlistEntry{
		{SenderID: "owner1", ChannelType: "telegram", Label: "owner"},
	}
	router, _ := newTestRouterWithStore(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	msg := newInboundMsg("stranger", "telegram")
	msg.SenderName = "Bob"
	router.Route(context.Background(), msg, adapter)

	// Expect two sends: holding reply to stranger, notification to owner.
	if len(adapter.sent) != 2 {
		t.Fatalf("expected 2 sends (holding reply + owner notification), got %d", len(adapter.sent))
	}

	var ownerSend *stubSentCall
	for i := range adapter.sent {
		if adapter.sent[i].senderID == "owner1" {
			ownerSend = &adapter.sent[i]
			break
		}
	}
	if ownerSend == nil {
		t.Fatal("owner must receive a notification on first contact from an unknown sender")
	}
	if ownerSend.response.Text == "" {
		t.Error("owner notification text must not be empty")
	}

	// The agent loop must not be called.
	if len(loop.Calls) != 0 {
		t.Errorf("Dispatch must not be called: got %d call(s)", len(loop.Calls))
	}
}

// TestRouter_Route_OwnerNotNotifiedOnSubsequentContact verifies that the owner is notified
// only once — on the very first message from a pending sender — and not on repeat messages.
func TestRouter_Route_OwnerNotNotifiedOnSubsequentContact(t *testing.T) {
	loop := &StubAgentLoop{}
	entries := []config.AllowlistEntry{
		{SenderID: "owner1", ChannelType: "telegram", Label: "owner"},
	}
	router, _ := newTestRouterWithStore(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	router.Route(context.Background(), newInboundMsg("stranger", "telegram"), adapter) // first — owner notified
	adapter.mu.Lock()
	firstCount := len(adapter.sent)
	adapter.mu.Unlock()

	router.Route(context.Background(), newInboundMsg("stranger", "telegram"), adapter) // second
	router.Route(context.Background(), newInboundMsg("stranger", "telegram"), adapter) // third

	adapter.mu.Lock()
	totalCount := len(adapter.sent)
	adapter.mu.Unlock()

	// First contact: 2 sends (holding reply + owner notice).
	if firstCount != 2 {
		t.Errorf("first contact: expected 2 sends, got %d", firstCount)
	}
	// Subsequent contacts: 1 holding reply each, no owner notice — total 2 + 2 = 4.
	if totalCount != 4 {
		t.Errorf("total sends after 3 contacts: expected 4, got %d", totalCount)
	}
	// Verify owner only received 1 send total.
	ownerSends := 0
	for _, s := range adapter.sent {
		if s.senderID == "owner1" {
			ownerSends++
		}
	}
	if ownerSends != 1 {
		t.Errorf("owner notification count: want 1, got %d", ownerSends)
	}
}

// TestRouter_Route_UnsupportedType_NoticeSent_NoDispatch verifies that an unsupported message
// type from an allowlisted sender gets a notice but is never dispatched to the agent loop.
func TestRouter_Route_UnsupportedType_NoticeSent_NoDispatch(t *testing.T) {
	loop := &StubAgentLoop{}
	entries := []config.AllowlistEntry{
		{SenderID: "user1", ChannelType: "telegram"},
	}
	router := newTestRouter(t, entries, loop)
	adapter := &stubAdapter{channel: "telegram"}

	msg := newInboundMsg("user1", "telegram")
	msg.MessageType = MessageTypeUnsupported
	router.Route(context.Background(), msg, adapter)

	if len(loop.Calls) != 0 {
		t.Errorf("Dispatch must not be called for unsupported message type: got %d call(s)", len(loop.Calls))
	}
	if len(adapter.sent) != 1 {
		t.Fatalf("expected 1 unsupported-type notice Send, got %d", len(adapter.sent))
	}
	if adapter.sent[0].senderID != "user1" {
		t.Errorf("notice senderID: want %q, got %q", "user1", adapter.sent[0].senderID)
	}
	if adapter.sent[0].response.Text == "" {
		t.Error("unsupported-type notice text must not be empty")
	}
}

// TestRouter_Route_UnsupportedType_NonAllowlisted_NoticeSent_NoDispatch verifies the same
// guarantee for a sender who is not in the allowlist.
func TestRouter_Route_UnsupportedType_NonAllowlisted_NoticeSent_NoDispatch(t *testing.T) {
	loop := &StubAgentLoop{}
	router := newTestRouter(t, nil, loop) // empty allowlist
	adapter := &stubAdapter{channel: "telegram"}

	msg := newInboundMsg("stranger", "telegram")
	msg.MessageType = MessageTypeUnsupported
	router.Route(context.Background(), msg, adapter)

	if len(loop.Calls) != 0 {
		t.Errorf("Dispatch must not be called: got %d call(s)", len(loop.Calls))
	}
	// Unsupported-type check fires before allowlist check, so only the type notice is sent —
	// no holding reply.
	if len(adapter.sent) != 1 {
		t.Fatalf("expected 1 unsupported-type notice Send, got %d", len(adapter.sent))
	}
	if adapter.sent[0].response.Text == "" {
		t.Error("unsupported-type notice text must not be empty")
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
