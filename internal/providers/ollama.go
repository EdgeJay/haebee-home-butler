package providers

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	ollamaapi "github.com/ollama/ollama/api"
)

// OllamaClient wraps the Ollama API client with structured logging.
type OllamaClient struct {
	baseURL string
	model   string
	logger  *slog.Logger
	client  *ollamaapi.Client
}

// NewOllamaClient creates an OllamaClient that targets baseURL and uses model
// for all Chat calls.
func NewOllamaClient(baseURL, model string, logger *slog.Logger) *OllamaClient {
	u, err := url.Parse(baseURL)
	if err != nil {
		// Fall back to default if URL is unparseable; HealthCheck will surface the issue.
		u, _ = url.Parse("http://localhost:11434")
	}
	return &OllamaClient{
		baseURL: baseURL,
		model:   model,
		logger:  logger,
		client:  ollamaapi.NewClient(u, &http.Client{Timeout: 60 * time.Second}),
	}
}

// HealthCheck verifies the Ollama instance is reachable by listing available
// models. Returns a descriptive error if the instance is not reachable.
func (o *OllamaClient) HealthCheck(ctx context.Context) error {
	_, err := o.client.List(ctx)
	if err != nil {
		o.logger.Error(fmt.Sprintf("Ollama not reachable at %s — start Ollama or set OLLAMA_BASE_URL", o.baseURL),
			slog.String("component", "providers.OllamaClient"),
			slog.String("provider", "ollama"),
			slog.String("error", err.Error()),
		)
		return fmt.Errorf("ollama not reachable at %s: %w", o.baseURL, err)
	}
	return nil
}

// Generate sends a request to Ollama with the given prompt to generate a response.
// Unlike Chat, Generate does not allow for a system prompt or message history; it's a simple one-shot generation.
// Every call is logged with latency, provider, model, and an approximate input size estimate.
func (o *OllamaClient) Generate(ctx context.Context, prompt string) (string, error) {
	start := time.Now()

	streamFalse := false
	req := &ollamaapi.GenerateRequest{
		Model:   o.model,
		Prompt:  prompt,
		Stream:  &streamFalse,
		Options: map[string]any{"temperature": 0},
	}

	var reply string
	err := o.client.Generate(ctx, req, func(resp ollamaapi.GenerateResponse) error {
		reply += resp.Response
		return nil
	})

	latency := time.Since(start)
	inputEstimate := estimateTokens("", []ollamaapi.Message{{Role: "user", Content: prompt}})

	if err != nil {
		o.logger.Error("ollama generate failed",
			slog.String("component", "providers.OllamaClient"),
			slog.String("provider", "ollama"),
			slog.String("model", o.model),
			slog.Int("input_tokens_estimate", inputEstimate),
			slog.Duration("latency", latency),
			slog.String("error", err.Error()),
		)
		return "", fmt.Errorf("ollama generate: %w", err)
	}

	o.logger.Info("ollama generate completed",
		slog.String("component", "providers.OllamaClient"),
		slog.String("provider", "ollama"),
		slog.String("model", o.model),
		slog.Int("input_tokens_estimate", inputEstimate),
		slog.Duration("latency", latency),
	)

	return reply, nil
}

// Chat sends a chat request to Ollama with the given system prompt and message
// history, returning the model's reply text. Every call is logged with latency,
// provider, model, and an approximate input size estimate.
func (o *OllamaClient) Chat(ctx context.Context, systemPrompt string, messages []ollamaapi.Message) (string, error) {
	start := time.Now()

	fullMessages := make([]ollamaapi.Message, 0, len(messages)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		fullMessages = append(fullMessages, ollamaapi.Message{
			Role:    "system",
			Content: systemPrompt,
		})
	}
	fullMessages = append(fullMessages, messages...)

	streamFalse := false
	req := &ollamaapi.ChatRequest{
		Model:    o.model,
		Messages: fullMessages,
		Stream:   &streamFalse,
		Options: map[string]any{
			"temperature": 0,
		},
	}

	var reply string
	err := o.client.Chat(ctx, req, func(resp ollamaapi.ChatResponse) error {
		reply += resp.Message.Content
		return nil
	})

	latency := time.Since(start)
	inputEstimate := estimateTokens(systemPrompt, messages)

	if err != nil {
		o.logger.Error("ollama chat failed",
			slog.String("component", "providers.OllamaClient"),
			slog.String("provider", "ollama"),
			slog.String("model", o.model),
			slog.Int("input_tokens_estimate", inputEstimate),
			slog.Duration("latency", latency),
			slog.String("error", err.Error()),
		)
		return "", fmt.Errorf("ollama chat: %w", err)
	}

	o.logger.Info("ollama chat completed",
		slog.String("component", "providers.OllamaClient"),
		slog.String("provider", "ollama"),
		slog.String("model", o.model),
		slog.Int("input_tokens_estimate", inputEstimate),
		slog.Duration("latency", latency),
	)

	o.logger.Debug("ollama chat debug agent response",
		slog.String("component", "providers.OllamaClient"),
		slog.String("provider", "ollama"),
		slog.String("model", o.model),
		slog.String("agentResponse", reply),
	)

	return reply, nil
}

// estimateTokens returns a rough token count for logging purposes (4 chars ≈ 1 token).
func estimateTokens(systemPrompt string, messages []ollamaapi.Message) int {
	total := len(systemPrompt)
	for _, m := range messages {
		total += len(m.Content)
	}
	return total / 4
}
