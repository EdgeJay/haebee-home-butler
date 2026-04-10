package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// buildTestGateway creates a Gateway with a free port, an empty channels config,
// a discard logger, and a StubAgentLoop. It registers the provided adapters and
// returns the Gateway plus the server address.
func buildTestGateway(t *testing.T, adapters ...ChannelAdapter) (*Gateway, string) {
	t.Helper()
	port := freePort(t)
	cfg := Config{
		Port:              port,
		WorkspaceUsersDir: t.TempDir(),
		Channels: &config.ChannelsConfig{
			Telegram: config.TelegramConfig{},
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	gw := New(cfg, logger, &StubAgentLoop{})
	for _, a := range adapters {
		gw.RegisterAdapter(a)
	}
	return gw, fmt.Sprintf("127.0.0.1:%d", port)
}

// freePort returns an unused TCP port on localhost.
func freePort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("freePort: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return port
}

// waitReady polls addr until a TCP connection succeeds or timeout expires.
func waitReady(t *testing.T, addr string, timeout time.Duration) {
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
	t.Fatalf("server at %s did not become ready within %s", addr, timeout)
}

// --- Tests ---

func TestGateway_RegisterAdapter_StoredByChannelType(t *testing.T) {
	gw, _ := buildTestGateway(t)
	a := &stubAdapter{channel: "telegram"}

	gw.RegisterAdapter(a)

	got, ok := gw.adapters["telegram"]
	if !ok {
		t.Fatal("adapter not found in gateway.adapters after RegisterAdapter")
	}
	if got != a {
		t.Error("stored adapter is not the same instance that was registered")
	}
}

func TestGateway_RegisterAdapter_OverwritesPreviousForSameChannel(t *testing.T) {
	gw, _ := buildTestGateway(t)
	first := &stubAdapter{channel: "telegram"}
	second := &stubAdapter{channel: "telegram"}

	gw.RegisterAdapter(first)
	gw.RegisterAdapter(second)

	if gw.adapters["telegram"] != second {
		t.Error("second RegisterAdapter call must overwrite the first for the same channel type")
	}
}

// TestGateway_Health_NoAdapters verifies that GET /health returns HTTP 200 with
// status "ok" and an empty services map when no adapters are registered.
func TestGateway_Health_NoAdapters(t *testing.T) {
	gw, addr := buildTestGateway(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go gw.Run(ctx) //nolint:errcheck

	waitReady(t, addr, 3*time.Second)

	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Errorf("status: want 200, got %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type: want %q, got %q", "application/json", ct)
	}

	var body healthResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("status field: want %q, got %q", "ok", body.Status)
	}
	if body.Timestamp == "" {
		t.Error("timestamp field must not be empty")
	}
	if body.Services == nil {
		t.Error("services field must not be nil")
	}
}

// TestGateway_Health_HealthyAdapter verifies the all-healthy response shape
// when one adapter reports Healthy() == true.
func TestGateway_Health_HealthyAdapter(t *testing.T) {
	adapter := &stubAdapter{channel: "telegram"}
	gw, addr := buildTestGateway(t, adapter)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go gw.Run(ctx) //nolint:errcheck

	waitReady(t, addr, 3*time.Second)

	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer resp.Body.Close()

	var body healthResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("overall status: want %q, got %q", "ok", body.Status)
	}
	svc, ok := body.Services["telegram"]
	if !ok {
		t.Fatal("services.telegram must be present")
	}
	if svc.Status != "ok" {
		t.Errorf("services.telegram.status: want %q, got %q", "ok", svc.Status)
	}
	if !svc.WebhookRegistered {
		t.Error("services.telegram.webhook_registered: want true")
	}
}

// TestGateway_Health_DegradedAdapter verifies that one unhealthy adapter flips
// the overall status to "degraded" and reports status "error" for that service.
func TestGateway_Health_DegradedAdapter(t *testing.T) {
	adapter := &stubAdapter{channel: "telegram"} // Healthy() returns false via unhealthyStubAdapter below
	gw, addr := buildTestGateway(t, &unhealthyStubAdapter{stubAdapter: adapter})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go gw.Run(ctx) //nolint:errcheck

	waitReady(t, addr, 3*time.Second)

	resp, err := http.Get("http://" + addr + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer resp.Body.Close()

	var body healthResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Status != "degraded" {
		t.Errorf("overall status: want %q, got %q", "degraded", body.Status)
	}
	svc, ok := body.Services["telegram"]
	if !ok {
		t.Fatal("services.telegram must be present")
	}
	if svc.Status != "error" {
		t.Errorf("services.telegram.status: want %q, got %q", "error", svc.Status)
	}
	if svc.WebhookRegistered {
		t.Error("services.telegram.webhook_registered: want false")
	}
}

// TestGateway_Run_CancelShutdown verifies that cancelling the context causes
// Run to return a nil error (clean shutdown).
func TestGateway_Run_CancelShutdown(t *testing.T) {
	gw, addr := buildTestGateway(t)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- gw.Run(ctx) }()

	waitReady(t, addr, 3*time.Second)
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run returned non-nil error after cancel: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Error("Run did not return within timeout after context cancellation")
	}
}

// unhealthyStubAdapter wraps stubAdapter but reports Healthy() == false.
type unhealthyStubAdapter struct {
	*stubAdapter
}

func (u *unhealthyStubAdapter) Healthy() bool { return false }
