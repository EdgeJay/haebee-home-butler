package gateway

import "time"

// MessageType identifies the kind of content in an InboundMessage.
type MessageType string

const (
	MessageTypeText        MessageType = "text"
	MessageTypeUnsupported MessageType = "unsupported"
)

// UserRole represents the permission tier of an authenticated user.
type UserRole string

const (
	UserRoleOwner   UserRole = "owner"
	UserRoleInvited UserRole = "invited"
)

// InboundMessage represents a raw message received from a channel adapter
// before any authentication has occurred.
type InboundMessage struct {
	// ID is the channel-native message identifier (e.g., Telegram update_id).
	// Used for deduplication.
	ID string

	// ChannelType is the channel origin identifier (e.g., "telegram").
	ChannelType string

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
	UserProfile UserProfile

	// AuthenticatedAt is the wall-clock time the auth check passed.
	AuthenticatedAt time.Time
}

// UserProfile represents the identity and permission set of an authenticated user,
// resolved from workspace/users/USER_<id>.md.
type UserProfile struct {
	// SenderID is the channel-native sender ID (must match the filename).
	SenderID string

	// DisplayName is the human name for the user.
	DisplayName string

	// Role is the user's permission tier.
	Role UserRole

	// Permissions is the explicit permission list declared in the profile file.
	Permissions []string

	// RawMarkdown is the full file contents, injected into agent context.
	RawMarkdown string
}

// Response is the value returned by the agent loop after processing an
// AuthenticatedMessage.
type Response struct {
	// Text is the message text to send back to the user.
	Text string

	// SessionID echoes the originating session ID for correlation.
	SessionID string
}
