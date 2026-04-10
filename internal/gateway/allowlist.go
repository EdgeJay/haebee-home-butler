package gateway

import (
	"sync"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// AllowlistEntry is a single permitted sender entry at runtime.
type AllowlistEntry struct {
	SenderID    string
	ChannelType string
	Label       string
}

// Allowlist holds the set of permitted senders, protected for concurrent reads.
type Allowlist struct {
	mu      sync.RWMutex
	entries map[string]AllowlistEntry // key: "<channelType>:<senderID>"
}

// NewAllowlist constructs an Allowlist populated from cfg.
func NewAllowlist(cfg *config.ChannelsConfig) *Allowlist {
	al := &Allowlist{
		entries: make(map[string]AllowlistEntry, len(cfg.Telegram.Allowlist)),
	}
	for _, e := range cfg.Telegram.Allowlist {
		key := e.ChannelType + ":" + e.SenderID
		al.entries[key] = AllowlistEntry{
			SenderID:    e.SenderID,
			ChannelType: e.ChannelType,
			Label:       e.Label,
		}
	}
	return al
}

// Contains reports whether senderID on channelType is in the allowlist.
func (al *Allowlist) Contains(senderID, channelType string) bool {
	al.mu.RLock()
	defer al.mu.RUnlock()
	_, ok := al.entries[channelType+":"+senderID]
	return ok
}

// Owner returns the allowlist entry whose Label is "owner", if one exists.
func (al *Allowlist) Owner() (AllowlistEntry, bool) {
	al.mu.RLock()
	defer al.mu.RUnlock()
	for _, e := range al.entries {
		if e.Label == "owner" {
			return e, true
		}
	}
	return AllowlistEntry{}, false
}
