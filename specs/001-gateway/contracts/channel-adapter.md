# Contract: ChannelAdapter Interface

**Package**: `internal/gateway`
**File**: `internal/gateway/adapter.go`
**Date**: 2026-04-05 (revised 2026-04-05 — RegisterRoutes added; webhook replaces long-poll)

---

## Purpose

`ChannelAdapter` is the pluggable boundary between the gateway router and a specific messaging channel. Each channel type (Telegram, future: Discord, Slack, etc.) implements this interface. The gateway interacts only with this interface — never with channel-specific types.

---

## Interface Definition

```go
// ChannelAdapter connects the gateway to a single messaging channel.
// Implementations must be safe for concurrent use.
type ChannelAdapter interface {
    // RegisterRoutes registers any HTTP routes this adapter needs on the gateway mux.
    // Called once during gateway setup, before Start. Webhook-based adapters register
    // their inbound endpoint here. Polling-based adapters implement this as a no-op.
    RegisterRoutes(mux *http.ServeMux, incoming chan<- InboundMessage)

    // Start performs any connection setup (e.g., registering a webhook URL with the
    // channel provider) and then blocks until ctx is cancelled or a fatal error occurs.
    // Returns a non-nil error only on fatal startup failure.
    Start(ctx context.Context) error

    // Send delivers a response to the specified sender on this channel.
    // Must not block the caller for more than the configured send timeout.
    Send(ctx context.Context, senderID string, response Response) error

    // ChannelType returns a stable identifier for this channel (e.g., "telegram").
    // Used for session keying and log labelling.
    ChannelType() string

    // Healthy reports whether the adapter has functioning channel connectivity.
    // Called by the /health handler. Must not make a network call.
    Healthy() bool
}
```

---

## Behaviour Contracts

| Method | Guarantee |
|--------|-----------|
| `RegisterRoutes` | Called exactly once before `Start`. The provided `incoming` channel is the same one passed to the gateway router. Must not block. |
| `RegisterRoutes` | The webhook handler registered here MUST respond HTTP 200 to Telegram before dispatching to `incoming` to prevent retry storms. |
| `RegisterRoutes` | Each `InboundMessage` written to `incoming` must have a unique `ID`. Duplicate update IDs must be detected via an in-memory set and discarded (HTTP 200 returned but not dispatched). |
| `RegisterRoutes` | Every inbound POST MUST validate the `X-Telegram-Bot-Api-Secret-Token` header. Requests with absent or incorrect tokens are rejected HTTP 401 and logged. |
| `Start` | Performs webhook URL registration with the channel provider (e.g., Telegram `setWebhook`). Fails fast with a non-nil error if registration cannot be confirmed within the startup timeout. |
| `Start` | Blocks until `ctx` is cancelled after successful setup. |
| `Send` | Non-blocking from the caller's perspective. Internal send failures must be logged but must not panic. |
| `ChannelType` | Pure; returns the same value for the lifetime of the adapter instance. |
| `Healthy` | Non-blocking; reads cached state. Returns `false` if the last webhook registration check failed or if `Start` has not yet succeeded. |

---

## Compile-Time Enforcement

Each adapter implementation must include:

```go
var _ gateway.ChannelAdapter = (*TelegramAdapter)(nil)
```

This ensures the interface is satisfied at compile time and surfaces breakage immediately.

---

## Telegram Implementation Notes

- `ChannelType()` returns `"telegram"`
- `RegisterRoutes` registers `POST /webhook/telegram` on the provided mux. The handler:
  1. Reads and validates `X-Telegram-Bot-Api-Secret-Token` header → HTTP 401 on mismatch
  2. Responds HTTP 200 immediately (before any further processing)
  3. Checks `update_id` deduplication set → discards silently if seen before
  4. Parses the Telegram Update JSON → constructs `InboundMessage` → writes to `incoming`
- `Start` calls `POST https://api.telegram.org/bot{token}/setWebhook` with:
  - `url`: `{WebhookBaseURL}/webhook/telegram`
  - `secret_token`: 32-characters long random alphanumeric string generated at start of butler app
  - `allowed_updates`: `["message"]`
  Returns error if Telegram responds with `ok: false`.
- `Healthy` returns `true` if `Start` has successfully completed webhook registration
  and no subsequent registration check has failed.
- `Send` calls `POST https://api.telegram.org/bot{token}/sendMessage` with `chat_id`
  and `text`. Logs a warning on non-2xx response without panicking.
