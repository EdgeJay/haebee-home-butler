//go:build integration

package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
)

const (
	testToken         = "test-bot-token"
	testWebhookSecret = "my-secret"
)

// fakeBotAPI creates an httptest.Server that mimics the Telegram Bot API.
// It tracks how many times each endpoint was called via atomic counters.
func fakeBotAPI(t *testing.T, token string) (srv *httptest.Server, setWebhookCalls, sendMessageCalls *atomic.Int32) {
	t.Helper()
	setWebhookCalls = new(atomic.Int32)
	sendMessageCalls = new(atomic.Int32)

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bot" + token + "/setWebhook":
			setWebhookCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "/bot" + token + "/sendMessage":
			sendMessageCalls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, setWebhookCalls, sendMessageCalls
}

// makeTelegramUpdate returns a JSON-encoded Telegram Update payload.
func makeTelegramUpdate(updateID, senderID int64, text string) []byte {
	update := map[string]any{
		"update_id": updateID,
		"message": map[string]any{
			"message_id": updateID,
			"from": map[string]any{
				"id":         senderID,
				"first_name": "Tester",
				"is_bot":     false,
			},
			"chat": map[string]any{"id": senderID},
			"text": text,
			"date": time.Now().Unix(),
		},
	}
	data, _ := json.Marshal(update)
	return data
}

// postWebhook sends a POST to the webhook endpoint with the given secret and body.
func postWebhook(t *testing.T, url, secret string, body []byte) *http.Response {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url+"/webhook/telegram", bytes.NewReader(body))
	if err != nil {
		t.Fatalf("build webhook request: %v", err)
	}
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST webhook: %v", err)
	}
	return resp
}

// waitHealthy polls adapter.Healthy() until it returns true or the deadline expires.
func waitHealthy(t *testing.T, adapter *TelegramAdapter, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if adapter.Healthy() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("adapter did not become healthy within timeout")
}

// TestTelegramAdapter_Integration tests the TelegramAdapter end-to-end using
// httptest.Server instances to simulate both the Telegram Bot API and the inbound
// webhook endpoint. Validates:
//   - setWebhook is called on Start and adapter becomes Healthy
//   - wrong secret token returns HTTP 401
//   - valid update is written to the incoming channel
//   - duplicate update_id is deduplicated (not written to channel again)
//   - Send triggers sendMessage on the bot API
func TestTelegramAdapter_Integration(t *testing.T) {
	// ── Fake Telegram Bot API ────────────────────────────────────────────
	botSrv, setWebhookCalls, sendMessageCalls := fakeBotAPI(t, testToken)
	defer botSrv.Close()

	// ── Adapter construction ─────────────────────────────────────────────
	logger := slog.New(slog.NewTextHandler(bytes.NewBuffer(nil), &slog.HandlerOptions{Level: slog.LevelError}))
	adapter := NewTelegramAdapter(testToken, "http://test-gateway.example.com", testWebhookSecret, logger)
	// Point the client at the fake bot API (same package — can access private field).
	adapter.client.baseURL = botSrv.URL

	// ── Webhook endpoint (inbound push simulation) ───────────────────────
	incoming := make(chan gateway.InboundMessage, 10)
	mux := http.NewServeMux()
	adapter.RegisterRoutes(mux, incoming)
	webhookSrv := httptest.NewServer(mux)
	defer webhookSrv.Close()

	// ── Start adapter in background ───────────────────────────────────────
	ctx, cancel := context.WithCancel(context.Background())
	startErr := make(chan error, 1)
	go func() { startErr <- adapter.Start(ctx) }()

	waitHealthy(t, adapter, 2*time.Second)

	if n := setWebhookCalls.Load(); n != 1 {
		t.Errorf("expected 1 setWebhook call during Start, got %d", n)
	}

	// ── Secret-token validation: wrong secret → 401 ───────────────────────
	resp := postWebhook(t, webhookSrv.URL, "wrong-secret", makeTelegramUpdate(200, 42, "hello"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("wrong secret: expected 401, got %d", resp.StatusCode)
	}
	// No message should have been produced.
	select {
	case msg := <-incoming:
		t.Errorf("unexpected InboundMessage after invalid secret: %+v", msg)
	default:
	}

	// ── Valid update → InboundMessage in channel ──────────────────────────
	resp = postWebhook(t, webhookSrv.URL, testWebhookSecret, makeTelegramUpdate(201, 42, "hello world"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("valid update: expected 200, got %d", resp.StatusCode)
	}

	select {
	case msg := <-incoming:
		if msg.ID != "201" {
			t.Errorf("msg.ID: want 201, got %s", msg.ID)
		}
		if msg.SenderID != "42" {
			t.Errorf("msg.SenderID: want 42, got %s", msg.SenderID)
		}
		if msg.Text != "hello world" {
			t.Errorf("msg.Text: want 'hello world', got %q", msg.Text)
		}
		if msg.ChannelType != "telegram" {
			t.Errorf("msg.ChannelType: want telegram, got %s", msg.ChannelType)
		}
		if msg.MessageType != gateway.MessageTypeText {
			t.Errorf("msg.MessageType: want text, got %s", msg.MessageType)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatal("timed out waiting for InboundMessage from valid update")
	}

	// ── Deduplication: same update_id must not produce a second message ───
	resp = postWebhook(t, webhookSrv.URL, testWebhookSecret, makeTelegramUpdate(201, 42, "hello world"))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("duplicate update: expected 200, got %d", resp.StatusCode)
	}

	select {
	case msg := <-incoming:
		t.Errorf("deduplication failed: got second InboundMessage for update_id 201: %+v", msg)
	case <-time.After(150 * time.Millisecond):
		// expected — duplicate was discarded
	}

	// ── Send triggers sendMessage on the bot API ──────────────────────────
	if err := adapter.Send(context.Background(), "42", gateway.Response{Text: "a reply", SessionID: "s-1"}); err != nil {
		t.Errorf("Send returned unexpected error: %v", err)
	}
	if n := sendMessageCalls.Load(); n != 1 {
		t.Errorf("expected 1 sendMessage call, got %d", n)
	}

	// ── Graceful shutdown ─────────────────────────────────────────────────
	cancel()
	select {
	case err := <-startErr:
		if err != nil {
			t.Errorf("Start returned unexpected error after cancel: %v", err)
		}
	case <-time.After(500 * time.Millisecond):
		t.Error("Start did not return after context cancellation")
	}
}
