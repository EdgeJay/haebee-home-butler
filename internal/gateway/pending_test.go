package gateway

import (
	"sync"
	"testing"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

func TestPendingStore_Upsert_NewEntry(t *testing.T) {
	store := NewPendingStore()
	entry, created := store.Upsert(config.ChannelTelegram, "user1", "Alice")

	if !created {
		t.Error("first Upsert must return created=true")
	}
	if entry.SenderID != "user1" {
		t.Errorf("SenderID: want %q, got %q", "user1", entry.SenderID)
	}
	if entry.ChannelType != config.ChannelTelegram {
		t.Errorf("ChannelType: want %q, got %q", config.ChannelTelegram, entry.ChannelType)
	}
	if entry.SenderName != "Alice" {
		t.Errorf("SenderName: want %q, got %q", "Alice", entry.SenderName)
	}
	if entry.MessageCount != 1 {
		t.Errorf("MessageCount: want 1, got %d", entry.MessageCount)
	}
	if entry.State != PendingStatePending {
		t.Errorf("State: want %q, got %q", PendingStatePending, entry.State)
	}
	if entry.FirstSeenAt.IsZero() {
		t.Error("FirstSeenAt must not be zero")
	}
}

func TestPendingStore_Upsert_ExistingEntryIncrementsCount(t *testing.T) {
	store := NewPendingStore()
	store.Upsert(config.ChannelTelegram, "user1", "Alice")
	entry, created := store.Upsert(config.ChannelTelegram, "user1", "Alice")

	if created {
		t.Error("second Upsert must return created=false")
	}
	if entry.MessageCount != 2 {
		t.Errorf("MessageCount: want 2, got %d", entry.MessageCount)
	}
}

func TestPendingStore_Upsert_MultipleMessages(t *testing.T) {
	store := NewPendingStore()
	for i := range 5 {
		entry, created := store.Upsert(config.ChannelTelegram, "user1", "Alice")
		if i == 0 && !created {
			t.Error("first Upsert must return created=true")
		}
		if i > 0 && created {
			t.Errorf("Upsert #%d must return created=false", i+1)
		}
		if entry.MessageCount != i+1 {
			t.Errorf("MessageCount after %d calls: want %d, got %d", i+1, i+1, entry.MessageCount)
		}
	}
}

func TestPendingStore_Upsert_DifferentSendersAreIndependent(t *testing.T) {
	store := NewPendingStore()
	store.Upsert(config.ChannelTelegram, "user1", "Alice")
	store.Upsert(config.ChannelTelegram, "user1", "Alice")

	e2, created := store.Upsert(config.ChannelTelegram, "user2", "Bob")
	if !created {
		t.Error("first Upsert for a new sender must return created=true")
	}
	if e2.MessageCount != 1 {
		t.Errorf("new sender MessageCount: want 1, got %d", e2.MessageCount)
	}
}

func TestPendingStore_Upsert_DifferentChannelsSameSenderAreIndependent(t *testing.T) {
	store := NewPendingStore()
	store.Upsert(config.ChannelTelegram, "user1", "Alice")

	e2, created := store.Upsert("slack", "user1", "Alice")
	if !created {
		t.Error("same sender on different channel must create a new entry")
	}
	if e2.MessageCount != 1 {
		t.Errorf("MessageCount for new channel entry: want 1, got %d", e2.MessageCount)
	}
}

func TestPendingStore_Get_ExistingEntry(t *testing.T) {
	store := NewPendingStore()
	store.Upsert(config.ChannelTelegram, "user1", "Alice")

	entry, ok := store.Get(config.ChannelTelegram, "user1")
	if !ok {
		t.Fatal("Get must return true for an existing entry")
	}
	if entry.SenderID != "user1" {
		t.Errorf("SenderID: want %q, got %q", "user1", entry.SenderID)
	}
}

func TestPendingStore_Get_MissingEntry(t *testing.T) {
	store := NewPendingStore()

	_, ok := store.Get(config.ChannelTelegram, "nobody")
	if ok {
		t.Error("Get must return false for a missing entry")
	}
}

func TestPendingStore_Concurrent(t *testing.T) {
	store := NewPendingStore()
	const goroutines = 50

	var wg sync.WaitGroup
	for i := range goroutines {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			// Half goroutines hammer the same key; the rest use unique keys.
			senderID := "shared"
			if idx%2 == 1 {
				senderID = "unique"
			}
			store.Upsert(config.ChannelTelegram, senderID, "TestUser")
			store.Get(config.ChannelTelegram, senderID)
		}(i)
	}
	wg.Wait()

	entry, ok := store.Get(config.ChannelTelegram, "shared")
	if !ok {
		t.Fatal("shared entry must exist after concurrent Upserts")
	}
	// Even goroutines (25 of them) all called Upsert("shared").
	if entry.MessageCount != 25 {
		t.Errorf("shared MessageCount: want 25, got %d", entry.MessageCount)
	}
}

func TestPendingStore_Upsert_LastAlertedAtStartsNil(t *testing.T) {
	store := NewPendingStore()
	entry, created := store.Upsert(config.ChannelTelegram, "user1", "Alice")
	if !created {
		t.Fatal("expected created=true on first Upsert")
	}
	if entry.LastAlertedAt != nil {
		t.Errorf("LastAlertedAt must be nil on new entry, got %v", entry.LastAlertedAt)
	}
}
