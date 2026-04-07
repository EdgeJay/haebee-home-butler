package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// captureHandler is a test slog.Handler that collects log records.
type captureHandler struct {
	records []slog.Record
	attrs   []slog.Attr
	group   string
}

func (h *captureHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.records = append(h.records, r)
	return nil
}

func (h *captureHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	clone := *h
	clone.attrs = append(clone.attrs, attrs...)
	return &clone
}

func (h *captureHandler) WithGroup(name string) slog.Handler {
	clone := *h
	clone.group = name
	return &clone
}

// collectAttrs returns all attributes from the last captured record as a map.
func collectAttrs(r slog.Record) map[string]slog.Value {
	m := make(map[string]slog.Value)
	r.Attrs(func(a slog.Attr) bool {
		m[a.Key] = a.Value
		return true
	})
	return m
}

// --- redactAttr ---

func TestRedactAttr_SecretKeys(t *testing.T) {
	for key := range secretKeys {
		a := slog.String(key, "super-secret")
		got := redactAttr(a)
		if got.Value.String() != redacted {
			t.Errorf("redactAttr(%q): want %q, got %q", key, redacted, got.Value.String())
		}
		if got.Key != key {
			t.Errorf("redactAttr(%q): key changed to %q", key, got.Key)
		}
	}
}

func TestRedactAttr_NonSecretKey(t *testing.T) {
	a := slog.String("user_id", "abc123")
	got := redactAttr(a)
	if got.Value.String() != "abc123" {
		t.Errorf("expected value unchanged, got %q", got.Value.String())
	}
}

func TestRedactAttr_GroupRecursion(t *testing.T) {
	group := slog.Group("creds",
		slog.String("token", "tok-secret"),
		slog.String("username", "alice"),
	)
	got := redactAttr(group)

	children := got.Value.Group()
	attrs := make(map[string]string, len(children))
	for _, c := range children {
		attrs[c.Key] = c.Value.String()
	}

	if attrs["token"] != redacted {
		t.Errorf("nested token: want %q, got %q", redacted, attrs["token"])
	}
	if attrs["username"] != "alice" {
		t.Errorf("nested username: want %q, got %q", "alice", attrs["username"])
	}
}

func TestRedactAttr_NestedGroupPreservesKey(t *testing.T) {
	group := slog.Group("meta", slog.String("foo", "bar"))
	got := redactAttr(group)
	if got.Key != "meta" {
		t.Errorf("group key changed: got %q", got.Key)
	}
}

// --- redactingHandler ---

func TestRedactingHandler_Handle_RedactsSecrets(t *testing.T) {
	cap := &captureHandler{}
	h := &redactingHandler{inner: cap}

	r := slog.NewRecord(time.Now(), slog.LevelInfo, "test message", 0)
	r.AddAttrs(
		slog.String("token", "my-token"),
		slog.String("user", "bob"),
	)

	if err := h.Handle(context.Background(), r); err != nil {
		t.Fatalf("Handle error: %v", err)
	}

	if len(cap.records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(cap.records))
	}
	attrs := collectAttrs(cap.records[0])

	if attrs["token"].String() != redacted {
		t.Errorf("token: want %q, got %q", redacted, attrs["token"].String())
	}
	if attrs["user"].String() != "bob" {
		t.Errorf("user: want %q, got %q", "bob", attrs["user"].String())
	}
}

func TestRedactingHandler_Enabled(t *testing.T) {
	// inner handler enabled at Info — Debug should be disabled, Info enabled.
	inner := slog.NewJSONHandler(&bytes.Buffer{}, &slog.HandlerOptions{Level: slog.LevelInfo})
	h := &redactingHandler{inner: inner}

	if h.Enabled(context.Background(), slog.LevelDebug) {
		t.Error("expected Debug to be disabled")
	}
	if !h.Enabled(context.Background(), slog.LevelInfo) {
		t.Error("expected Info to be enabled")
	}
}

