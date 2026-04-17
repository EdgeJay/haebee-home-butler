package telegram

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
)

// Compile-time interface enforcement.
var _ gateway.ChannelAdapter = (*TelegramAdapter)(nil)
var _ gateway.HealthDetailer = (*TelegramAdapter)(nil)

const (
	// reconnectInterval is how often the background loop re-registers the webhook
	// to detect and recover from silent failures.
	reconnectInterval = 30 * time.Minute

	// backoffInitial is the initial retry delay after a failed re-registration.
	backoffInitial = time.Second

	// backoffMax caps the exponential backoff delay.
	backoffMax = 60 * time.Second
)

// TelegramAdapter implements gateway.ChannelAdapter for Telegram webhooks.
// Safe for concurrent use.
type TelegramAdapter struct {
	token          string
	webhookBaseURL string
	webhookSecret  string
	client         *Client
	logger         *slog.Logger

	mu                  sync.RWMutex
	webhookRegistered   bool
	webhookRegisteredAt time.Time
}

// NewTelegramAdapter constructs a TelegramAdapter from the given credentials.
func NewTelegramAdapter(token, webhookBaseURL, webhookSecret string, logger *slog.Logger) *TelegramAdapter {
	return &TelegramAdapter{
		token:          token,
		webhookBaseURL: webhookBaseURL,
		webhookSecret:  webhookSecret,
		client:         NewClient(logger),
		logger:         logger,
	}
}

// RegisterRoutes registers POST /webhook/telegram on the provided mux.
// The webhook handler from webhook.go validates the secret token, deduplicates,
// parses updates, and writes InboundMessages to incoming.
func (a *TelegramAdapter) RegisterRoutes(mux *http.ServeMux, incoming chan<- gateway.InboundMessage) {
	handler := NewWebhookHandler(a.webhookSecret, incoming, a.logger)
	mux.Handle("POST /webhook/telegram", handler)
}

// Start registers the webhook URL with the Telegram Bot API.
// Returns a non-nil error if Telegram responds with ok: false on the initial attempt.
// After successful registration, a background goroutine periodically re-registers
// the webhook and retries with exponential backoff on failure until ctx is cancelled.
// Blocks until ctx is cancelled after successful registration.
func (a *TelegramAdapter) Start(ctx context.Context) error {
	const component = "telegram.TelegramAdapter"

	webhookURL := fmt.Sprintf("%s/webhook/telegram", a.webhookBaseURL)

	a.logger.Info("registering Telegram webhook",
		slog.String("component", component),
		slog.String("webhook_url", webhookURL),
	)

	if err := a.client.SetWebhook(a.token, webhookURL, a.webhookSecret); err != nil {
		a.logger.Error("failed to register Telegram webhook",
			slog.String("component", component),
			slog.String("error", err.Error()),
		)
		return fmt.Errorf("telegram adapter: Start: %w", err)
	}

	a.mu.Lock()
	a.webhookRegistered = true
	a.webhookRegisteredAt = time.Now()
	a.mu.Unlock()

	a.logger.Info("Telegram webhook registered successfully",
		slog.String("component", component),
		slog.String("webhook_url", webhookURL),
	)

	go a.reconnectLoop(ctx, webhookURL)

	<-ctx.Done()
	return nil
}

// reconnectLoop periodically re-registers the Telegram webhook to recover from
// silent failures. On re-registration failure it retries with exponential backoff
// (initial 1 s, doubling each attempt, capped at 60 s) until ctx is cancelled.
// Each failed attempt is logged with its attempt count and backoff duration.
func (a *TelegramAdapter) reconnectLoop(ctx context.Context, webhookURL string) {
	const component = "telegram.TelegramAdapter.reconnectLoop"

	ticker := time.NewTicker(reconnectInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := a.client.SetWebhook(a.token, webhookURL, a.webhookSecret); err == nil {
				a.mu.Lock()
				a.webhookRegistered = true
				a.webhookRegisteredAt = time.Now()
				a.mu.Unlock()

				a.logger.Info("Telegram webhook re-registered successfully",
					slog.String("component", component),
					slog.String("webhook_url", webhookURL),
				)
				continue
			}

			// Re-registration failed — mark unhealthy and enter backoff retry loop.
			a.mu.Lock()
			a.webhookRegistered = false
			a.mu.Unlock()

			backoff := backoffInitial
			for attempt := 1; ; attempt++ {
				a.logger.Warn("Telegram webhook re-registration failed, retrying with backoff",
					slog.String("component", component),
					slog.String("webhook_url", webhookURL),
					slog.Int("attempt", attempt),
					slog.Duration("backoff", backoff),
				)

				select {
				case <-ctx.Done():
					return
				case <-time.After(backoff):
				}

				if err := a.client.SetWebhook(a.token, webhookURL, a.webhookSecret); err == nil {
					a.mu.Lock()
					a.webhookRegistered = true
					a.webhookRegisteredAt = time.Now()
					a.mu.Unlock()

					a.logger.Info("Telegram webhook re-registered successfully after retry",
						slog.String("component", component),
						slog.String("webhook_url", webhookURL),
						slog.Int("attempt", attempt),
					)
					break
				}

				backoff *= 2
				if backoff > backoffMax {
					backoff = backoffMax
				}
			}
		}
	}
}

// Send delivers a response to the specified senderID via the Telegram Bot API.
// Logs a warning on send failure but does not return an error.
func (a *TelegramAdapter) Send(ctx context.Context, senderID string, response gateway.Response) error {
	return a.client.SendMessage(a.token, senderID, response.Text)
}

// ChannelType returns the stable identifier for this channel.
func (a *TelegramAdapter) ChannelType() config.ChannelType {
	return config.ChannelTelegram
}

// Healthy reports whether the webhook was successfully registered.
// Reads cached state; makes no network calls.
func (a *TelegramAdapter) Healthy() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.webhookRegistered
}

// HealthDetail implements gateway.HealthDetailer. Returns the webhook registration
// timestamp when healthy, or an error description when unhealthy.
// Reads cached state; makes no network calls.
func (a *TelegramAdapter) HealthDetail() gateway.AdapterHealthDetail {
	a.mu.RLock()
	registered := a.webhookRegistered
	registeredAt := a.webhookRegisteredAt
	a.mu.RUnlock()

	if registered {
		return gateway.AdapterHealthDetail{RegisteredAt: registeredAt}
	}
	return gateway.AdapterHealthDetail{Err: "webhook not registered with Telegram"}
}

// WithAPIBaseURL overrides the Telegram Bot API base URL used by the adapter's
// HTTP client. Intended for use in tests to point the adapter at a fake server.
func (a *TelegramAdapter) WithAPIBaseURL(url string) {
	a.client.baseURL = url
}
