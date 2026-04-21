package memory

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func TestLoad_AllFilesPresent(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "SOUL.md", "## Who You Are\nI am a test butler.\n## Tone\ncalm")
	writeFile(t, dir, "AGENTS.md", "## Every Session\n- [ ] Greet the user.")
	writeFile(t, dir, "IDENTITY.md", "## Identity\n- **Name**: TestBot")

	var buf bytes.Buffer
	cfg, err := Load(dir, newTestLogger(&buf))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	logs := buf.String()
	if strings.Count(logs, "loaded_from_disk") != 3 {
		t.Errorf("expected 3 loaded_from_disk log entries, got:\n%s", logs)
	}
	if cfg.Soul.WhoYouAre == "" {
		t.Error("Soul.WhoYouAre: expected non-empty")
	}
	if cfg.Procedures.EverySession == "" {
		t.Error("Procedures.EverySession: expected non-empty")
	}
	if cfg.Identity.Name == "" {
		t.Error("Identity.Name: expected non-empty")
	}
}

func TestLoad_AllFilesMissing(t *testing.T) {
	dir := t.TempDir()

	var buf bytes.Buffer
	cfg, err := Load(dir, newTestLogger(&buf))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	logs := buf.String()
	if strings.Count(logs, "created_from_template") != 3 {
		t.Errorf("expected 3 created_from_template log entries, got:\n%s", logs)
	}
	// Files must have been written to disk
	for _, name := range []string{"SOUL.md", "AGENTS.md", "IDENTITY.md"} {
		path := filepath.Join(dir, name)
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			t.Errorf("expected %s to be created on disk", name)
		}
	}
	if cfg.Soul.WhoYouAre == "" {
		t.Error("Soul.WhoYouAre: expected non-empty after template creation")
	}
	if cfg.Procedures.EverySession == "" {
		t.Error("Procedures.EverySession: expected non-empty after template creation")
	}
	if cfg.Identity.Name == "" {
		t.Error("Identity.Name: expected non-empty after template creation")
	}
}

func TestLoad_SOULMDEmpty_FallbackAndNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	// Write empty SOUL.md
	writeFile(t, dir, "SOUL.md", "")
	writeFile(t, dir, "AGENTS.md", "## Every Session\n- [ ] Greet.")
	writeFile(t, dir, "IDENTITY.md", "## Identity\n- **Name**: Haebee")

	var buf bytes.Buffer
	cfg, err := Load(dir, newTestLogger(&buf))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	logs := buf.String()
	if !strings.Contains(logs, "fallback_to_default") {
		t.Errorf("expected fallback_to_default in logs, got:\n%s", logs)
	}
	// Empty file must NOT be overwritten
	data, _ := os.ReadFile(filepath.Join(dir, "SOUL.md"))
	if strings.TrimSpace(string(data)) != "" {
		t.Error("empty SOUL.md must not be overwritten by Load")
	}
	// WorkspaceConfig must still have content (from embedded template)
	if cfg.Soul.WhoYouAre == "" {
		t.Error("Soul.WhoYouAre: expected non-empty even for empty file (fallback)")
	}
	if cfg.Procedures.EverySession == "" {
		t.Error("Procedures.EverySession: expected non-empty")
	}
	if cfg.Identity.Name == "" {
		t.Error("Identity.Name: expected non-empty")
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("writeFile %s: %v", name, err)
	}
}
