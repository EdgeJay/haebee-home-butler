package gateway

import (
	"fmt"
	"sync"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// Session is a stateful association between a sender and an ongoing agent loop interaction.
type Session struct {
	ID             string
	ChannelType    config.ChannelType
	SenderID       string
	CreatedAt      time.Time
	LastActivityAt time.Time
}

// SessionStore holds in-memory sessions keyed by (channelType, senderID).
type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]Session // key: "<channelType>:<senderID>"
}

// NewSessionStore constructs an empty SessionStore.
func NewSessionStore() *SessionStore {
	return &SessionStore{
		sessions: make(map[string]Session),
	}
}

// GetOrCreate returns the existing session for (channelType, senderID), or creates and stores
// a new one. On creation the session ID is assigned as "<channelType>-<senderID>-<epoch>".
func (s *SessionStore) GetOrCreate(channelType config.ChannelType, senderID string) Session {
	key := channelType.String() + ":" + senderID

	s.mu.RLock()
	existing, ok := s.sessions[key]
	s.mu.RUnlock()
	if ok {
		return existing
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	// Double-check after acquiring write lock.
	if existing, ok = s.sessions[key]; ok {
		return existing
	}

	now := time.Now()
	session := Session{
		ID:             fmt.Sprintf("%s-%s-%d", channelType, senderID, now.Unix()),
		ChannelType:    channelType,
		SenderID:       senderID,
		CreatedAt:      now,
		LastActivityAt: now,
	}
	s.sessions[key] = session
	return session
}
