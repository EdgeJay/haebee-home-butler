package telegram

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
)

// telegramUpdate is the top-level Telegram Update object received via webhook.
type telegramUpdate struct {
	UpdateID int64            `json:"update_id"`
	Message  *telegramMessage `json:"message,omitempty"`
}

// telegramMessage holds the message payload within a Telegram Update.
type telegramMessage struct {
	MessageID int64         `json:"message_id"`
	From      *telegramUser `json:"from,omitempty"`
	Chat      *telegramChat `json:"chat"`
	Text      string        `json:"text,omitempty"`
	Date      int64         `json:"date"`
}

// telegramUser represents the sender of a Telegram message.
type telegramUser struct {
	ID        int64  `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name,omitempty"`
	Username  string `json:"username,omitempty"`
	IsBot     bool   `json:"is_bot"`
}

// telegramChat represents the chat a Telegram message was sent in.
type telegramChat struct {
	ID int64 `json:"id"`
}

// WebhookHandler is an http.Handler for POST /webhook/telegram.
// It validates the secret token, deduplicates updates, parses the Telegram
// Update JSON, and writes the resulting InboundMessage to the incoming channel.
// Safe for concurrent use.
type WebhookHandler struct {
	secret   string
	incoming chan<- gateway.InboundMessage
	logger   *slog.Logger

	mu   sync.Mutex
	seen map[int64]bool
}

// NewWebhookHandler constructs a WebhookHandler with the given secret token,
// incoming message channel, and logger.
func NewWebhookHandler(secret string, incoming chan<- gateway.InboundMessage, logger *slog.Logger) *WebhookHandler {
	return &WebhookHandler{
		secret:   secret,
		incoming: incoming,
		logger:   logger,
		seen:     make(map[int64]bool),
	}
}

// ServeHTTP implements http.Handler for POST /webhook/telegram.
//
// Processing order:
//  1. Validate X-Telegram-Bot-Api-Secret-Token header → HTTP 401 + warn log on mismatch.
//  2. Respond HTTP 200 immediately to prevent Telegram retry storms.
//  3. Read and parse the request body.
//  4. Deduplicate by update_id — silently discard already-seen updates.
//  5. Construct InboundMessage and write to incoming channel (non-blocking).
func (h *WebhookHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const component = "telegram.WebhookHandler"

	// Step 1: Validate secret token header.
	receivedSecret := r.Header.Get("X-Telegram-Bot-Api-Secret-Token")
	if receivedSecret != h.secret {
		h.logger.Warn("webhook secret token mismatch",
			slog.String("component", component),
			slog.String("remote_addr", r.RemoteAddr),
		)
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}

	// Step 2: Respond HTTP 200 immediately before any further processing.
	w.WriteHeader(http.StatusOK)

	// Step 3: Read and parse request body.
	body, err := io.ReadAll(r.Body)
	if err != nil {
		h.logger.Warn("webhook: failed to read request body",
			slog.String("component", component),
			slog.String("error", err.Error()),
		)
		return
	}

	var update telegramUpdate
	if err := json.Unmarshal(body, &update); err != nil {
		h.logger.Warn("webhook: failed to parse Telegram Update JSON",
			slog.String("component", component),
			slog.String("error", err.Error()),
		)
		return
	}

	// Step 4: Deduplicate by update_id.
	h.mu.Lock()
	if h.seen[update.UpdateID] {
		h.mu.Unlock()
		h.logger.Debug("webhook: duplicate update_id discarded",
			slog.String("component", component),
			slog.Int64("update_id", update.UpdateID),
		)
		return
	}
	h.seen[update.UpdateID] = true
	h.mu.Unlock()

	// Step 5: Build InboundMessage from the update.
	msg, err := buildInboundMessage(update, body)
	if err != nil {
		h.logger.Warn("webhook: could not build InboundMessage",
			slog.String("component", component),
			slog.Int64("update_id", update.UpdateID),
			slog.String("error", err.Error()),
		)
		return
	}

	// Write to incoming channel non-blocking; drop if full and log.
	select {
	case h.incoming <- msg:
		h.logger.Debug("webhook: InboundMessage queued",
			slog.String("component", component),
			slog.Int64("update_id", update.UpdateID),
			slog.String("sender_id", msg.SenderID),
		)
	default:
		h.logger.Warn("webhook: incoming channel full, message dropped",
			slog.String("component", component),
			slog.Int64("update_id", update.UpdateID),
			slog.String("sender_id", msg.SenderID),
		)
	}
}

// buildInboundMessage converts a parsed telegramUpdate into a gateway.InboundMessage.
// Returns an error if the update does not contain a usable message (e.g. no sender).
func buildInboundMessage(update telegramUpdate, raw []byte) (gateway.InboundMessage, error) {
	if update.Message == nil {
		return gateway.InboundMessage{}, fmt.Errorf("update %d has no message field", update.UpdateID)
	}
	if update.Message.From == nil {
		return gateway.InboundMessage{}, fmt.Errorf("update %d message has no from field", update.UpdateID)
	}

	senderID := fmt.Sprintf("%d", update.Message.From.ID)
	if senderID == "" || senderID == "0" {
		return gateway.InboundMessage{}, fmt.Errorf("update %d: sender ID is zero or empty", update.UpdateID)
	}

	senderName := update.Message.From.FirstName
	if update.Message.From.LastName != "" {
		senderName += " " + update.Message.From.LastName
	}

	msgType := gateway.MessageTypeText
	if update.Message.Text == "" {
		msgType = gateway.MessageTypeUnsupported
	}

	return gateway.InboundMessage{
		ID:          fmt.Sprintf("%d", update.UpdateID),
		ChannelType: config.ChannelTelegram,
		SenderID:    senderID,
		SenderName:  senderName,
		Text:        update.Message.Text,
		MessageType: msgType,
		ReceivedAt:  time.Now(),
		RawPayload:  raw,
	}, nil
}
