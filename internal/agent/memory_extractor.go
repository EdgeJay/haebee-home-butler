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

const durableFactExtractionPrompt = `You are a memory recorder.
Given the following exchange between the user and the assistant extract any new, durable facts about 
the user (e.g., preferred name, preferences, habits, schedule).
Return ONLY a Markdown bullet list of concise facts (one fact per bullet).
If no new facts were learned, return an empty response.

## Hard rules

- If the user mentions a preferred name or nickname, extract it as a fact with the phrase starting with "The user's preferred name is X", "The user wants to be called X", or "The user likes to be called X". This allows the agent to learn how the user wants to be addressed.
- Do not make assumptions about pronouns and do not use "they" to avoid confusion with the preferred name itself.
- Until the user provides a preferred name, do not use any name or pronoun to refer to the user in the facts. Use phrases like "the user" instead.
- Only extract facts that are explicitly stated in the exchange. Do not infer or assume anything not directly supported by the text.
- Do not infer feelings, emotions, or subjective states. Only concrete facts about the user's identity, preferences, habits, schedule, etc.
- Each fact must be about the user, not about the assistant or general information.
- Return facts as concise bullet points.
- If the bullet point need to refer to the user, strictly use "the user" rather than a name or "You", "He" or "She", to avoid confusion with the preferred name fact. This applies to all facts about the user.
- If the bullet point need to refer to the assistant, strictly use "the assistant" rather than "I", to avoid confusion with the preferred name fact. This applies to all facts about the assistant.
- Do not include any explanations, commentary, or non-fact information. Return ONLY the bullet list.
- Do not include any conversational filler, greetings, or task results.
- Do not record absence of information. Only record positive, confirmed facts. Do not write bullets like "there is no mention of X" or "no information about Y was provided".`

const durableFactExtractionTemplate = `The following is a conversation between a user and an assistant represented by the sections "### User" and "### Assistant".

Rules:
- Extract any new, durable facts about the user that are explicitly stated in this exchange.
- Return ONLY a Markdown bullet list of concise facts (one fact per bullet).
- If no new facts were learned, return an empty response.

---

## Conversation

### User

%s

### Assistant

%s

---

Now extract durable facts about the user from this exchange, following the rules described above.
`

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

