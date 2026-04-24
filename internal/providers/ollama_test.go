package providers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	ollamaapi "github.com/ollama/ollama/api"
	"log/slog"
)

func newTestOllamaClient(t *testing.T, server *httptest.Server) *OllamaClient {
	t.Helper()
	u, _ := url.Parse(server.URL)
	return &OllamaClient{
		baseURL: server.URL,
		model:   "test-model",
		logger:  slog.Default(),
		client:  ollamaapi.NewClient(u, server.Client()),
	}
}

func TestHealthCheck_ReturnsNilWhenServerReachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" && r.Method == http.MethodGet {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{"models": []any{}})
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := newTestOllamaClient(t, server)
	if err := client.HealthCheck(context.Background()); err != nil {
		t.Errorf("expected nil error, got: %v", err)
	}
}

func TestHealthCheck_ReturnsErrorWhenUnreachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	server.Close() // close immediately so connection is refused

	client := newTestOllamaClient(t, server)
	err := client.HealthCheck(context.Background())
	if err == nil {
		t.Fatal("expected error for unreachable server, got nil")
	}
	if len(err.Error()) == 0 {
		t.Error("expected descriptive error message, got empty string")
	}
}

func TestChat_ReturnsResponseFromMockedServer(t *testing.T) {
	wantReply := "Hello! I am Haebee, your home butler."

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/x-ndjson")
			resp := ollamaapi.ChatResponse{
				Model:      "test-model",
				CreatedAt:  time.Now(),
				Message:    ollamaapi.Message{Role: "assistant", Content: wantReply},
				Done:       true,
				DoneReason: "stop",
			}
			json.NewEncoder(w).Encode(resp)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := newTestOllamaClient(t, server)
	reply, err := client.Chat(context.Background(), "You are a butler.", []ollamaapi.Message{
		{Role: "user", Content: "Who are you?"},
	})
	if err != nil {
		t.Fatalf("Chat returned error: %v", err)
	}
	if reply != wantReply {
		t.Errorf("reply: got %q, want %q", reply, wantReply)
	}
}

func TestChat_PropagatesContextCancellation(t *testing.T) {
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/chat" {
			<-block // block until test cancels
		}
		http.NotFound(w, r)
	}))
	defer func() {
		close(block)
		server.Close()
	}()

	client := newTestOllamaClient(t, server)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := client.Chat(ctx, "system", []ollamaapi.Message{{Role: "user", Content: "hi"}})
		done <- err
	}()

	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected context cancellation error, got nil")
		}
		if !errors.Is(err, context.Canceled) && !isConnectionError(err) {
			t.Logf("got error (acceptable): %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Chat did not return after context cancellation within 3s")
	}
}

func TestGenerate_ReturnsResponseFromMockedServer(t *testing.T) {
	wantReply := "The weather is sunny today."

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/generate" && r.Method == http.MethodPost {
			w.Header().Set("Content-Type", "application/x-ndjson")
			resp := ollamaapi.GenerateResponse{
				Model:      "test-model",
				CreatedAt:  time.Now(),
				Response:   wantReply,
				Done:       true,
				DoneReason: "stop",
			}
			json.NewEncoder(w).Encode(resp)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()

	client := newTestOllamaClient(t, server)
	reply, err := client.Generate(context.Background(), "What is the weather?")
	if err != nil {
		t.Fatalf("Generate returned error: %v", err)
	}
	if reply != wantReply {
		t.Errorf("reply: got %q, want %q", reply, wantReply)
	}
}

func TestGenerate_ReturnsErrorWhenServerFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}))
	defer server.Close()

	client := newTestOllamaClient(t, server)
	_, err := client.Generate(context.Background(), "What is the weather?")
	if err == nil {
		t.Fatal("expected error from failing server, got nil")
	}
}

func TestGenerate_PropagatesContextCancellation(t *testing.T) {
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/generate" {
			<-block // block until test cancels
		}
		http.NotFound(w, r)
	}))
	defer func() {
		close(block)
		server.Close()
	}()

	client := newTestOllamaClient(t, server)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := client.Generate(ctx, "What is the weather?")
		done <- err
	}()

	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected context cancellation error, got nil")
		}
		if !errors.Is(err, context.Canceled) && !isConnectionError(err) {
			t.Logf("got error (acceptable): %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Generate did not return after context cancellation within 3s")
	}
}

// isConnectionError reports whether err is a low-level connection failure,
// which can occur when the test server closes while a cancelled request is in flight.
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	for _, kw := range []string{"connection", "EOF", "reset", "closed"} {
		if len(msg) >= len(kw) {
			for i := 0; i <= len(msg)-len(kw); i++ {
				if msg[i:i+len(kw)] == kw {
					return true
				}
			}
		}
	}
	return false
}
