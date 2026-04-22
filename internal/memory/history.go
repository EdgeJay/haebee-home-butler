package memory

import (
	"strings"
	"sync"
)

const defaultMaxHistoryTurns = 50

// ChatTurn is a single message in a conversation — either a user message or an
// assistant reply.
type ChatTurn struct {
	Role    string // "user" | "assistant"
	Content string
}

// ChatHistoryStore holds per-session conversation history in memory.
// It is safe for concurrent use.
type ChatHistoryStore struct {
	mu       sync.RWMutex
	histories map[string][]ChatTurn
	maxTurns  int
}

// NewChatHistoryStore constructs an empty store. maxTurns sets the sliding-window
// limit per session; values less than 1 default to 50.
func NewChatHistoryStore(maxTurns int) *ChatHistoryStore {
	if maxTurns < 1 {
		maxTurns = defaultMaxHistoryTurns
	}
	return &ChatHistoryStore{
		histories: make(map[string][]ChatTurn),
		maxTurns:  maxTurns,
	}
}

// Get returns a copy of the conversation history for sessionID, ordered
// oldest-first. Returns nil if no history exists for the session.
// Callers must not mutate the returned slice.
func (s *ChatHistoryStore) Get(sessionID string) []ChatTurn {
	s.mu.RLock()
	turns, ok := s.histories[sessionID]
	s.mu.RUnlock()
	if !ok || len(turns) == 0 {
		return nil
	}
	cp := make([]ChatTurn, len(turns))
	copy(cp, turns)
	return cp
}

// Append records a completed exchange for sessionID: first a user turn with
// userMsg, then an assistant turn with assistantReply. If assistantReply is
// blank after trimming whitespace, only the user turn is appended. Oldest
// turns are dropped when the total exceeds maxTurns.
func (s *ChatHistoryStore) Append(sessionID, userMsg, assistantReply string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	turns := s.histories[sessionID]
	turns = append(turns, ChatTurn{Role: "user", Content: userMsg})
	if strings.TrimSpace(assistantReply) != "" {
		turns = append(turns, ChatTurn{Role: "assistant", Content: assistantReply})
	}
	if len(turns) > s.maxTurns {
		turns = turns[len(turns)-s.maxTurns:]
	}
	s.histories[sessionID] = turns
}

// Clear removes all history for sessionID. It is a no-op if the session has
// no history.
func (s *ChatHistoryStore) Clear(sessionID string) {
	s.mu.Lock()
	delete(s.histories, sessionID)
	s.mu.Unlock()
}
