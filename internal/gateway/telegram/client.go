package telegram

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
)

// Client is an HTTP client for the Telegram Bot API.
// It never logs the bot token value.
type Client struct {
	httpClient *http.Client
	logger     *slog.Logger
	// baseURL is the Telegram Bot API base URL; overridable for testing.
	baseURL string
}

// NewClient constructs a Client using the standard http.Client and the provided logger.
func NewClient(logger *slog.Logger) *Client {
	return &Client{
		httpClient: &http.Client{},
		logger:     logger,
		baseURL:    "https://api.telegram.org",
	}
}

// setWebhookRequest is the JSON body sent to the Telegram setWebhook endpoint.
type setWebhookRequest struct {
	URL            string   `json:"url"`
	SecretToken    string   `json:"secret_token"`
	AllowedUpdates []string `json:"allowed_updates"`
}

// telegramResponse is the common envelope returned by the Telegram Bot API.
type telegramResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description,omitempty"`
}

// sendMessageRequest is the JSON body sent to the Telegram sendMessage endpoint.
type sendMessageRequest struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

// SetWebhook registers the given webhookURL with the Telegram Bot API using token
// and secret as the X-Telegram-Bot-Api-Secret-Token value. Returns an error if
// Telegram responds with ok: false or if the HTTP request fails.
// The token is never included in log output.
func (c *Client) SetWebhook(token, webhookURL, secret string) error {
	body := setWebhookRequest{
		URL:            webhookURL,
		SecretToken:    secret,
		AllowedUpdates: []string{"message"},
	}

	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("telegram client: marshal setWebhook body: %w", err)
	}

	endpoint := fmt.Sprintf("%s/bot[token]/setWebhook", c.baseURL)
	realEndpoint := fmt.Sprintf("%s/bot%s/setWebhook", c.baseURL, token)

	resp, err := c.httpClient.Post(realEndpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("telegram client: POST setWebhook: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.logger.Warn("telegram client: setWebhook non-2xx response",
			slog.String("endpoint", endpoint),
			slog.Int("status_code", resp.StatusCode),
		)
		return fmt.Errorf("telegram client: setWebhook returned status %d", resp.StatusCode)
	}

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("telegram client: read setWebhook response: %w", err)
	}

	var tgResp telegramResponse
	if err := json.Unmarshal(respBody, &tgResp); err != nil {
		return fmt.Errorf("telegram client: unmarshal setWebhook response: %w", err)
	}

	if !tgResp.OK {
		return fmt.Errorf("telegram client: setWebhook ok=false: %s", tgResp.Description)
	}

	return nil
}

// SendMessage sends a text message to the given chatID via the Telegram Bot API.
// Logs a warning on non-2xx HTTP responses but does not return an error in that case.
// The token is never included in log output.
func (c *Client) SendMessage(token, chatID, text string) error {
	body := sendMessageRequest{
		ChatID: chatID,
		Text:   text,
	}

	data, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("telegram client: marshal sendMessage body: %w", err)
	}

	endpoint := fmt.Sprintf("%s/bot[token]/sendMessage", c.baseURL)
	realEndpoint := fmt.Sprintf("%s/bot%s/sendMessage", c.baseURL, token)

	resp, err := c.httpClient.Post(realEndpoint, "application/json", bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("telegram client: POST sendMessage: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		c.logger.Warn("telegram client: sendMessage non-2xx response",
			slog.String("endpoint", endpoint),
			slog.String("chat_id", chatID),
			slog.Int("status_code", resp.StatusCode),
		)
	}

	return nil
}
