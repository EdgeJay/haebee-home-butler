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

func writeProfileFile(t *testing.T, dir, senderID, content string) {
	t.Helper()
	path := filepath.Join(dir, "USER_"+senderID+".md")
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
	writeProfileFile(t, dir, "alice123", content)

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("alice123")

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
	profile := r.Resolve("unknown999")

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
	profile := r.Resolve("bob")

	if profile.SenderID != "bob" {
		t.Errorf("SenderID: got %q, want %q", profile.SenderID, "bob")
	}
	if profile.Role != UserRoleInvited {
		t.Errorf("Role: got %q, want %q", profile.Role, UserRoleInvited)
	}
}

func TestResolve_EmptyProfileFile(t *testing.T) {
	dir := t.TempDir()
	writeProfileFile(t, dir, "empty_user", "")

	r := NewResolver(dir, newTestLogger())
	profile := r.Resolve("empty_user")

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
	r.Resolve("ghost")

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
	writeProfileFile(t, dir, "concurrent_user", "# Concurrent User")

	r := NewResolver(dir, newTestLogger())

	done := make(chan struct{}, 10)
	for i := 0; i < 10; i++ {
		go func() {
			defer func() { done <- struct{}{} }()
			profile := r.Resolve("concurrent_user")
			if profile.SenderID != "concurrent_user" {
				t.Errorf("SenderID: got %q, want %q", profile.SenderID, "concurrent_user")
			}
		}()
	}
	for i := 0; i < 10; i++ {
		<-done
	}
}
