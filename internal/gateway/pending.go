package gateway

import (
	"sync"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// PendingState represents the approval state of a pending sender.
type PendingState string

const (
	PendingStatePending  PendingState = "pending"
	PendingStateApproved PendingState = "approved"
	PendingStateRejected PendingState = "rejected"
)

// PendingRequest tracks an unauthenticated sender placed in the onboarding hold state.
type PendingRequest struct {
	SenderID      string
	ChannelType   config.ChannelType
	SenderName    string
	FirstSeenAt   time.Time
	MessageCount  int
	State         PendingState
	LastAlertedAt *time.Time
}

// PendingStore holds in-memory pending requests keyed by (channelType, senderID).
type PendingStore struct {
	mu      sync.RWMutex
	pending map[string]*PendingRequest // key: "<channelType>:<senderID>"
}

// NewPendingStore constructs an empty PendingStore.
func NewPendingStore() *PendingStore {
	return &PendingStore{
		pending: make(map[string]*PendingRequest),
	}
}

// Upsert creates a new PendingRequest on first contact or increments MessageCount on
// subsequent contact. Returns the current entry and whether it was newly created.
func (p *PendingStore) Upsert(channelType config.ChannelType, senderID, senderName string) (*PendingRequest, bool) {
	key := channelType.String() + ":" + senderID

	p.mu.Lock()
	defer p.mu.Unlock()

	if entry, ok := p.pending[key]; ok {
		entry.MessageCount++
		return entry, false
	}

	entry := &PendingRequest{
		SenderID:      senderID,
		ChannelType:   channelType,
		SenderName:    senderName,
		FirstSeenAt:   time.Now(),
		MessageCount:  1,
		State:         PendingStatePending,
		LastAlertedAt: nil,
	}
	p.pending[key] = entry
	return entry, true
}

// Get returns the PendingRequest for (channelType, senderID), if present.
func (p *PendingStore) Get(channelType config.ChannelType, senderID string) (*PendingRequest, bool) {
	key := channelType.String() + ":" + senderID

	p.mu.RLock()
	defer p.mu.RUnlock()

	entry, ok := p.pending[key]
	return entry, ok
}
