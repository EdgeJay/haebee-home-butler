package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/EdgeJay/haebee-home-butler/internal/memory"
)

// newTestExtractor builds a MemoryExtractor with a real UserMemoryStore backed
// by t.TempDir() and a fresh ChatHistoryStore. The caller receives both stores
// so they can seed history and inspect written files.
func newTestExtractor(
	t *testing.T,
	stub *stubOllamaClient,
) (*MemoryExtractor, *memory.UserMemoryStore, *memory.ChatHistoryStore) {
	t.Helper()
	memStore := memory.NewUserMemoryStore(t.TempDir(), 5)
	historyStore := memory.NewChatHistoryStore(50)
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	return NewMemoryExtractor(stub, memStore, historyStore, logger), memStore, historyStore
}

// TestExtractAndPersist_NoFactsReturned verifies that when the LLM returns an
// empty response, AppendFacts is never called (no file is created).
func TestExtractAndPersist_NoFactsReturned(t *testing.T) {
	stub := &stubOllamaClient{reply: ""}
	e, memStore, _ := newTestExtractor(t, stub)

	e.ExtractAndPersist(context.Background(), "telegram", "alice", "s1", "hello", "hi there")

	path := memStore.MemoryFilePath("telegram", "alice")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no memory file when LLM returns empty, but file exists at %s", path)
	}
}

// TestExtractAndPersist_FactsWritten verifies that a bullet-list LLM response
// is parsed and written to the user's permanent memory file.
func TestExtractAndPersist_FactsWritten(t *testing.T) {
	stub := &stubOllamaClient{reply: "- Preferred name: Bob\n- Favourite colour: green"}
	e, memStore, _ := newTestExtractor(t, stub)

	e.ExtractAndPersist(context.Background(), "telegram", "bob", "s1", "call me Bob", "Sure, Bob!")

	data, err := os.ReadFile(memStore.MemoryFilePath("telegram", "bob"))
	if err != nil {
		t.Fatalf("expected memory file to be created: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "Preferred name: Bob") {
		t.Errorf("missing first fact; got:\n%s", content)
	}
	if !strings.Contains(content, "Favourite colour: green") {
		t.Errorf("missing second fact; got:\n%s", content)
	}
}

// TestExtractAndPersist_LLMError_NoWrite verifies that when the LLM call
// returns an error, neither AppendFacts nor AppendDailySummary is called.
func TestExtractAndPersist_LLMError_NoWrite(t *testing.T) {
	stub := &stubOllamaClient{err: errors.New("connection refused")}
	e, memStore, _ := newTestExtractor(t, stub)

	// Must not panic.
	e.ExtractAndPersist(context.Background(), "telegram", "carol", "s1", "hello", "hi")

	path := memStore.MemoryFilePath("telegram", "carol")
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no memory file on LLM error, but file exists at %s", path)
	}
}
