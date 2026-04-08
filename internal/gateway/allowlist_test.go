package gateway

import (
	"sync"
	"testing"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

func makeChannelsConfig(entries []config.AllowlistEntry) *config.ChannelsConfig {
	return &config.ChannelsConfig{
		Telegram: config.TelegramConfig{
			Allowlist: entries,
		},
	}
}

func TestNewAllowlist_LoadsEntries(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "owner"},
		{SenderID: "456", ChannelType: "telegram", Label: "invited"},
	})

	al := NewAllowlist(cfg)

	if !al.Contains("123", "telegram") {
		t.Error("expected sender 123 to be in allowlist")
	}
	if !al.Contains("456", "telegram") {
		t.Error("expected sender 456 to be in allowlist")
	}
}

func TestAllowlist_Contains_Miss(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "owner"},
	})
	al := NewAllowlist(cfg)

	if al.Contains("999", "telegram") {
		t.Error("expected unknown sender to not be in allowlist")
	}
	if al.Contains("123", "slack") {
		t.Error("expected wrong channel type to not match")
	}
}

func TestAllowlist_Contains_Empty(t *testing.T) {
	cfg := makeChannelsConfig(nil)
	al := NewAllowlist(cfg)

	if al.Contains("123", "telegram") {
		t.Error("expected empty allowlist to return false")
	}
}

func TestAllowlist_ConcurrentReads(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "owner"},
	})
	al := NewAllowlist(cfg)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = al.Contains("123", "telegram")
			_ = al.Contains("999", "telegram")
		}()
	}
	wg.Wait()
}
