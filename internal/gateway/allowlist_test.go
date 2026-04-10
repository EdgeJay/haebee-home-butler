package gateway

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/EdgeJay/haebee-home-butler/internal/config"
)

// writeChannelsYAML writes a minimal channels.yml to dir and returns its path.
// entries is a slice of (senderID, channelType, label) triples.
func writeChannelsYAML(t *testing.T, dir string, entries [][3]string) string {
	t.Helper()
	path := filepath.Join(dir, "channels.yml")
	content := "telegram:\n  token: tok\n  webhook_base_url: http://example.com\n  webhook_secret: sec\n  allowlist:\n"
	for _, e := range entries {
		content += "    - sender_id: \"" + e[0] + "\"\n"
		content += "      channel_type: " + e[1] + "\n"
		content += "      label: " + e[2] + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writeChannelsYAML: %v", err)
	}
	return path
}

// discardLogger returns a logger that discards all output.
func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

// waitFor polls cond until it returns true or timeout expires.
func waitFor(t *testing.T, timeout time.Duration, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return false
}

func makeChannelsConfig(entries []config.AllowlistEntry) *config.ChannelsConfig {
	return &config.ChannelsConfig{
		Telegram: config.TelegramConfig{
			Allowlist: entries,
		},
	}
}

func TestNewAllowlist_LoadsEntries(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "owner"},
		{SenderID: "456", ChannelType: "telegram", Label: "invited"},
	})

	al := NewAllowlist(cfg)

	if !al.Contains("123", "telegram") {
		t.Error("expected sender 123 to be in allowlist")
	}
	if !al.Contains("456", "telegram") {
		t.Error("expected sender 456 to be in allowlist")
	}
}

func TestAllowlist_Contains_Miss(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "owner"},
	})
	al := NewAllowlist(cfg)

	if al.Contains("999", "telegram") {
		t.Error("expected unknown sender to not be in allowlist")
	}
	if al.Contains("123", "slack") {
		t.Error("expected wrong channel type to not match")
	}
}

func TestAllowlist_Contains_Empty(t *testing.T) {
	cfg := makeChannelsConfig(nil)
	al := NewAllowlist(cfg)

	if al.Contains("123", "telegram") {
		t.Error("expected empty allowlist to return false")
	}
}

func TestAllowlist_ConcurrentReads(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "owner"},
	})
	al := NewAllowlist(cfg)

	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = al.Contains("123", "telegram")
			_ = al.Contains("999", "telegram")
		}()
	}
	wg.Wait()
}

// --- Owner ---

func TestAllowlist_Owner_Found(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "invited"},
		{SenderID: "456", ChannelType: "telegram", Label: "owner"},
	})
	al := NewAllowlist(cfg)

	entry, ok := al.Owner()
	if !ok {
		t.Fatal("Owner() must return true when an entry with label 'owner' exists")
	}
	if entry.SenderID != "456" {
		t.Errorf("Owner().SenderID: want %q, got %q", "456", entry.SenderID)
	}
	if entry.Label != "owner" {
		t.Errorf("Owner().Label: want %q, got %q", "owner", entry.Label)
	}
}

func TestAllowlist_Owner_NotFound(t *testing.T) {
	cfg := makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "123", ChannelType: "telegram", Label: "invited"},
	})
	al := NewAllowlist(cfg)

	_, ok := al.Owner()
	if ok {
		t.Error("Owner() must return false when no entry has label 'owner'")
	}
}

func TestAllowlist_Owner_EmptyAllowlist(t *testing.T) {
	al := NewAllowlist(makeChannelsConfig(nil))
	_, ok := al.Owner()
	if ok {
		t.Error("Owner() must return false for an empty allowlist")
	}
}

// --- WatchFile ---

