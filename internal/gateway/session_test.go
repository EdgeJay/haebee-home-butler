package gateway

import (
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

func TestSessionStore_GetOrCreate_NewSession(t *testing.T) {
	store := NewSessionStore()
	s := store.GetOrCreate(config.ChannelTelegram, "user123")

	if s.ChannelType != config.ChannelTelegram {
		t.Errorf("ChannelType: want %q, got %q", config.ChannelTelegram, s.ChannelType)
	}
	if s.SenderID != "user123" {
		t.Errorf("SenderID: want %q, got %q", "user123", s.SenderID)
	}
	if s.CreatedAt.IsZero() {
		t.Error("CreatedAt must not be zero")
	}
	if s.LastActivityAt.IsZero() {
		t.Error("LastActivityAt must not be zero")
	}
}

func TestSessionStore_GetOrCreate_IDFormat(t *testing.T) {
	store := NewSessionStore()
	s := store.GetOrCreate(config.ChannelTelegram, "user42")

	// Expected format: "<channelType>-<senderID>-<epoch>"
	want := "telegram-user42-"
	if !strings.HasPrefix(s.ID, want) {
		t.Errorf("ID format: want prefix %q, got %q", want, s.ID)
	}
	parts := strings.Split(s.ID, "-")
	if len(parts) != 3 {
		t.Errorf("ID should have 3 parts separated by '-', got %d in %q", len(parts), s.ID)
	}
	if parts[2] == "" {
		t.Errorf("epoch part of ID must not be empty")
	}
}

func TestSessionStore_GetOrCreate_ReturnsSameSession(t *testing.T) {
	store := NewSessionStore()
	first := store.GetOrCreate(config.ChannelTelegram, "user99")
	second := store.GetOrCreate(config.ChannelTelegram, "user99")

	if first.ID != second.ID {
		t.Errorf("expected same session ID on second call: got %q then %q", first.ID, second.ID)
	}
}

func TestSessionStore_GetOrCreate_DifferentSenders(t *testing.T) {
	store := NewSessionStore()
	a := store.GetOrCreate(config.ChannelTelegram, "alice")
	b := store.GetOrCreate(config.ChannelTelegram, "bob")

	if a.ID == b.ID {
		t.Errorf("different senders must not share a session ID: both got %q", a.ID)
	}
}

func TestSessionStore_GetOrCreate_DifferentChannels(t *testing.T) {
	store := NewSessionStore()
	tg := store.GetOrCreate(config.ChannelTelegram, "user1")
	other := store.GetOrCreate("slack", "user1")

	if tg.ID == other.ID {
		t.Errorf("same sender on different channels must not share a session ID")
	}
}

func TestSessionStore_GetOrCreate_Concurrent(t *testing.T) {
	store := NewSessionStore()
	const goroutines = 50

	var wg sync.WaitGroup
	ids := make([]string, goroutines)

	for i := range goroutines {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			// Half the goroutines use the same key to exercise the "return existing" path.
			senderID := "shared"
			if idx%2 == 1 {
				senderID = fmt.Sprintf("user%d", idx)
			}
			s := store.GetOrCreate(config.ChannelTelegram, senderID)
			ids[idx] = s.ID
		}(i)
	}
	wg.Wait()

	// All goroutines that used "shared" must have received the same session ID.
	var sharedID string
	for i, id := range ids {
		if i%2 == 0 {
			if sharedID == "" {
				sharedID = id
			} else if id != sharedID {
				t.Errorf("concurrent GetOrCreate returned different IDs for the same key: %q vs %q", sharedID, id)
			}
		}
	}
}
