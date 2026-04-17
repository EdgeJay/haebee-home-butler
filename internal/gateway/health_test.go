package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// stubHealthDetailer wraps any ChannelAdapter and additionally implements HealthDetailer.
type stubHealthDetailer struct {
	ChannelAdapter
	detail AdapterHealthDetail
}

func (s *stubHealthDetailer) HealthDetail() AdapterHealthDetail { return s.detail }

// callHealthHandler builds a healthHandler with the given adapters, fires a
// GET request against it, and returns the decoded response body.
func callHealthHandler(t *testing.T, adapters map[config.ChannelType]ChannelAdapter) (int, healthResponse) {
	t.Helper()
	h := newHealthHandler(adapters)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/health", nil)
	h.ServeHTTP(w, r)

	var body healthResponse
	if err := json.NewDecoder(w.Body).Decode(&body); err != nil {
		t.Fatalf("decode health response: %v", err)
	}
	return w.Code, body
}

// --- T043 ---

func TestHealthHandler_NoAdapters_StatusOK(t *testing.T) {
	code, body := callHealthHandler(t, map[config.ChannelType]ChannelAdapter{})

	if code != http.StatusOK {
		t.Errorf("HTTP status: want 200, got %d", code)
	}
	if body.Status != "ok" {
		t.Errorf("status: want %q, got %q", "ok", body.Status)
	}
	if body.Timestamp == "" {
		t.Error("timestamp must not be empty")
	}
	if body.Services == nil {
		t.Error("services must not be nil")
	}
	if len(body.Services) != 0 {
		t.Errorf("services must be empty with no adapters, got %d entries", len(body.Services))
	}
}

func TestHealthHandler_AllHealthy_StatusOK(t *testing.T) {
	adapters := map[config.ChannelType]ChannelAdapter{
		config.ChannelTelegram: &stubAdapter{channel: config.ChannelTelegram}, // Healthy() returns true
	}
	code, body := callHealthHandler(t, adapters)

	if code != http.StatusOK {
		t.Errorf("HTTP status: want 200, got %d", code)
	}
	if body.Status != "ok" {
		t.Errorf("overall status: want %q, got %q", "ok", body.Status)
	}

	svc, ok := body.Services[config.ChannelTelegram]
	if !ok {
		t.Fatal("services.telegram must be present")
	}
	if svc.Status != "ok" {
		t.Errorf("services.telegram.status: want %q, got %q", "ok", svc.Status)
	}
	if !svc.WebhookRegistered {
		t.Error("services.telegram.webhook_registered: want true")
	}
	if svc.Error != "" {
		t.Errorf("services.telegram.error: want empty, got %q", svc.Error)
	}
}

func TestHealthHandler_DegradedAdapter_StatusDegraded(t *testing.T) {
	adapters := map[config.ChannelType]ChannelAdapter{
		config.ChannelTelegram: &unhealthyStubAdapter{
			stubAdapter: &stubAdapter{channel: config.ChannelTelegram},
		},
	}
	code, body := callHealthHandler(t, adapters)

	if code != http.StatusOK {
		t.Errorf("HTTP status: want 200 (always), got %d", code)
	}
	if body.Status != "degraded" {
		t.Errorf("overall status: want %q, got %q", "degraded", body.Status)
	}

	svc, ok := body.Services[config.ChannelTelegram]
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

func TestHealthHandler_MixedAdapters_DegradedWhenAnyUnhealthy(t *testing.T) {
	adapters := map[config.ChannelType]ChannelAdapter{
		config.ChannelTelegram: &stubAdapter{channel: config.ChannelTelegram}, // healthy
		"slack":                &unhealthyStubAdapter{stubAdapter: &stubAdapter{channel: "slack"}},
	}
	_, body := callHealthHandler(t, adapters)

	if body.Status != "degraded" {
		t.Errorf("overall status: want %q when any adapter is unhealthy, got %q", "degraded", body.Status)
	}
	if body.Services[config.ChannelTelegram].Status != "ok" {
		t.Errorf("healthy adapter must still report status %q", "ok")
	}
	if body.Services["slack"].Status != "error" {
		t.Errorf("unhealthy adapter must report status %q", "error")
	}
}

func TestHealthHandler_AlwaysHTTP200(t *testing.T) {
	// Even when degraded, the handler must return HTTP 200 (Docker healthcheck requirement).
	adapters := map[config.ChannelType]ChannelAdapter{
		config.ChannelTelegram: &unhealthyStubAdapter{stubAdapter: &stubAdapter{channel: config.ChannelTelegram}},
	}
	code, _ := callHealthHandler(t, adapters)
	if code != http.StatusOK {
		t.Errorf("HTTP status must always be 200, got %d", code)
	}
}

func TestHealthHandler_ContentTypeJSON(t *testing.T) {
	h := newHealthHandler(map[config.ChannelType]ChannelAdapter{})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type: want %q, got %q", "application/json", ct)
	}
}

