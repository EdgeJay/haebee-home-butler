package memory

import (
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
