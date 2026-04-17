package users

import (
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
	"github.com/EdgeJay/haebee-home-butler/internal/workspace"
)

// UserRole represents the permission tier of an authenticated user.
type UserRole string

const (
	UserRoleOwner   UserRole = "owner"
	UserRoleInvited UserRole = "invited"
)

// UserProfile represents the identity and permission set of an authenticated user,
// resolved from workspace/users/USER_<platform>_<senderID>.md.
type UserProfile struct {
	// SenderID is the channel-native sender ID (must match the filename).
	SenderID string

	// Platform is the messaging platform (e.g. "telegram").
	Platform config.ChannelType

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

// Resolve returns the UserProfile for senderID on channelType.
//
// isOwner must be true when the caller has determined that senderID matches the
// owner_id field in the channel configuration. When true, the returned profile
// always carries UserRoleOwner regardless of what the profile file declares.
//
// channelType is used to construct the platform prefix in the filename
// (e.g. "telegram" → USER_telegram_<senderID>.md).
//
// Resolve is safe for concurrent use.
func (r *Resolver) Resolve(senderID string, channelType config.ChannelType, isOwner bool) UserProfile {
	path := filepath.Join(r.workspaceDir, "USER_"+channelType.String()+"_"+senderID+".md")

	rawMarkdown, err := workspace.ReadFile(path)
	if err != nil {
		if isOwner {
			r.logger.Warn("owner profile not found; granting wildcard permissions",
				slog.String("sender_id", senderID),
				slog.String("path", path),
				slog.String("component", "users.Resolver"),
			)
			return UserProfile{
				SenderID:    senderID,
				Platform:    channelType,
				Role:        UserRoleOwner,
				Permissions: []string{"*"},
			}
		}
		r.logger.Warn("user profile not found; using default invited profile",
			slog.String("sender_id", senderID),
			slog.String("path", path),
			slog.String("component", "users.Resolver"),
		)
		return UserProfile{
			SenderID:    senderID,
			Platform:    channelType,
			Role:        UserRoleInvited,
			Permissions: nil,
		}
	}

	profile := parseProfile(rawMarkdown)
	profile.SenderID = senderID
	profile.Platform = channelType
	profile.RawMarkdown = rawMarkdown

	if isOwner {
		profile.Role = UserRoleOwner
	} else if profile.Role == UserRoleOwner {
		// FR-004a: a non-owner profile declaring role: owner is capped to invited.
		profile.Role = UserRoleInvited
	}

	return profile
}

// parseProfile parses DisplayName, Role, and Permissions from Markdown profile content.
// It scans line by line, detecting ## sections and extracting structured fields.
// Role defaults to UserRoleInvited when no valid role is found in the file.
func parseProfile(content string) UserProfile {
	profile := UserProfile{Role: UserRoleInvited}
	var section string

	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimRight(line, "\r")

		// Detect section headings (## SectionName).
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimPrefix(line, "## ")
			continue
		}

		switch section {
		case "Identity":
			if strings.HasPrefix(line, "- **Display Name**: ") {
				profile.DisplayName = strings.TrimSpace(strings.TrimPrefix(line, "- **Display Name**: "))
			} else if strings.HasPrefix(line, "- **Role**: ") {
				roleVal := strings.TrimSpace(strings.TrimPrefix(line, "- **Role**: "))
				profile.Role = UserRole(roleVal)
			}
		case "Permissions":
			// Skip HTML comment lines.
			if strings.Contains(line, "<!--") {
				continue
			}
			// Collect plain bullet items; skip bold entries (- **...).
			if strings.HasPrefix(line, "- ") && !strings.HasPrefix(line, "- **") {
				perm := strings.TrimSpace(strings.TrimPrefix(line, "- "))
				if perm != "" {
					profile.Permissions = append(profile.Permissions, perm)
				}
			}
		}
	}

	return profile
}
