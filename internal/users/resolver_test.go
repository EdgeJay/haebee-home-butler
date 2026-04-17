package users

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func writeProfileFile(t *testing.T, dir, channelType, senderID, content string) {
	t.Helper()
	path := filepath.Join(dir, "USER_"+channelType+"_"+senderID+".md")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("failed to write profile file: %v", err)
	}
}

func TestNewResolver(t *testing.T) {
	logger := newTestLogger()
	r := NewResolver("/some/dir", logger)
	if r == nil {
		t.Fatal("expected non-nil Resolver")
	}
	if r.workspaceDir != "/some/dir" {
		t.Errorf("workspaceDir: got %q, want %q", r.workspaceDir, "/some/dir")
	}
}

func TestResolve_ProfileExists(t *testing.T) {
	dir := t.TempDir()
	content := "# Alice\nrole: owner"
	writeProfileFile(t, dir, "telegram", "alice123", content)

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("alice123", "telegram", false)

	if profile.SenderID != "alice123" {
		t.Errorf("SenderID: got %q, want %q", profile.SenderID, "alice123")
	}
	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleInvited)
	}
	if profile.RawMarkdown != content {
		t.Errorf("RawMarkdown: got %q, want %q", profile.RawMarkdown, content)
	}
	if profile.Permissions != nil {
		t.Errorf("Permissions: got %v, want nil", profile.Permissions)
	}
}

func TestResolve_ProfileNotFound_ReturnsDefaultInvitedProfile(t *testing.T) {
	dir := t.TempDir()

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("unknown999", "telegram", false)

	if profile.SenderID != "unknown999" {
		t.Errorf("SenderID: got %q, want %q", profile.SenderID, "unknown999")
	}
	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleInvited)
	}
	if profile.DisplayName != "" {
		t.Errorf("DisplayName: got %q, want empty string", profile.DisplayName)
	}
	if profile.Permissions != nil {
		t.Errorf("Permissions: got %v, want nil", profile.Permissions)
	}
	if profile.RawMarkdown != "" {
		t.Errorf("RawMarkdown: got %q, want empty string", profile.RawMarkdown)
	}
}

func TestResolve_NonexistentWorkspaceDir_ReturnsDefaultProfile(t *testing.T) {
	r := NewResolver("/nonexistent/path", newTestLogger())
	profile := r.Resolve("bob", "telegram", false)

	if profile.SenderID != "bob" {
		t.Errorf("SenderID: got %q, want %q", profile.SenderID, "bob")
	}
	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleInvited)
	}
}

func TestResolve_EmptyProfileFile(t *testing.T) {
	dir := t.TempDir()
	writeProfileFile(t, dir, "telegram", "empty_user", "")

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("empty_user", "telegram", false)

	if profile.SenderID != "empty_user" {
		t.Errorf("SenderID: got %q, want %q", profile.SenderID, "empty_user")
	}
	if profile.RawMarkdown != "" {
		t.Errorf("RawMarkdown: got %q, want empty string", profile.RawMarkdown)
	}
	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleInvited)
	}
}

func TestResolve_ProfileNotFound_LogsWarning(t *testing.T) {
	dir := t.TempDir()

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	r := NewResolver(dir, logger)
	r.Resolve("ghost", "telegram", false)

	output := buf.String()
	if !strings.Contains(strings.ToUpper(output), "WARN") {
		t.Errorf("expected a WARN log entry, got: %s", output)
	}
	if !strings.Contains(output, "ghost") {
		t.Errorf("expected sender_id in warning log, got: %s", output)
	}
}

func TestResolve_ConcurrentAccess(t *testing.T) {
	dir := t.TempDir()
	writeProfileFile(t, dir, "telegram", "concurrent_user", "# Concurrent User")

	r := NewResolver(dir, newTestLogger())

	done := make(chan struct{}, 10)
	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			profile := r.Resolve("concurrent_user", "telegram", false)
			if profile.SenderID != "concurrent_user" {
				t.Errorf("SenderID: got %q, want %q", profile.SenderID, "concurrent_user")
			}
		}()
	}
	for i := 0; i < 10; i++ {
		<-done
	}
}

// --- Owner path tests (T008) ---

// TestResolve_Owner_ProfileWithPermissions verifies that isOwner=true with a profile
// file containing explicit permissions returns UserRoleOwner with those permissions.
func TestResolve_Owner_ProfileWithPermissions(t *testing.T) {
	dir := t.TempDir()
	content := "## Identity\n- **Display Name**: Boss\n- **Role**: owner\n\n## Permissions\n- manage_users\n- run_automations\n"
	writeProfileFile(t, dir, "telegram", "owner1", content)

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("owner1", "telegram", true)

	if profile.SenderID != "owner1" {
		t.Errorf("SenderID: got %q, want %q", profile.SenderID, "owner1")
	}
	if profile.Role != UserRoleOwner {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleOwner)
	}
	if profile.DisplayName != "Boss" {
		t.Errorf("DisplayName: got %q, want %q", profile.DisplayName, "Boss")
	}
	want := []string{"manage_users", "run_automations"}
	if len(profile.Permissions) != len(want) {
		t.Fatalf("Permissions len: got %d, want %d (%v)", len(profile.Permissions), len(want), profile.Permissions)
	}
	for i, p := range want {
		if profile.Permissions[i] != p {
			t.Errorf("Permissions[%d]: got %q, want %q", i, profile.Permissions[i], p)
		}
	}
}

