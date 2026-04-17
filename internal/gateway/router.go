package gateway

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/users"
)

// unsupportedTypeNotice is the message sent when a sender's message type cannot be handled.
const unsupportedTypeNotice = "Sorry, I can only handle text messages right now. Please send a text message and I'll be happy to help!"

// Router executes the authentication and dispatch pipeline for inbound messages.
type Router struct {
	allowlist         *Allowlist
	sessions          *SessionStore
	resolver          *users.Resolver
	loop              AgentLoop
	pendingStore      *PendingStore
	missingProfiles   *MissingProfileStore
	ownerIDs          map[config.ChannelType]string // channel type → owner sender ID
	standoffDuration  time.Duration
	workspaceUsersDir string
	logger            *slog.Logger
}

// NewRouter constructs a Router with the given dependencies.
func NewRouter(
	allowlist *Allowlist,
	sessions *SessionStore,
	resolver *users.Resolver,
	loop AgentLoop,
	pendingStore *PendingStore,
	missingProfiles *MissingProfileStore,
	ownerIDs map[config.ChannelType]string,
	standoffDuration time.Duration,
	workspaceUsersDir string,
	logger *slog.Logger,
) *Router {
	return &Router{
		allowlist:         allowlist,
		sessions:          sessions,
		resolver:          resolver,
		loop:              loop,
		pendingStore:      pendingStore,
		missingProfiles:   missingProfiles,
		ownerIDs:          ownerIDs,
		standoffDuration:  standoffDuration,
		workspaceUsersDir: workspaceUsersDir,
		logger:            logger,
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
		slog.String("channel_type", msg.ChannelType.String()),
		slog.String("message_id", msg.ID),
		slog.String("message_type", string(msg.MessageType)),
	)

	// Step 1: Unsupported message type check (FR-012).
	// Reject before allowlist check — no dispatch regardless of sender status.
	if msg.MessageType == MessageTypeUnsupported {
		r.logger.Warn("unsupported message type received",
			slog.String("component", component),
			slog.String("user_id", msg.SenderID),
			slog.String("channel_type", msg.ChannelType.String()),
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

	// Step 2: Allowlist check — silently drop unauthorised senders; alert owner per standoff window (FR-015).
	if !r.allowlist.Contains(msg.SenderID, msg.ChannelType) {
		now := time.Now()
		r.logger.Warn("unauthorised sender rejected",
			slog.String("component", component),
			slog.String("sender_id", msg.SenderID),
			slog.String("channel_type", msg.ChannelType.String()),
			slog.Time("timestamp", now),
		)

		entry, _ := r.pendingStore.Upsert(msg.ChannelType, msg.SenderID, msg.SenderName)

		shouldAlert := entry.LastAlertedAt == nil || time.Since(*entry.LastAlertedAt) > r.standoffDuration
		if shouldAlert {
			ownerID := r.ownerIDs[msg.ChannelType]
			if ownerID != "" {
				alertText := fmt.Sprintf("Alert: unauthorised sender %s (%s) attempted contact at %s", msg.SenderName, msg.SenderID, now.Format(time.RFC3339))
				if err := adapter.Send(ctx, ownerID, Response{Text: alertText}); err != nil {
					r.logger.Error("failed to send unauthorised-sender alert to owner",
						slog.String("component", component),
						slog.String("sender_id", msg.SenderID),
						slog.String("error", err.Error()),
					)
				}
			}
			entry.LastAlertedAt = &now
		} else {
			r.logger.Warn("unauthorised sender within standoff window; suppressing owner alert",
				slog.String("component", component),
				slog.String("sender_id", msg.SenderID),
				slog.Time("timestamp", now),
			)
		}
		return
	}

	r.logger.Info("authentication passed",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("channel_type", msg.ChannelType.String()),
	)

	// Step 2: Session lookup or creation.
	session := r.sessions.GetOrCreate(msg.ChannelType, msg.SenderID)

	r.logger.Info("session assigned",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("session_id", session.ID),
	)

	// Step 3: User profile resolution.
	isOwner := msg.SenderID == r.ownerIDs[msg.ChannelType]
	profile := r.resolver.Resolve(msg.SenderID, msg.ChannelType, isOwner)

	r.logger.Info("user profile resolved",
		slog.String("component", component),
		slog.String("user_id", msg.SenderID),
		slog.String("session_id", session.ID),
		slog.String("role", string(profile.Role)),
	)

	// Missing-profile owner alert for allowed non-owner senders (FR-016).
	if !isOwner {
		if profile.Permissions == nil {
			if !r.missingProfiles.HasAlerted(msg.ChannelType, msg.SenderID) {
				expectedPath := filepath.Join(r.workspaceUsersDir, "USER_"+msg.ChannelType.String()+"_"+msg.SenderID+".md")
				ownerID := r.ownerIDs[msg.ChannelType]
				if ownerID != "" {
					alertText := fmt.Sprintf("Alert: allowed sender %s (%s) has no profile file. Expected: %s", msg.SenderName, msg.SenderID, expectedPath)
					if err := adapter.Send(ctx, ownerID, Response{Text: alertText}); err != nil {
						r.logger.Error("failed to send missing-profile alert to owner",
							slog.String("component", component),
							slog.String("sender_id", msg.SenderID),
							slog.String("session_id", session.ID),
							slog.String("error", err.Error()),
						)
					}
				}
				r.missingProfiles.MarkAlerted(msg.ChannelType, msg.SenderID)
			}
		} else {
			r.missingProfiles.Clear(msg.ChannelType, msg.SenderID)
		}
	}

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
