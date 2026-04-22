package memory

import (
	"fmt"
	"sync"
	"testing"
)

func TestGet_EmptyStore(t *testing.T) {
	store := NewChatHistoryStore(10)
	turns := store.Get("session-1")
	if turns != nil {
		t.Errorf("expected nil for unknown session, got %v", turns)
	}
}

func TestAppend_SingleExchange(t *testing.T) {
	store := NewChatHistoryStore(10)
	store.Append("s1", "hello", "hi there")

	turns := store.Get("s1")
	if len(turns) != 2 {
		t.Fatalf("expected 2 turns, got %d", len(turns))
	}
	if turns[0].Role != "user" || turns[0].Content != "hello" {
		t.Errorf("unexpected user turn: %+v", turns[0])
	}
	if turns[1].Role != "assistant" || turns[1].Content != "hi there" {
		t.Errorf("unexpected assistant turn: %+v", turns[1])
	}
}

func TestAppend_MultipleExchanges(t *testing.T) {
	store := NewChatHistoryStore(20)
	store.Append("s1", "msg1", "reply1")
	store.Append("s1", "msg2", "reply2")
	store.Append("s1", "msg3", "reply3")

	turns := store.Get("s1")
	if len(turns) != 6 {
		t.Fatalf("expected 6 turns, got %d", len(turns))
	}
	if turns[0].Content != "msg1" || turns[1].Content != "reply1" {
		t.Errorf("unexpected first exchange: %+v %+v", turns[0], turns[1])
	}
	if turns[4].Content != "msg3" || turns[5].Content != "reply3" {
		t.Errorf("unexpected last exchange: %+v %+v", turns[4], turns[5])
	}
}

func TestAppend_TruncatesAtMaxTurns(t *testing.T) {
	store := NewChatHistoryStore(4)
	// 3 exchanges = 6 turns; with maxTurns=4 the first 2 should be dropped
	store.Append("s1", "msg1", "reply1")
	store.Append("s1", "msg2", "reply2")
	store.Append("s1", "msg3", "reply3")

	turns := store.Get("s1")
	if len(turns) != 4 {
		t.Fatalf("expected 4 turns after truncation, got %d", len(turns))
	}
	// Oldest (msg1/reply1) should be gone; msg2 should be first
	if turns[0].Content != "msg2" {
		t.Errorf("expected msg2 as oldest retained turn, got %q", turns[0].Content)
	}
	if turns[3].Content != "reply3" {
		t.Errorf("expected reply3 as newest turn, got %q", turns[3].Content)
	}
}

func TestAppend_EmptyAssistantReply(t *testing.T) {
	store := NewChatHistoryStore(10)
	store.Append("s1", "hello", "")
	store.Append("s1", "world", "   ")

	turns := store.Get("s1")
	// Only user turns should be stored; empty/whitespace replies are discarded
	if len(turns) != 2 {
		t.Fatalf("expected 2 turns (user-only), got %d", len(turns))
	}
	for _, turn := range turns {
		if turn.Role != "user" {
			t.Errorf("expected only user turns, got role %q", turn.Role)
		}
	}
}

func TestNewChatHistoryStore_DefaultMaxTurns(t *testing.T) {
	cases := []int{0, -1, -100}
	for _, maxTurns := range cases {
		store := NewChatHistoryStore(maxTurns)
		if store.maxTurns != defaultMaxHistoryTurns {
			t.Errorf("NewChatHistoryStore(%d): expected maxTurns=%d, got %d",
				maxTurns, defaultMaxHistoryTurns, store.maxTurns)
		}
	}
}

func TestSessionIsolation_IndependentHistories(t *testing.T) {
	store := NewChatHistoryStore(50)
	store.Append("alice", "hi", "hello alice")
	store.Append("bob", "hey", "hello bob")
	store.Append("alice", "how are you", "fine thanks")

	aliceTurns := store.Get("alice")
	bobTurns := store.Get("bob")

	if len(aliceTurns) != 4 {
		t.Errorf("alice: expected 4 turns, got %d", len(aliceTurns))
	}
	if len(bobTurns) != 2 {
		t.Errorf("bob: expected 2 turns, got %d", len(bobTurns))
	}

	// Alice's history must contain no bob content
	for _, turn := range aliceTurns {
		if turn.Content == "hey" || turn.Content == "hello bob" {
			t.Errorf("alice history contains bob message: %+v", turn)
		}
	}
	// Bob's history must contain no alice content
	for _, turn := range bobTurns {
		if turn.Content == "hi" || turn.Content == "hello alice" || turn.Content == "how are you" || turn.Content == "fine thanks" {
			t.Errorf("bob history contains alice message: %+v", turn)
		}
	}
}

func TestClear_RemovesHistory(t *testing.T) {
	store := NewChatHistoryStore(50)
	store.Append("s1", "hello", "hi")
	store.Clear("s1")
	if turns := store.Get("s1"); turns != nil {
		t.Errorf("expected nil after Clear, got %v", turns)
	}
}

func TestClear_NoOpOnUnknownSession(t *testing.T) {
	store := NewChatHistoryStore(50)
	// Must not panic or error
	store.Clear("never-seen-session")
	if turns := store.Get("never-seen-session"); turns != nil {
		t.Errorf("expected nil for unknown session after Clear, got %v", turns)
	}
}

func TestGet_NewSessionID_ReturnsNil(t *testing.T) {
	store := NewChatHistoryStore(50)
	if turns := store.Get("brand-new-session"); turns != nil {
		t.Errorf("expected nil for session that never had Append called, got %v", turns)
	}
}

func TestConcurrentAppend(t *testing.T) {
	store := NewChatHistoryStore(100)
	const goroutines = 20
	const appendsPerGoroutine = 10

	var wg sync.WaitGroup
	wg.Add(goroutines)
	for i := range goroutines {
		go func(id int) {
			defer wg.Done()
			sessionID := fmt.Sprintf("session-%d", id)
			for j := range appendsPerGoroutine {
				store.Append(sessionID, fmt.Sprintf("msg-%d", j), fmt.Sprintf("reply-%d", j))
			}
		}(i)
	}
	wg.Wait()

	for i := range goroutines {
		sessionID := fmt.Sprintf("session-%d", i)
		turns := store.Get(sessionID)
		if len(turns) != appendsPerGoroutine*2 {
			t.Errorf("session %s: expected %d turns, got %d", sessionID, appendsPerGoroutine*2, len(turns))
		}
	}
}
