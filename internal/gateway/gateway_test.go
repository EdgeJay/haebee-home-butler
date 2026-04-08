//go:build integration

package gateway_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
	tg "github.com/EdgeJay/haebee-home-butler/internal/gateway/telegram"
)

// fakeTelegramBotAPI returns an httptest.Server mimicking the Telegram Bot API.
// Counters track how many times each relevant endpoint was hit.
func fakeTelegramBotAPI(t *testing.T, token string) (srv *httptest.Server, setWebhookCount, sendMessageCount *atomic.Int32) {
	t.Helper()
	setWebhookCount = new(atomic.Int32)
	sendMessageCount = new(atomic.Int32)

	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/bot" + token + "/setWebhook":
			setWebhookCount.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		case "/bot" + token + "/sendMessage":
			sendMessageCount.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
		default:
			http.NotFound(w, r)
		}
	}))
	return srv, setWebhookCount, sendMessageCount
}

// makeTelegramUpdate returns a JSON-encoded Telegram Update for webhook POST bodies.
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

// findFreePort returns an available TCP port on localhost.
func findFreePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("findFreePort: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

// waitForPort polls until addr accepts a TCP connection or timeout expires.
func waitForPort(t *testing.T, addr string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if err == nil {
			conn.Close()
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("gateway did not start listening on %s within %s", addr, timeout)
}

// TestGateway_Integration starts a full gateway with a StubAgentLoop and a real
// TelegramAdapter (pointed at a fake bot API). It POSTs a valid Telegram webhook
// from an allowlisted sender and asserts:
//   - StubAgentLoop receives exactly one dispatched message
//   - The fake Telegram Bot API receives exactly one sendMessage HTTP call
func TestGateway_Integration(t *testing.T) {
	const (
		token         = "gw-integ-token"
		webhookSecret = "gw-integ-secret"
		senderIDStr   = "1001"
		senderIDInt   = int64(1001)
		channelType   = "telegram"
	)

	// ── Fake Telegram Bot API ─────────────────────────────────────────────
	botSrv, setWebhookCount, sendMessageCount := fakeTelegramBotAPI(t, token)
	defer botSrv.Close()

	// ── Gateway port ──────────────────────────────────────────────────────
	port := findFreePort(t)
	addr := fmt.Sprintf("127.0.0.1:%d", port)

	// ── Gateway config with allowlisted sender ────────────────────────────
	channelsCfg := &config.ChannelsConfig{
		Telegram: config.TelegramConfig{
			Token:          token,
			WebhookBaseURL: "http://test-gateway.example.com",
			WebhookSecret:  webhookSecret,
			Allowlist: []config.AllowlistEntry{
				{SenderID: senderIDStr, ChannelType: channelType, Label: "owner"},
			},
		},
	}
	gatewayCfg := gateway.Config{
		Port:              port,
		WorkspaceUsersDir: t.TempDir(),
		Channels:          channelsCfg,
	}

	// ── Dependencies ──────────────────────────────────────────────────────
	logger := slog.New(slog.NewTextHandler(bytes.NewBuffer(nil), &slog.HandlerOptions{Level: slog.LevelError}))
	stub := &gateway.StubAgentLoop{
		Response: gateway.Response{Text: "stub reply"},
	}

	adapter := tg.NewTelegramAdapter(token, channelsCfg.Telegram.WebhookBaseURL, webhookSecret, logger)
	adapter.WithAPIBaseURL(botSrv.URL)

	// ── Construct and start gateway ───────────────────────────────────────
	gw := gateway.New(gatewayCfg, logger, stub)
	gw.RegisterAdapter(adapter)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gwDone := make(chan error, 1)
	go func() { gwDone <- gw.Run(ctx) }()

	waitForPort(t, addr, 3*time.Second)

	// ── POST webhook from the allowlisted sender ──────────────────────────
	body := makeTelegramUpdate(701, senderIDInt, "hello gateway")
	req, err := http.NewRequest(http.MethodPost,
		"http://"+addr+"/webhook/telegram",
		bytes.NewReader(body),
	)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	req.Header.Set("X-Telegram-Bot-Api-Secret-Token", webhookSecret)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST webhook: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("webhook response: want 200, got %d", resp.StatusCode)
	}

	// ── Wait for the async dispatch → sendMessage pipeline ────────────────
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if stub.CallCount() >= 1 && sendMessageCount.Load() >= 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// ── Assertions ────────────────────────────────────────────────────────
	if n := stub.CallCount(); n != 1 {
		t.Errorf("StubAgentLoop: want 1 Dispatch call, got %d", n)
	}
	if first, ok := stub.FirstCall(); ok {
		if first.SenderID != senderIDStr {
			t.Errorf("dispatched SenderID: want %q, got %q", senderIDStr, first.SenderID)
		}
		if first.ChannelType != channelType {
			t.Errorf("dispatched ChannelType: want %q, got %q", channelType, first.ChannelType)
		}
		if first.Text != "hello gateway" {
			t.Errorf("dispatched Text: want %q, got %q", "hello gateway", first.Text)
		}
	}
	if n := sendMessageCount.Load(); n != 1 {
		t.Errorf("fake Telegram API sendMessage calls: want 1, got %d", n)
	}
	if n := setWebhookCount.Load(); n != 1 {
		t.Errorf("fake Telegram API setWebhook calls: want 1, got %d", n)
	}

	// ── Graceful shutdown ─────────────────────────────────────────────────
	cancel()
	select {
	case err := <-gwDone:
		if err != nil {
			t.Errorf("gateway Run error after cancel: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("gateway did not shut down within timeout")
	}
}
