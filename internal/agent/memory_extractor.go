package agent

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	ollamaapi "github.com/ollama/ollama/api"

	"github.com/EdgeJay/haebee-home-butler/internal/memory"
)

const durableFactExtractionPrompt = `You are a memory recorder. Given the following user-assistant exchange, extract any new,
durable facts about the user (e.g., preferred name, preferences, habits, schedule).
Return ONLY a Markdown bullet list of concise facts (one fact per bullet).
If no new facts were learned, return an empty response.
Do not include conversational filler, greetings, or task results.`

const sessionSummaryPrompt = `You are a session summariser. Given the following conversation history, write a concise
Markdown bullet list (1 to 5 bullets) summarising the key facts or decisions from this
session. Focus on what is useful to remember for future sessions.
Return ONLY bullet points. Do not include headings or explanations.`

// MemoryExtractor makes secondary LLM calls after each exchange to extract
// Durable Facts and session summaries. It runs in background goroutines and
// must never panic.
type MemoryExtractor struct {
	client                 ollamaChatClient
	memStore               *memory.UserMemoryStore
	historyStore           *memory.ChatHistoryStore
	logger                 *slog.Logger
	summaryWrittenSessions sync.Map // keyed by sessionID; value struct{}
}

// NewMemoryExtractor constructs a MemoryExtractor. It shares the same
// ollamaChatClient and stores used by OllamaAgentLoop.
func NewMemoryExtractor(
	client ollamaChatClient,
	memStore *memory.UserMemoryStore,
	historyStore *memory.ChatHistoryStore,
	logger *slog.Logger,
) *MemoryExtractor {
	return &MemoryExtractor{
		client:       client,
		memStore:     memStore,
		historyStore: historyStore,
		logger:       logger,
	}
}

// ExtractAndPersist runs Steps 1–2 of the memory extraction pipeline:
//  1. Calls the LLM to extract Durable Facts from the exchange.
//  2. Persists any extracted facts to the user's permanent memory file.
//
// Steps 3–5 (session summary) are implemented in T021.
// This method must never panic; all errors are logged and swallowed.
func (e *MemoryExtractor) ExtractAndPersist(
	ctx context.Context,
	channelType string,
	senderID string,
	sessionID string,
	userMsg string,
	agentReply string,
) {
	e.logger.Debug("memory extractor started",
		slog.String("component", "agent.MemoryExtractor"),
		slog.String("session_id", sessionID),
		slog.String("user_id", senderID),
		slog.String("action", "extract_and_persist"),
	)

	// Step 1 — Fact extraction.
	exchangeText := fmt.Sprintf("User: %s\nAssistant: %s", userMsg, agentReply)
	messages := []ollamaapi.Message{
		{Role: "user", Content: exchangeText},
	}
	raw, err := e.client.Chat(ctx, durableFactExtractionPrompt, messages)
	if err != nil {
		e.logger.Error("fact extraction LLM call failed",
			slog.String("component", "agent.MemoryExtractor"),
			slog.String("session_id", sessionID),
			slog.String("user_id", senderID),
			slog.String("action", "extraction_failed"),
			slog.String("error", err.Error()),
		)
		return
	}

	facts := parseBulletFacts(raw)
	if len(facts) == 0 {
		e.logger.Debug("no durable facts extracted",
			slog.String("component", "agent.MemoryExtractor"),
			slog.String("session_id", sessionID),
			slog.String("user_id", senderID),
			slog.String("action", "no_facts_extracted"),
		)
		return
	}

	// Step 2 — Write facts.
	if err := e.memStore.AppendFacts(channelType, senderID, facts); err != nil {
		e.logger.Error("failed to write durable facts",
			slog.String("component", "agent.MemoryExtractor"),
			slog.String("session_id", sessionID),
			slog.String("user_id", senderID),
			slog.String("action", "write_failed"),
			slog.String("error", err.Error()),
		)
		return
	}

	e.logger.Info("durable facts written",
		slog.String("component", "agent.MemoryExtractor"),
		slog.String("session_id", sessionID),
		slog.String("user_id", senderID),
		slog.String("action", "facts_written"),
		slog.Int("fact_count", len(facts)),
	)
}

// parseBulletFacts parses a Markdown bullet list into DurableFact values.
// Each line starting with "- " or "* " becomes one fact dated today.
// Lines that are blank or non-bullet are skipped.
func parseBulletFacts(raw string) []memory.DurableFact {
	today := time.Now().Format("2006-01-02")
	var facts []memory.DurableFact
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		var content string
		switch {
		case strings.HasPrefix(line, "- "):
			content = strings.TrimSpace(line[2:])
		case strings.HasPrefix(line, "* "):
			content = strings.TrimSpace(line[2:])
		default:
			continue
		}
		if content != "" {
			facts = append(facts, memory.DurableFact{Date: today, Content: content})
		}
	}
	return facts
}
