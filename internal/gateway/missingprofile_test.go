package gateway

import (
	"sync"
	"testing"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

func TestMissingProfileStore_FreshStore_HasAlertedFalse(t *testing.T) {
	s := NewMissingProfileStore()
	if s.HasAlerted(config.ChannelTelegram, "sender1") {
		t.Error("HasAlerted must return false on a fresh store")
	}
}

func TestMissingProfileStore_MarkAlerted_HasAlertedTrue(t *testing.T) {
	s := NewMissingProfileStore()
	s.MarkAlerted(config.ChannelTelegram, "sender1")
	if !s.HasAlerted(config.ChannelTelegram, "sender1") {
		t.Error("HasAlerted must return true after MarkAlerted")
	}
}

func TestMissingProfileStore_Clear_ResetsToFalse(t *testing.T) {
	s := NewMissingProfileStore()
	s.MarkAlerted(config.ChannelTelegram, "sender1")
	s.Clear(config.ChannelTelegram, "sender1")
	if s.HasAlerted(config.ChannelTelegram, "sender1") {
		t.Error("HasAlerted must return false after Clear")
	}
}

func TestMissingProfileStore_Concurrent_RaceFree(t *testing.T) {
	s := NewMissingProfileStore()
	const goroutines = 50
	var wg sync.WaitGroup
	wg.Add(goroutines * 2)

	for i := 0; i < goroutines; i++ {
		go func() {
			defer wg.Done()
			s.MarkAlerted(config.ChannelTelegram, "raceuser")
		}()
		go func() {
			defer wg.Done()
			s.HasAlerted(config.ChannelTelegram, "raceuser")
		}()
	}
	wg.Wait()
}