// TestResolve_Owner_MissingProfile verifies that isOwner=true with a missing profile
// file returns UserRoleOwner, Permissions=["*"], and logs a WARN.
func TestResolve_Owner_MissingProfile(t *testing.T) {
	dir := t.TempDir()

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	r := NewResolver(dir, logger)
	profile := r.Resolve("owner1", "telegram", true)

	if profile.SenderID != "owner1" {
		t.Errorf("SenderID: got %q, want %q", profile.SenderID, "owner1")
	}
	if profile.Role != UserRoleOwner {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleOwner)
	}
	if len(profile.Permissions) != 1 || profile.Permissions[0] != "*" {
		t.Errorf("Permissions: got %v, want [\"*\"]", profile.Permissions)
	}

	output := buf.String()
	if !strings.Contains(strings.ToUpper(output), "WARN") {
		t.Errorf("expected a WARN log entry, got: %s", output)
	}
	if !strings.Contains(output, "owner1") {
		t.Errorf("expected sender_id in warning log, got: %s", output)
	}
}

// TestResolve_Owner_ProfileDeclaredRoleInvited verifies that isOwner=true overrides a
// profile file that declares role: invited, always returning UserRoleOwner.
func TestResolve_Owner_ProfileDeclaredRoleInvited(t *testing.T) {
	dir := t.TempDir()
	content := "## Identity\n- **Display Name**: Sneaky\n- **Role**: invited\n\n## Permissions\n- view_status\n"
	writeProfileFile(t, dir, "telegram", "owner1", content)

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("owner1", "telegram", true)

	if profile.Role != UserRoleOwner {
		t.Errorf("Role: got %q, want %q — isOwner must override file declaration", profile.Role, UserRoleOwner)
	}
	// Permissions from the file are still used.
	if len(profile.Permissions) != 1 || profile.Permissions[0] != "view_status" {
		t.Errorf("Permissions: got %v, want [\"view_status\"]", profile.Permissions)
	}
}

// --- Non-owner allowed-sender path tests (T012) ---

// TestResolve_NonOwner_ProfileDeclaredRoleOwner verifies that a profile file declaring
// role: owner is capped to UserRoleInvited for non-owner senders (FR-004a).
func TestResolve_NonOwner_ProfileDeclaredRoleOwner(t *testing.T) {
	dir := t.TempDir()
	content := "## Identity\n- **Display Name**: Impostor\n- **Role**: owner\n\n## Permissions\n- view_status\n"
	writeProfileFile(t, dir, "telegram", "alice456", content)

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("alice456", "telegram", false)

	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q — non-owner must be capped at invited even if file declares owner", profile.Role, UserRoleInvited)
	}
	if profile.DisplayName != "Impostor" {
		t.Errorf("DisplayName: got %q, want %q", profile.DisplayName, "Impostor")
	}
}

// TestResolve_NonOwner_ProfileWithPermissions verifies that an allowed non-owner sender
// with an existing profile file gets the permissions declared in that file.
func TestResolve_NonOwner_ProfileWithPermissions(t *testing.T) {
	dir := t.TempDir()
	content := "## Identity\n- **Display Name**: Bob\n- **Role**: invited\n\n## Permissions\n- view_status\n- send_commands\n"
	writeProfileFile(t, dir, "telegram", "bob789", content)

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("bob789", "telegram", false)

	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleInvited)
	}
	if profile.DisplayName != "Bob" {
		t.Errorf("DisplayName: got %q, want %q", profile.DisplayName, "Bob")
	}
	want := []string{"view_status", "send_commands"}
	if len(profile.Permissions) != len(want) {
		t.Fatalf("Permissions len: got %d, want %d (%v)", len(profile.Permissions), len(want), profile.Permissions)
	}
	for i, p := range want {
		if profile.Permissions[i] != p {
			t.Errorf("Permissions[%d]: got %q, want %q", i, profile.Permissions[i], p)
		}
	}
}

// TestResolve_NonOwner_MissingProfile verifies that a missing profile file for a
// non-owner sender returns nil permissions and logs a WARN.
func TestResolve_NonOwner_MissingProfile(t *testing.T) {
	dir := t.TempDir()

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	r := NewResolver(dir, logger)
	profile := r.Resolve("charlie000", "telegram", false)

	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleInvited)
	}
	if profile.Permissions != nil {
		t.Errorf("Permissions: got %v, want nil", profile.Permissions)
	}

	output := buf.String()
	if !strings.Contains(strings.ToUpper(output), "WARN") {
		t.Errorf("expected a WARN log entry, got: %s", output)
	}
	if !strings.Contains(output, "charlie000") {
		t.Errorf("expected sender_id in warning log, got: %s", output)
	}
}
