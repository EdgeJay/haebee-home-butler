package telegram

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
)

// newTestAdapter builds a TelegramAdapter pointed at the given fake API server.
func newTestAdapter(t *testing.T, apiSrv *httptest.Server) *TelegramAdapter {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := NewTelegramAdapter(testToken, "http://gateway.test", testWebhookSecret, logger)
	a.client.baseURL = apiSrv.URL
	return a
}

// fakeSetWebhook returns an httptest.Server that responds ok:true to setWebhook.
func fakeSetWebhook(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true})
	}))
}

// fakeSetWebhookFail returns an httptest.Server that responds ok:false to setWebhook.
func fakeSetWebhookFail(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "description": "Unauthorized"})
	}))
}

// startAdapter runs adapter.Start in a goroutine and returns a cancel func and
// an error channel. The caller must invoke cancel() to stop the adapter.
func startAdapter(a *TelegramAdapter) (cancel context.CancelFunc, errCh <-chan error) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan error, 1)
	go func() { ch <- a.Start(ctx) }()
	return cancel, ch
}

// waitAdapterHealthy polls until a.Healthy() returns true or times out.
func waitAdapterHealthy(t *testing.T, a *TelegramAdapter, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if a.Healthy() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("adapter did not become healthy within timeout")
}

// --- Tests ---

func TestTelegramAdapter_ChannelType(t *testing.T) {
	srv := fakeSetWebhook(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)
	if got := a.ChannelType(); got != "telegram" {
		t.Errorf("ChannelType: want %q, got %q", "telegram", got)
	}
}

func TestTelegramAdapter_Healthy_FalseBeforeStart(t *testing.T) {
	srv := fakeSetWebhook(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)
	if a.Healthy() {
		t.Error("Healthy() must return false before Start is called")
	}
}

func TestTelegramAdapter_Healthy_TrueAfterSuccessfulStart(t *testing.T) {
	srv := fakeSetWebhook(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)

	cancel, _ := startAdapter(a)
	defer cancel()

	waitAdapterHealthy(t, a, 2*time.Second)
}

func TestTelegramAdapter_Healthy_FalseAfterFailedStart(t *testing.T) {
	srv := fakeSetWebhookFail(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- a.Start(ctx) }()

	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("Start must return a non-nil error when setWebhook fails")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Start did not return after setWebhook failure")
	}

	if a.Healthy() {
		t.Error("Healthy() must remain false after a failed Start")
	}
}

func TestTelegramAdapter_HealthDetail_BeforeStart(t *testing.T) {
	srv := fakeSetWebhook(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)

	detail := a.HealthDetail()

	if detail.RegisteredAt != (time.Time{}) {
		t.Errorf("RegisteredAt must be zero before Start, got %v", detail.RegisteredAt)
	}
	if detail.Err == "" {
		t.Error("Err must be non-empty before Start")
	}
}

func TestTelegramAdapter_HealthDetail_AfterSuccessfulStart(t *testing.T) {
	srv := fakeSetWebhook(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)

	before := time.Now()
	cancel, _ := startAdapter(a)
	defer cancel()
	waitAdapterHealthy(t, a, 2*time.Second)
	after := time.Now()

	detail := a.HealthDetail()

	if detail.RegisteredAt.IsZero() {
		t.Error("RegisteredAt must be non-zero after successful Start")
	}
	if detail.RegisteredAt.Before(before) || detail.RegisteredAt.After(after) {
		t.Errorf("RegisteredAt %v is outside the expected window [%v, %v]",
			detail.RegisteredAt, before, after)
	}
	if detail.Err != "" {
		t.Errorf("Err must be empty after successful Start, got %q", detail.Err)
	}
}

func TestTelegramAdapter_HealthDetail_SatisfiesInterface(t *testing.T) {
	// Compile-time check via adapter.go's var _ gateway.HealthDetailer = (*TelegramAdapter)(nil).
	// This runtime assertion makes the intent explicit in tests.
	srv := fakeSetWebhook(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)
	var _ gateway.HealthDetailer = a // will not compile if the interface is not satisfied
}

func TestTelegramAdapter_Healthy_ConcurrentAccess(t *testing.T) {
	srv := fakeSetWebhook(t)
	defer srv.Close()
	a := newTestAdapter(t, srv)

	cancel, _ := startAdapter(a)
	defer cancel()

	// Read Healthy() from many goroutines while Start may be updating state.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 1000; i++ {
			_ = a.Healthy()
		}
	}()
	for i := 0; i < 1000; i++ {
		_ = a.HealthDetail()
	}
	<-done
}
