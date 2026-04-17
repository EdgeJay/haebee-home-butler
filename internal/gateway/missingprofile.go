package gateway

import (
	"sync"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// MissingProfileStore tracks which (channelType, senderID) pairs have already
// triggered a missing-profile owner alert, preventing duplicate alerts.
// It is safe for concurrent use.
type MissingProfileStore struct {
	mu      sync.RWMutex
	alerted map[string]struct{}
}

// NewMissingProfileStore returns an initialised MissingProfileStore.
func NewMissingProfileStore() *MissingProfileStore {
	return &MissingProfileStore{
		alerted: make(map[string]struct{}),
	}
}

func key(channelType config.ChannelType, senderID string) string {
	return channelType.String() + ":" + senderID
}

// HasAlerted reports whether an owner alert has already been sent for this sender.
func (s *MissingProfileStore) HasAlerted(channelType config.ChannelType, senderID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.alerted[key(channelType, senderID)]
	return ok
}

// MarkAlerted records that an owner alert has been sent for this sender.
func (s *MissingProfileStore) MarkAlerted(channelType config.ChannelType, senderID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.alerted[key(channelType, senderID)] = struct{}{}
}

// Clear removes the alert record for this sender, allowing future alerts if
// the profile file is later deleted again.
func (s *MissingProfileStore) Clear(channelType config.ChannelType, senderID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.alerted, key(channelType, senderID))
}
