package users

import (
	"fmt"
	"log/slog"

	"github.com/EdgeJay/haebee-home-butler/internal/workspace"
)

// UserRole represents the permission tier of an authenticated user.
type UserRole string

const (
	UserRoleOwner   UserRole = "owner"
	UserRoleInvited UserRole = "invited"
)

// UserProfile represents the identity and permission set of an authenticated user,
// resolved from workspace/users/USER_<senderID>.md.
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

// Resolver resolves a sender ID to a UserProfile by reading the workspace
// users directory. It is safe for concurrent use.
type Resolver struct {
	logger       *slog.Logger
	workspaceDir string
}

// NewResolver creates a Resolver that looks up profiles under workspaceDir
// (typically "workspace/users").
func NewResolver(workspaceDir string, logger *slog.Logger) *Resolver {
	return &Resolver{
		logger:       logger,
		workspaceDir: workspaceDir,
	}
}

// Resolve returns the UserProfile for senderID by reading
// <workspaceDir>/USER_<senderID>.md. If the file does not exist, it logs a
// structured warning and returns a default invited profile with no permissions.
func (r *Resolver) Resolve(senderID string) UserProfile {
	path := fmt.Sprintf("%s/USER_%s.md", r.workspaceDir, senderID)

	rawMarkdown, err := workspace.ReadFile(path)
	if err != nil {
		r.logger.Warn("user profile not found; using default invited profile",
			slog.String("sender_id", senderID),
			slog.String("path", path),
			slog.String("component", "users.Resolver"),
		)
		return UserProfile{
			SenderID:    senderID,
			DisplayName: "",
			Role:        UserRoleInvited,
			Permissions: nil,
		}
	}

	return UserProfile{
		SenderID:    senderID,
		Role:        UserRoleInvited,
		Permissions: nil,
		RawMarkdown: rawMarkdown,
	}
}