func TestHealthHandler_TimestampRFC3339(t *testing.T) {
	before := time.Now().UTC().Truncate(time.Second)
	_, body := callHealthHandler(t, map[config.ChannelType]ChannelAdapter{})
	after := time.Now().UTC().Add(time.Second)

	ts, err := time.Parse(time.RFC3339, body.Timestamp)
	if err != nil {
		t.Fatalf("timestamp %q is not valid RFC3339: %v", body.Timestamp, err)
	}
	if ts.Before(before) || ts.After(after) {
		t.Errorf("timestamp %v is outside expected window [%v, %v]", ts, before, after)
	}
}

func TestHealthHandler_HealthDetailer_WebhookRegisteredAt(t *testing.T) {
	registeredAt := time.Date(2026, 4, 11, 10, 0, 0, 0, time.UTC)
	adapters := map[config.ChannelType]ChannelAdapter{
		config.ChannelTelegram: &stubHealthDetailer{
			ChannelAdapter: &stubAdapter{channel: config.ChannelTelegram},
			detail:         AdapterHealthDetail{RegisteredAt: registeredAt},
		},
	}
	_, body := callHealthHandler(t, adapters)

	svc := body.Services[config.ChannelTelegram]
	if svc.WebhookRegisteredAt == "" {
		t.Error("webhook_registered_at must be present when HealthDetailer provides a non-zero RegisteredAt")
	}
	parsed, err := time.Parse(time.RFC3339, svc.WebhookRegisteredAt)
	if err != nil {
		t.Fatalf("webhook_registered_at %q is not valid RFC3339: %v", svc.WebhookRegisteredAt, err)
	}
	if !parsed.Equal(registeredAt) {
		t.Errorf("webhook_registered_at: want %v, got %v", registeredAt, parsed)
	}
}

func TestHealthHandler_HealthDetailer_ErrorField(t *testing.T) {
	adapters := map[config.ChannelType]ChannelAdapter{
		config.ChannelTelegram: &stubHealthDetailer{
			ChannelAdapter: &unhealthyStubAdapter{stubAdapter: &stubAdapter{channel: config.ChannelTelegram}},
			detail:         AdapterHealthDetail{Err: "setWebhook failed: Telegram responded with ok=false"},
		},
	}
	_, body := callHealthHandler(t, adapters)

	svc := body.Services[config.ChannelTelegram]
	if svc.Error == "" {
		t.Error("error field must be present when HealthDetailer provides a non-empty Err")
	}
	if svc.Error != "setWebhook failed: Telegram responded with ok=false" {
		t.Errorf("error field: got %q", svc.Error)
	}
}

// --- T044 ---

func TestHealthHandler_CompletesWithin200ms(t *testing.T) {
	// Healthy() on stubAdapter returns immediately — no network calls.
	adapters := map[config.ChannelType]ChannelAdapter{
		config.ChannelTelegram: &stubAdapter{channel: config.ChannelTelegram},
	}
	h := newHealthHandler(adapters)
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/health", nil)

	deadline := time.Now().Add(200 * time.Millisecond)
	h.ServeHTTP(w, r)
	elapsed := time.Since(deadline) // negative means we finished before the deadline

	if elapsed > 0 {
		t.Errorf("/health handler took longer than 200ms (exceeded deadline by %v)", elapsed)
	}
}
