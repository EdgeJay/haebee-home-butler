package gateway

import (
	"context"
	"log/slog"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/users"
)

// holdingReply is the message sent to an unauthenticated sender whose request is pending approval.
const holdingReply = "Hey there stranger! Your request is being checked by my boss and pending approval. You will be notified once access is granted, so hang in there!"

// unsupportedTypeNotice is the message sent when a sender's message type cannot be handled.
const unsupportedTypeNotice = "Sorry, I can only handle text messages right now. Please send a text message and I'll be happy to help!"

// Router executes the authentication and dispatch pipeline for inbound messages.
type Router struct {
	allowlist    *Allowlist
	sessions     *SessionStore
	resolver     *users.Resolver
	loop         AgentLoop
	pendingStore *PendingStore
	logger       *slog.Logger
}

// NewRouter constructs a Router with the given dependencies.
func NewRouter(
	allowlist *Allowlist,
	sessions *SessionStore,
	resolver *users.Resolver,
	loop AgentLoop,
	pendingStore *PendingStore,
	logger *slog.Logger,
) *Router {
	return &Router{
		allowlist:    allowlist,
		sessions:     sessions,
		resolver:     resolver,
		loop:         loop,
		pendingStore: pendingStore,
		logger:       logger,
	}
}

// Route processes a single InboundMessage through the authentication and dispatch pipeline:
// allowlist check → session lookup → user profile resolution → agent dispatch → response send.
// Structured log lines with user_id, session_id, and component are emitted at every step (FR-009).
func (r *Router) Route(ctx context.Context, msg InboundMessage, adapter ChannelAdapter) {
	const component = "gateway.Router"

	r.logger.Info("inbound message received",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("channel_type", msg.ChannelType),
		slog.String("message_id", msg.ID),
		slog.String("message_type", string(msg.MessageType)),
	)

	// Step 1: Unsupported message type check (FR-012).
	// Reject before allowlist check — no dispatch regardless of sender status.
	if msg.MessageType == MessageTypeUnsupported {
		r.logger.Warn("unsupported message type received",
			slog.String("component", component),
			slog.String("user_id", msg.SenderID),
			slog.String("channel_type", msg.ChannelType),
			slog.String("message_type", string(msg.MessageType)),
		)
		notice := Response{Text: unsupportedTypeNotice}
		if err := adapter.Send(ctx, msg.SenderID, notice); err != nil {
			r.logger.Error("failed to send unsupported-type notice",
				slog.String("component", component),
				slog.String("user_id", msg.SenderID),
				slog.String("error", err.Error()),
			)
		}
		return
	}

	// Step 2: Allowlist check.
	if !r.allowlist.Contains(msg.SenderID, msg.ChannelType) {
		r.logger.Warn("authentication failed: sender not in allowlist",
			slog.String("component", component),
			slog.String("user_id", msg.SenderID),
			slog.String("channel_type", msg.ChannelType),
		)

		// Track the pending sender and send a holding reply; never dispatch to the agent loop.
		entry, isNew := r.pendingStore.Upsert(msg.ChannelType, msg.SenderID, msg.SenderName)

		reply := Response{Text: holdingReply}
		if err := adapter.Send(ctx, msg.SenderID, reply); err != nil {
			r.logger.Error("failed to send holding reply to pending sender",
				slog.String("component", component),
				slog.String("user_id", msg.SenderID),
				slog.String("channel_type", msg.ChannelType),
				slog.String("error", err.Error()),
			)
		}

		// On first contact only, notify the owner.
		if isNew {
			if owner, ok := r.allowlist.Owner(); ok {
				senderName := entry.SenderName
				if senderName == "" {
					senderName = entry.SenderID
				}
				ownerNotice := Response{
					Text: "New access request: " + senderName + " (" + entry.SenderID + ") via " + entry.ChannelType + " is waiting for approval.",
				}
				if err := adapter.Send(ctx, owner.SenderID, ownerNotice); err != nil {
					r.logger.Error("failed to send owner notification",
						slog.String("component", component),
						slog.String("owner_id", owner.SenderID),
						slog.String("pending_user_id", msg.SenderID),
						slog.String("error", err.Error()),
					)
				}
			} else {
				r.logger.Warn("no owner entry found in allowlist; skipping owner notification",
					slog.String("component", component),
					slog.String("user_id", msg.SenderID),
				)
			}
		}
		return
	}

	r.logger.Info("authentication passed",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("channel_type", msg.ChannelType),
	)

	// Step 2: Session lookup or creation.
	session := r.sessions.GetOrCreate(msg.ChannelType, msg.SenderID)

	r.logger.Info("session assigned",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("session_id", session.ID),
	)

	// Step 3: User profile resolution.
	profile := r.resolver.Resolve(msg.SenderID)

	r.logger.Info("user profile resolved",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("session_id", session.ID),
		slog.String("role", string(profile.Role)),
	)

	// Step 4: Build the authenticated message and dispatch to the agent loop.
	authMsg := AuthenticatedMessage{
		InboundMessage:  msg,
		SessionID:       session.ID,
		UserProfile:     profile,
		AuthenticatedAt: time.Now(),
	}

	r.logger.Info("dispatching to agent loop",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("session_id", session.ID),
	)

	response, err := r.loop.Dispatch(ctx, authMsg)
	if err != nil {
		r.logger.Error("agent loop dispatch failed",
			slog.String("component", component),
			slog.String("user_id", msg.SenderID),
			slog.String("session_id", session.ID),
			slog.String("error", err.Error()),
		)
		fallback := Response{
			Text:      "Sorry, I encountered an error processing your message. Please try again.",
			SessionID: session.ID,
		}
		if sendErr := adapter.Send(ctx, msg.SenderID, fallback); sendErr != nil {
			r.logger.Error("failed to send fallback response",
				slog.String("component", component),
				slog.String("user_id", msg.SenderID),
				slog.String("session_id", session.ID),
				slog.String("error", sendErr.Error()),
			)
		}
		return
	}

	r.logger.Info("agent loop response received",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("session_id", session.ID),
	)

	// Step 5: Send the response back via the adapter.
	if err := adapter.Send(ctx, msg.SenderID, response); err != nil {
		r.logger.Error("failed to send response",
			slog.String("component", component),
			slog.String("user_id", msg.SenderID),
			slog.String("session_id", session.ID),
			slog.String("error", err.Error()),
		)
		return
	}

	r.logger.Info("response sent",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("session_id", session.ID),
	)
}