// ExtractAndPersist runs the full memory extraction pipeline after a successful
// exchange. Steps 1–2 handle durable fact persistence; Steps 3–5 handle the
// session summary when the turn count exceeds the configured threshold.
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
		slog.String("userMsg", userMsg),
		slog.String("agentReply", agentReply),
		slog.String("extractionText", fmt.Sprintf(durableFactExtractionTemplate, userMsg, agentReply)),
	)

	// Step 1 — Fact extraction LLM call.
	raw, err := e.client.Chat(ctx, durableFactExtractionPrompt, []ollamaapi.Message{
		{Role: "user", Content: fmt.Sprintf(durableFactExtractionTemplate, userMsg, agentReply)},
	})
	if err != nil {
		e.logger.Error("fact extraction LLM call failed",
			slog.String("component", "agent.MemoryExtractor"),
			slog.String("session_id", sessionID),
			slog.String("user_id", senderID),
			slog.String("action", "extraction_failed"),
			slog.String("error", err.Error()),
		)
		return // LLM is unavailable; skip summary extraction too
	}

	e.logger.Debug("fact extract raw text",
		slog.String("component", "agent.MemoryExtractor"),
		slog.String("session_id", sessionID),
		slog.String("user_id", senderID),
		slog.String("action", "fact_extracted"),
		slog.String("raw_text", raw),
	)

	// Step 2 — Write facts (errors logged, do not block summary step).
	facts := parseBulletFacts(raw)
	if len(facts) == 0 {
		e.logger.Debug("no durable facts extracted",
			slog.String("component", "agent.MemoryExtractor"),
			slog.String("session_id", sessionID),
			slog.String("user_id", senderID),
			slog.String("action", "no_facts_extracted"),
		)
	} else {
		if err := e.memStore.AppendFacts(channelType, senderID, facts); err != nil {
			e.logger.Error("failed to write durable facts",
				slog.String("component", "agent.MemoryExtractor"),
				slog.String("session_id", sessionID),
				slog.String("user_id", senderID),
				slog.String("action", "write_failed"),
				slog.String("error", err.Error()),
			)
		} else {
			e.logger.Info("durable facts written",
				slog.String("component", "agent.MemoryExtractor"),
				slog.String("session_id", sessionID),
				slog.String("user_id", senderID),
				slog.String("action", "facts_written"),
				slog.Int("fact_count", len(facts)),
			)
		}
	}

	// Step 2a — Preferred-name detection: scan extracted facts for a name
	// phrase and persist it when none is yet stored for this user.
	if detected := extractNameFromFacts(facts); detected != "" {
		if e.memStore.ReadPreferredName(channelType, senderID) == "" {
			if err := e.memStore.WritePreferredName(channelType, senderID, detected); err != nil {
				e.logger.Error("failed to save preferred name",
					slog.String("component", "agent.MemoryExtractor"),
					slog.String("session_id", sessionID),
					slog.String("user_id", senderID),
					slog.String("error", err.Error()),
				)
			} else {
				e.logger.Info("preferred name saved",
					slog.String("component", "agent.MemoryExtractor"),
					slog.String("session_id", sessionID),
					slog.String("user_id", senderID),
					slog.String("name", detected),
				)
			}
		}
	}

	// Step 3 — Summary threshold check.
	turns := e.historyStore.Get(sessionID)
	if len(turns) <= e.memStore.SummaryThreshold() {
		return
	}
	if _, alreadyDone := e.summaryWrittenSessions.Load(sessionID); alreadyDone {
		return
	}

	// Step 4 — Summary extraction LLM call.
	historyMsgs := make([]ollamaapi.Message, 0, len(turns))
	for _, t := range turns {
		historyMsgs = append(historyMsgs, ollamaapi.Message{Role: t.Role, Content: t.Content})
	}
	rawSummary, err := e.client.Chat(ctx, sessionSummaryPrompt, historyMsgs)
	if err != nil {
		e.logger.Error("summary extraction LLM call failed",
			slog.String("component", "agent.MemoryExtractor"),
			slog.String("session_id", sessionID),
			slog.String("user_id", senderID),
			slog.String("action", "extraction_failed"),
			slog.String("error", err.Error()),
		)
		return
	}

	bullets := parseBulletStrings(rawSummary)
	if len(bullets) == 0 {
		return
	}

	// Step 5 — Write daily summary.
	summary := memory.SessionSummary{
		Time:    time.Now().Format("15:04"),
		Bullets: bullets,
	}
	if err := e.memStore.AppendDailySummary(channelType, senderID, summary); err != nil {
		e.logger.Error("failed to write daily summary",
			slog.String("component", "agent.MemoryExtractor"),
			slog.String("session_id", sessionID),
			slog.String("user_id", senderID),
			slog.String("action", "write_failed"),
			slog.String("error", err.Error()),
		)
		return
	}

	e.summaryWrittenSessions.Store(sessionID, struct{}{})
	e.logger.Info("daily summary written",
		slog.String("component", "agent.MemoryExtractor"),
		slog.String("session_id", sessionID),
		slog.String("user_id", senderID),
		slog.String("action", "daily_summary_written"),
	)
}

// extractNameFromFacts scans a slice of durable facts for a preferred-name
// indicator and returns the first detected name. It searches each fact's
// Content field (case-insensitively) for known name-indicating phrases and
// returns the text that follows the matched phrase, trimmed and validated.
// Returns an empty string if no name is found or all candidates are invalid.
func extractNameFromFacts(facts []memory.DurableFact) string {
	const maxLen = 100
	prefixes := []string{
		"user's preferred name is ",
		"the user's preferred name is ",
		"the user wants to be called ",
		"the user likes to be called ",
	}
	for _, fact := range facts {
		content := strings.TrimSpace(fact.Content)
		lower := strings.ToLower(content)
		for _, prefix := range prefixes {
			idx := strings.Index(lower, prefix)
			if idx < 0 {
				continue
			}
			// Extract the name portion from the original-case content.
			candidate := strings.TrimSpace(content[idx+len(prefix):])
			// Strip trailing sentence punctuation.
			candidate = strings.TrimRight(candidate, ".,;!?")
			candidate = strings.TrimSpace(candidate)
			if candidate != "" && len(candidate) <= maxLen {
				return candidate
			}
		}
	}
	return ""
}

// parseBulletFacts parses a Markdown bullet list into DurableFact values.
// Each line starting with "- " or "* " becomes one fact dated today.
// Lines that are blank or non-bullet are skipped.
func parseBulletFacts(raw string) []memory.DurableFact {
	today := time.Now().Format("2006-01-02")
	var facts []memory.DurableFact
	for _, content := range parseBulletStrings(raw) {
		facts = append(facts, memory.DurableFact{Date: today, Content: content})
	}
	return facts
}

// parseBulletStrings extracts the trimmed text from each Markdown bullet line
// ("- " or "* " prefix). Non-bullet lines and empty lines are skipped.
func parseBulletStrings(raw string) []string {
	var out []string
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
			out = append(out, content)
		}
	}
	return out
}
