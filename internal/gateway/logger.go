package gateway

import (
	"context"
	"log/slog"
	"os"
)

// secretKeys is the set of attribute key names whose values must be redacted
// from log output. Keys are matched case-sensitively.
var secretKeys = map[string]bool{
	"token":          true,
	"bot_token":      true,
	"webhook_secret": true,
	"secret":         true,
	"secret_token":   true,
	"password":       true,
	"api_key":        true,
	"auth_token":     true,
}

const redacted = "[REDACTED]"

// redactingHandler is an slog.Handler wrapper that replaces the values of
// known secret attribute keys with [REDACTED] before forwarding records to
// the underlying handler.
type redactingHandler struct {
	inner slog.Handler
}

// Enabled reports whether the underlying handler is enabled for the given level.
func (h *redactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

// Handle redacts any secret-keyed attributes in r, then forwards the record
// to the underlying handler.
func (h *redactingHandler) Handle(ctx context.Context, r slog.Record) error {
	clean := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		clean.AddAttrs(redactAttr(a))
		return true
	})
	return h.inner.Handle(ctx, clean)
}

// WithAttrs returns a new handler with the given attributes pre-attached,
// redacting any secret-keyed values.
func (h *redactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	redacted := make([]slog.Attr, len(attrs))
	for i, a := range attrs {
		redacted[i] = redactAttr(a)
	}
	return &redactingHandler{inner: h.inner.WithAttrs(redacted)}
}

// WithGroup returns a new handler scoped to the named group.
func (h *redactingHandler) WithGroup(name string) slog.Handler {
	return &redactingHandler{inner: h.inner.WithGroup(name)}
}

// redactAttr returns a copy of a with its value replaced by [REDACTED] if its
// key is a known secret key. Group attributes are recursed into.
func redactAttr(a slog.Attr) slog.Attr {
	if secretKeys[a.Key] {
		return slog.String(a.Key, redacted)
	}
	if a.Value.Kind() == slog.KindGroup {
		group := a.Value.Group()
		clean := make([]slog.Attr, len(group))
		for i, child := range group {
			clean[i] = redactAttr(child)
		}
		return slog.Group(a.Key, attrsToAny(clean)...)
	}
	return a
}

// attrsToAny converts a slice of slog.Attr to []any for use with slog.Group.
func attrsToAny(attrs []slog.Attr) []any {
	out := make([]any, len(attrs))
	for i, a := range attrs {
		out[i] = a
	}
	return out
}

// NewLogger constructs a *slog.Logger that writes structured JSON to stdout
// with a secret-redacting handler layer. level controls the minimum log level.
func NewLogger(level slog.Level) *slog.Logger {
	inner := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(&redactingHandler{inner: inner})
}

// ParseLevel converts the string log level from RuntimeConfig into a slog.Level.
// Unrecognised values default to slog.LevelInfo.
func ParseLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