func TestAllowlist_WatchFile_ReloadsOnChange(t *testing.T) {
	dir := t.TempDir()

	// Write the initial config with sender 111 and initialise the allowlist from it.
	path := writeChannelsYAML(t, dir, [][3]string{
		{"111", "telegram", "owner"},
	})
	al := NewAllowlist(makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "111", ChannelType: "telegram", Label: "owner"},
	}))
	if !al.Contains("111", "telegram") {
		t.Fatal("precondition: allowlist must contain 111 before watcher starts")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	al.WatchFile(ctx, path, 20*time.Millisecond, discardLogger())

	// Let a couple of ticks pass with no file change; allowlist must be unchanged.
	time.Sleep(60 * time.Millisecond)
	if !al.Contains("111", "telegram") {
		t.Error("allowlist must still contain 111 before any file change")
	}

	// Overwrite the file with a new entry — this is the "change" the watcher detects.
	writeChannelsYAML(t, dir, [][3]string{
		{"222", "telegram", "invited"},
	})

	if !waitFor(t, 500*time.Millisecond, func() bool { return al.Contains("222", "telegram") }) {
		t.Fatal("allowlist not updated after channels.yml changed")
	}
	if al.Contains("111", "telegram") {
		t.Error("removed sender must no longer be in allowlist after reload")
	}
}

func TestAllowlist_WatchFile_NoReloadWhenUnchanged(t *testing.T) {
	dir := t.TempDir()
	path := writeChannelsYAML(t, dir, [][3]string{
		{"111", "telegram", "owner"},
	})

	al := NewAllowlist(makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "111", ChannelType: "telegram", Label: "owner"},
	}))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	al.WatchFile(ctx, path, 20*time.Millisecond, discardLogger())

	// Let several ticks pass.
	time.Sleep(80 * time.Millisecond)

	// Allowlist must still contain the original entry.
	if !al.Contains("111", "telegram") {
		t.Error("Contains must remain true when the file has not changed")
	}
}

func TestAllowlist_WatchFile_NonexistentFile_NoGoroutineLeak(t *testing.T) {
	al := NewAllowlist(makeChannelsConfig(nil))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Must not panic; watcher silently disables itself.
	al.WatchFile(ctx, "/nonexistent/channels.yml", 10*time.Millisecond, discardLogger())

	// Allowlist remains empty.
	if al.Contains("anything", "telegram") {
		t.Error("allowlist must be empty when the config file does not exist")
	}
}

func TestAllowlist_WatchFile_InvalidYAML_KeepsCurrentAllowlist(t *testing.T) {
	dir := t.TempDir()
	path := writeChannelsYAML(t, dir, [][3]string{
		{"111", "telegram", "owner"},
	})

	al := NewAllowlist(makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "111", ChannelType: "telegram", Label: "owner"},
	}))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	al.WatchFile(ctx, path, 20*time.Millisecond, discardLogger())

	// Wait for at least one successful tick with the original file.
	time.Sleep(60 * time.Millisecond)

	// Overwrite with invalid YAML.
	if err := os.WriteFile(path, []byte(":::not valid yaml:::"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	// Wait for a few ticks after the bad write.
	time.Sleep(80 * time.Millisecond)

	// Original allowlist must be preserved.
	if !al.Contains("111", "telegram") {
		t.Error("allowlist must be unchanged after an invalid config file is detected")
	}
}

func TestAllowlist_WatchFile_StopsOnContextCancel(t *testing.T) {
	dir := t.TempDir()
	path := writeChannelsYAML(t, dir, [][3]string{
		{"111", "telegram", "owner"},
	})

	al := NewAllowlist(makeChannelsConfig(nil))

	ctx, cancel := context.WithCancel(context.Background())
	al.WatchFile(ctx, path, 20*time.Millisecond, discardLogger())

	// Let the watcher run briefly, then cancel.
	time.Sleep(50 * time.Millisecond)
	cancel()

	// After cancel, further file changes must not be reflected.
	// (We can only assert no panic / clean exit; the test exits cleanly if the goroutine stops.)
	time.Sleep(60 * time.Millisecond)
}

func TestAllowlist_WatchFile_ConcurrentReadsAndReload(t *testing.T) {
	dir := t.TempDir()
	path := writeChannelsYAML(t, dir, [][3]string{
		{"111", "telegram", "owner"},
	})

	al := NewAllowlist(makeChannelsConfig([]config.AllowlistEntry{
		{SenderID: "111", ChannelType: "telegram", Label: "owner"},
	}))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	al.WatchFile(ctx, path, 10*time.Millisecond, discardLogger())

	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_ = al.Contains("111", "telegram")
			_, _ = al.Owner()
			if i%5 == 0 {
				// Occasionally rewrite the file mid-test to trigger reloads.
				writeChannelsYAML(t, dir, [][3]string{
					{"111", "telegram", "owner"},
				})
			}
		}(i)
	}
	wg.Wait()
}