func TestRedactingHandler_WithAttrs_RedactsSecrets(t *testing.T) {
	cap := &captureHandler{}
	h := &redactingHandler{inner: cap}

	h2 := h.WithAttrs([]slog.Attr{
		slog.String("api_key", "key-123"),
		slog.String("service", "gateway"),
	})

	// Verify returned handler is a redactingHandler wrapping a captureHandler
	// that has redacted attrs pre-applied. Emit a record to trigger the chain.
	r := slog.NewRecord(time.Now(), slog.LevelInfo, "msg", 0)
	_ = h2.Handle(context.Background(), r)

	// The inner captureHandler's WithAttrs was called with redacted attrs.
	// We check by inspecting the attrs stored on the cloned captureHandler.
	inner, ok := h2.(*redactingHandler)
	if !ok {
		t.Fatal("WithAttrs did not return *redactingHandler")
	}
	innerCap, ok := inner.inner.(*captureHandler)
	if !ok {
		t.Fatal("inner handler is not *captureHandler")
	}
	attrMap := make(map[string]string)
	for _, a := range innerCap.attrs {
		attrMap[a.Key] = a.Value.String()
	}
	if attrMap["api_key"] != redacted {
		t.Errorf("api_key: want %q, got %q", redacted, attrMap["api_key"])
	}
	if attrMap["service"] != "gateway" {
		t.Errorf("service: want %q, got %q", "gateway", attrMap["service"])
	}
}

func TestRedactingHandler_WithGroup(t *testing.T) {
	cap := &captureHandler{}
	h := &redactingHandler{inner: cap}
	h2 := h.WithGroup("grp")

	rh, ok := h2.(*redactingHandler)
	if !ok {
		t.Fatal("WithGroup did not return *redactingHandler")
	}
	innerCap, ok := rh.inner.(*captureHandler)
	if !ok {
		t.Fatal("inner handler is not *captureHandler")
	}
	if innerCap.group != "grp" {
		t.Errorf("group: want %q, got %q", "grp", innerCap.group)
	}
}

// --- ParseLevel ---

func TestParseLevel(t *testing.T) {
	cases := []struct {
		input string
		want  slog.Level
	}{
		{"debug", slog.LevelDebug},
		{"warn", slog.LevelWarn},
		{"error", slog.LevelError},
		{"info", slog.LevelInfo},
		{"", slog.LevelInfo},
		{"DEBUG", slog.LevelInfo}, // case-sensitive; unknown → Info
		{"verbose", slog.LevelInfo},
	}
	for _, tc := range cases {
		got := ParseLevel(tc.input)
		if got != tc.want {
			t.Errorf("ParseLevel(%q): want %v, got %v", tc.input, tc.want, got)
		}
	}
}

// --- NewLogger integration ---

func TestNewLogger_RedactsInOutput(t *testing.T) {
	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})
	logger := slog.New(&redactingHandler{inner: inner})

	logger.Info("login attempt", "token", "secret-tok", "user", "charlie")

	var record map[string]any
	if err := json.Unmarshal(buf.Bytes(), &record); err != nil {
		t.Fatalf("invalid JSON output: %v\nraw: %s", err, buf.String())
	}
	if record["token"] != redacted {
		t.Errorf("token in output: want %q, got %v", redacted, record["token"])
	}
	if record["user"] != "charlie" {
		t.Errorf("user in output: want %q, got %v", "charlie", record["user"])
	}
}

func TestNewLogger_NotNil(t *testing.T) {
	logger := NewLogger(slog.LevelInfo)
	if logger == nil {
		t.Fatal("NewLogger returned nil")
	}
}

// --- attrsToAny ---

func TestAttrsToAny(t *testing.T) {
	attrs := []slog.Attr{
		slog.String("a", "1"),
		slog.Int("b", 2),
	}
	out := attrsToAny(attrs)
	if len(out) != len(attrs) {
		t.Fatalf("length mismatch: want %d, got %d", len(attrs), len(out))
	}
	for i, v := range out {
		if _, ok := v.(slog.Attr); !ok {
			t.Errorf("index %d: want slog.Attr, got %T", i, v)
		}
	}
}

// --- secretKeys completeness smoke test ---

func TestSecretKeys_ContainsExpected(t *testing.T) {
	expected := []string{"token", "bot_token", "webhook_secret", "secret",
		"secret_token", "password", "api_key", "auth_token"}
	for _, k := range expected {
		if !secretKeys[k] {
			t.Errorf("secretKeys missing %q", k)
		}
	}
}

// Ensure the redacted const value is not accidentally changed to empty string.
func TestRedactedConst(t *testing.T) {
	if strings.TrimSpace(redacted) == "" {
		t.Error("redacted constant must not be blank")
	}
}
