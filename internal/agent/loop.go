package agent

import (
	"context"
	"log/slog"

	ollamaapi "github.com/ollama/ollama/api"

	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
	"github.com/EdgeJay/haebee-home-butler/internal/memory"
	"github.com/EdgeJay/haebee-home-butler/internal/providers"
)

// OllamaAgentLoop implements gateway.AgentLoop using a local Ollama instance.
// It is safe for concurrent use.
type OllamaAgentLoop struct {
	cfg    memory.WorkspaceConfig
	client *providers.OllamaClient
	logger *slog.Logger
}

// NewOllamaAgentLoop constructs an OllamaAgentLoop with the given workspace
// configuration, Ollama client, and logger.
func NewOllamaAgentLoop(cfg memory.WorkspaceConfig, client *providers.OllamaClient, logger *slog.Logger) *OllamaAgentLoop {
	return &OllamaAgentLoop{cfg: cfg, client: client, logger: logger}
}

// Dispatch assembles the system prompt and message history from the workspace
// configuration, calls the Ollama client, and returns the agent's reply.
func (o *OllamaAgentLoop) Dispatch(ctx context.Context, msg gateway.AuthenticatedMessage) (gateway.Response, error) {
	o.logger.Info("agent dispatch",
		slog.String("component", "agent.OllamaAgentLoop"),
		slog.String("session_id", msg.SessionID),
		slog.String("user_id", msg.SenderID),
	)

	systemPrompt := o.cfg.Soul.AssembleSystemPrompt(o.cfg.Identity)
	systemPrompt = systemPrompt + "\n\n" + o.cfg.Procedures.AssembleSystemBlock()

	var messages []ollamaapi.Message
	messages = append(messages, ollamaapi.Message{
		Role:    "user",
		Content: msg.Text,
	})

	o.logger.Debug("system prompt and messages assembled",
		slog.String("component", "agent.OllamaAgentLoop"),
		slog.String("session_id", msg.SessionID),
		slog.String("user_id", msg.SenderID),
		slog.String("system_prompt", systemPrompt),
		slog.Any("messages", messages),
	)

	reply, err := o.client.Chat(ctx, systemPrompt, messages)
	if err != nil {
		o.logger.Error("agent dispatch failed",
			slog.String("component", "agent.OllamaAgentLoop"),
			slog.String("session_id", msg.SessionID),
			slog.String("user_id", msg.SenderID),
			slog.String("error", err.Error()),
		)
		return gateway.Response{}, err
	}

	return gateway.Response{Text: reply, SessionID: msg.SessionID}, nil
}

// compile-time enforcement that OllamaAgentLoop satisfies gateway.AgentLoop.
var _ gateway.AgentLoop = (*OllamaAgentLoop)(nil)
