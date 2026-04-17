package gateway

import (
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/users"
)

// MessageType identifies the kind of content in an InboundMessage.
type MessageType string

const (
	MessageTypeText        MessageType = "text"
	MessageTypeUnsupported MessageType = "unsupported"
)

// InboundMessage represents a raw message received from a channel adapter
// before any authentication has occurred.
type InboundMessage struct {
	// ID is the channel-native message identifier (e.g., Telegram update_id).
	// Used for deduplication.
	ID string

	// ChannelType is the channel origin identifier (e.g., "telegram").
	ChannelType config.ChannelType

	// SenderID is the stable, channel-native identifier for the sender.
	SenderID string

	// SenderName is the display name as reported by the channel.
	// Not trusted for authentication.
	SenderName string

	// Text is the message body. Empty for unsupported message types.
	Text string

	// MessageType classifies the message content.
	MessageType MessageType

	// ReceivedAt is the wall-clock time of receipt at the gateway.
	ReceivedAt time.Time

	// RawPayload is the full channel payload for logging and debugging.
	// Never forwarded to the agent loop.
	RawPayload []byte
}

// AuthenticatedMessage is an InboundMessage whose sender has been verified
// against the allowlist. It carries enriched context for the agent loop.
type AuthenticatedMessage struct {
	InboundMessage

	// SessionID is the unique session identifier assigned by the router.
	// Format: <channelType>-<senderID>-<epoch>.
	SessionID string

	// UserProfile is the resolved profile for the sender.
	UserProfile users.UserProfile

	// AuthenticatedAt is the wall-clock time the auth check passed.
	AuthenticatedAt time.Time
}

// Response is the value returned by the agent loop after processing an
// AuthenticatedMessage.
type Response struct {
	// Text is the message text to send back to the user.
	Text string

	// SessionID echoes the originating session ID for correlation.
	SessionID string
}
