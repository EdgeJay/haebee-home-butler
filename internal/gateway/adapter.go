package gateway

import (
	"context"
	"net/http"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// ChannelAdapter connects the gateway to a single messaging channel.
// Implementations must be safe for concurrent use.
type ChannelAdapter interface {
	// RegisterRoutes registers any HTTP routes this adapter needs on the gateway mux.
	// Called once during gateway setup, before Start. Webhook-based adapters register
	// their inbound endpoint here. Polling-based adapters implement this as a no-op.
	RegisterRoutes(mux *http.ServeMux, incoming chan<- InboundMessage)

	// Start performs any connection setup (e.g., registering a webhook URL with the
	// channel provider) and then blocks until ctx is cancelled or a fatal error occurs.
	// Returns a non-nil error only on fatal startup failure.
	Start(ctx context.Context) error

	// Send delivers a response to the specified sender on this channel.
	// Must not block the caller for more than the configured send timeout.
	Send(ctx context.Context, senderID string, response Response) error

	// ChannelType returns a stable identifier for this channel (e.g., "telegram").
	// Used for session keying and log labelling.
	ChannelType() config.ChannelType

	// Healthy reports whether the adapter has functioning channel connectivity.
	// Called by the /health handler. Must not make a network call.
	Healthy() bool
}
