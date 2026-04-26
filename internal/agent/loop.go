package agent

import (
	"context"
	"log/slog"

	ollamaapi "github.com/ollama/ollama/api"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/gateway"
	"github.com/EdgeJay/haebee-home-butler/internal/memory"
	"github.com/EdgeJay/haebee-home-butler/internal/providers"
)

// ollamaChatClient is the subset of providers.OllamaClient used by OllamaAgentLoop.
// Defined as an interface to allow test doubles.
type ollamaChatClient interface {
	Chat(ctx context.Context, systemPrompt string, messages []ollamaapi.Message) (string, error)
	Generate(ctx context.Context, prompt string) (string, error)
}

// OllamaAgentLoop implements gateway.AgentLoop using a local Ollama instance.
// It is safe for concurrent use.
type OllamaAgentLoop struct {
	cfg          memory.WorkspaceConfig
	runtimeCfg   config.RuntimeConfig
	client       ollamaChatClient
	historyStore *memory.ChatHistoryStore
	memStore     *memory.UserMemoryStore
	memExtractor *MemoryExtractor
	logger       *slog.Logger
}

// NewOllamaAgentLoop constructs an OllamaAgentLoop with the given workspace
// configuration, Ollama client, history store, memory store, and logger.
// A MemoryExtractor is constructed internally from the provided stores.
func NewOllamaAgentLoop(
	cfg memory.WorkspaceConfig,
	runtimeCfg config.RuntimeConfig,
	client *providers.OllamaClient,
	historyStore *memory.ChatHistoryStore,
	memStore *memory.UserMemoryStore,
	logger *slog.Logger,
) *OllamaAgentLoop {
	return &OllamaAgentLoop{
		cfg:          cfg,
		runtimeCfg:   runtimeCfg,
		client:       client,
		historyStore: historyStore,
		memStore:     memStore,
		memExtractor: NewMemoryExtractor(client, memStore, historyStore, logger),
		logger:       logger,
	}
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
	systemPrompt = systemPrompt + "\n\n" + o.cfg.Procedures.AssembleSystemPrompt()

	if o.runtimeCfg.AutoInjectUserName {
		systemPrompt = systemPrompt + "\n\n## User Identity\n\nThe user's name is " + msg.UserProfile.DisplayName +
			". Address them as " + msg.UserProfile.DisplayName + " throughout this conversation unless they specify otherwise."
	} else if o.memStore != nil {
		preferredName := o.memStore.ReadPreferredName(string(msg.ChannelType), msg.SenderID)
		o.logger.Debug("preferred name lookup",
			slog.String("component", "agent.OllamaAgentLoop"),
			slog.String("session_id", msg.SessionID),
			slog.String("user_id", msg.SenderID),
			slog.Bool("name_found", preferredName != ""),
		)
		if preferredName != "" {
			systemPrompt = systemPrompt + "\n\n## User Identity\n\nThe user's preferred name is " + preferredName +
				". Address them as " + preferredName + " throughout this conversation."
		} else {
			systemPrompt = systemPrompt + "\n\n## User Identity\n\nYou do not yet know this user's preferred name. " +
				"Ask them immediately what they would like to be called. " +
				"Do not ask more than once per session."
		}

		if facts := o.memStore.ReadFacts(string(msg.ChannelType), msg.SenderID); facts != "" {
			systemPrompt = systemPrompt + "\n\n## User Memory\n\n" + facts +
				"\n\nDo not re-ask for any information the user has already confirmed in this conversation — it is visible in the chat history above. " +
				"When referencing facts from the User Memory section, mention them naturally in at most one sentence per response; do not recite the memory file verbatim."
		}
	}

	history := o.historyStore.Get(msg.SessionID)
	messages := make([]ollamaapi.Message, 0, len(history)+1)
	for _, turn := range history {
		messages = append(messages, ollamaapi.Message{Role: turn.Role, Content: turn.Content})
	}
	messages = append(messages, ollamaapi.Message{Role: "user", Content: msg.Text})

	// determine if chat was initiated by user or agent (e.g. via standoff) and log accordingly
	var userInitiated bool
	if len(history) == 0 {
		userInitiated = true
		o.logger.Info("initiating new chat session",
			slog.String("component", "agent.OllamaAgentLoop"),
			slog.String("session_id", msg.SessionID),
			slog.String("user_id", msg.SenderID),
			slog.String("channel_type", string(msg.ChannelType)),
		)
	}

	o.logger.Debug("system prompt and messages assembled",
		slog.String("component", "agent.OllamaAgentLoop"),
		slog.String("session_id", msg.SessionID),
		slog.String("user_id", msg.SenderID),
		slog.String("system_prompt", systemPrompt),
		slog.Any("messages", messages),
		slog.Int("history_turns", len(history)),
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

	o.historyStore.Append(msg.SessionID, msg.Text, reply)

	// if new chat is initiated user, hold off memory extraction and persistence until after a successful response from the agent,
	// to build up sufficient info collected from messages between user and assistant,
	// to avoid extracting from failed or incomplete agent runs.
	if o.memExtractor != nil && !userInitiated {
		go o.memExtractor.ExtractAndPersist(ctx, string(msg.ChannelType), msg.SenderID, msg.SessionID, msg.Text, reply)
	}

	return gateway.Response{Text: reply, SessionID: msg.SessionID}, nil
}

// compile-time enforcement that OllamaAgentLoop satisfies gateway.AgentLoop.
var _ gateway.AgentLoop = (*OllamaAgentLoop)(nil)
