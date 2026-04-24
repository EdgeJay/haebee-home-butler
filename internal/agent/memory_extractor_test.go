package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// TestExtractAndPersist_ThresholdExceeded_SummaryWritten verifies that when the
// session turn count exceeds the summary threshold, a daily log file is written.
func TestExtractAndPersist_ThresholdExceeded_SummaryWritten(t *testing.T) {
	// stub returns the same bullet for both LLM calls (fact + summary).
	stub := &stubOllamaClient{reply: "- Discussed wake-up time"}
	e, memStore, historyStore := newTestExtractor(t, stub) // threshold=5

	// Seed 6 turns (3 exchanges) — exceeds threshold of 5.
	for i := range 3 {
		historyStore.Append("s1",
			"user message "+string(rune('A'+i)),
			"assistant reply "+string(rune('A'+i)),
		)
	}

	e.ExtractAndPersist(context.Background(), "telegram", "dave", "s1", "morning", "good morning")

	date := time.Now().Format("2006-01-02")
	logPath := memStore.DailyLogFilePath("telegram", "dave", date)
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("expected daily log file at %s: %v", logPath, err)
	}
	if !strings.Contains(string(data), "Discussed wake-up time") {
		t.Errorf("daily log missing summary bullet; got:\n%s", string(data))
	}
}

// TestExtractAndPersist_ThresholdNotExceeded_NoSummary verifies that when the
// session turn count is at or below the threshold, no daily log file is written.
func TestExtractAndPersist_ThresholdNotExceeded_NoSummary(t *testing.T) {
	stub := &stubOllamaClient{reply: "- Some fact"}
	e, memStore, historyStore := newTestExtractor(t, stub) // threshold=5

	// Only 2 turns — below threshold.
	historyStore.Append("s1", "hello", "hi")

	e.ExtractAndPersist(context.Background(), "telegram", "eve", "s1", "what time is it", "it's noon")

	date := time.Now().Format("2006-01-02")
	logPath := memStore.DailyLogFilePath("telegram", "eve", date)
	if _, err := os.Stat(logPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no daily log file below threshold, but file exists at %s", logPath)
	}
}

// --- extractNameFromFacts ---

func TestExtractNameFromFacts_PrefixPatterns(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "preferred name is",
			content: "Preferred name is Alice",
			want:    "Alice",
		},
		{
			name:    "name is",
			content: "name is Bob",
			want:    "Bob",
		},
		{
			name:    "called",
			content: "called Charlie",
			want:    "Charlie",
		},
		{
			name:    "goes by",
			content: "goes by Dave",
			want:    "Dave",
		},
		{
			name:    "wants to be called",
			content: "wants to be called Eve",
			want:    "Eve",
		},
		{
			name:    "likes to be called",
			content: "likes to be called Frank",
			want:    "Frank",
		},
		{
			name:    "mixed case prefix",
			content: "NAME IS Grace",
			want:    "Grace",
		},
		{
			name:    "prefix embedded in sentence",
			content: "User's preferred name is Henry",
			want:    "Henry",
		},
		{
			name:    "trailing punctuation stripped",
			content: "preferred name is Iris.",
			want:    "Iris",
		},
		{
			name:    "no matching pattern",
			content: "Favourite colour: blue",
			want:    "",
		},
		{
			name:    "empty content",
			content: "",
			want:    "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			facts := []memory.DurableFact{{Date: "2026-04-24", Content: tc.content}}
			got := extractNameFromFacts(facts)
			if got != tc.want {
				t.Errorf("extractNameFromFacts(%q): want %q, got %q", tc.content, tc.want, got)
			}
		})
	}
}

func TestExtractNameFromFacts_EmptySlice(t *testing.T) {
	if got := extractNameFromFacts(nil); got != "" {
		t.Errorf("extractNameFromFacts(nil): want empty, got %q", got)
	}
}

func TestExtractNameFromFacts_NameTooLong_Discarded(t *testing.T) {
	longName := strings.Repeat("A", 101)
	facts := []memory.DurableFact{{Date: "2026-04-24", Content: "preferred name is " + longName}}
	if got := extractNameFromFacts(facts); got != "" {
		t.Errorf("extractNameFromFacts with overlong name: want empty, got %q", got)
	}
}

func TestExtractNameFromFacts_FirstMatchReturned(t *testing.T) {
	facts := []memory.DurableFact{
		{Date: "2026-04-24", Content: "Favourite colour: blue"},
		{Date: "2026-04-24", Content: "preferred name is Jack"},
		{Date: "2026-04-24", Content: "preferred name is Jill"},
	}
	got := extractNameFromFacts(facts)
	if got != "Jack" {
		t.Errorf("extractNameFromFacts: want first match %q, got %q", "Jack", got)
	}
}

// --- name-save pipeline in ExtractAndPersist ---

func TestExtractAndPersist_NameFactSaved(t *testing.T) {
	stub := &stubOllamaClient{reply: "- preferred name is Kate"}
	e, memStore, _ := newTestExtractor(t, stub)

	e.ExtractAndPersist(context.Background(), "telegram", "kate", "s1", "call me Kate", "Sure!")

	got := memStore.ReadPreferredName("telegram", "kate")
	if got != "Kate" {
		t.Errorf("ReadPreferredName after ExtractAndPersist: want %q, got %q", "Kate", got)
	}
}

func TestExtractAndPersist_NameAlreadyStored_NotOverwritten(t *testing.T) {
	stub := &stubOllamaClient{reply: "- preferred name is NewName"}
	e, memStore, _ := newTestExtractor(t, stub)

	// Pre-store a name.
	if err := memStore.WritePreferredName("telegram", "lara", "Lara"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}

	e.ExtractAndPersist(context.Background(), "telegram", "lara", "s1", "hi", "hello")

	got := memStore.ReadPreferredName("telegram", "lara")
	if got != "Lara" {
		t.Errorf("ReadPreferredName: existing name overwritten; want %q, got %q", "Lara", got)
	}
	// Section heading must appear exactly once.
	content := memStore.ReadFacts("telegram", "lara")
	if count := strings.Count(content, "## Preferred Name"); count != 1 {
		t.Errorf("expected section heading once, found %d times; content:\n%s", count, content)
	}
}

func TestExtractAndPersist_NoNameFact_NoPreferredNameSaved(t *testing.T) {
	stub := &stubOllamaClient{reply: "- Favourite colour: red"}
	e, memStore, _ := newTestExtractor(t, stub)

	e.ExtractAndPersist(context.Background(), "telegram", "mike", "s1", "hi", "hello")

	if got := memStore.ReadPreferredName("telegram", "mike"); got != "" {
		t.Errorf("ReadPreferredName: want empty when no name fact, got %q", got)
	}
}

// TestExtractAndPersist_WriteError_DoesNotPanic verifies that an AppendFacts
// write error is handled gracefully — no panic, error logged.
func TestExtractAndPersist_WriteError_DoesNotPanic(t *testing.T) {
	ws := t.TempDir()
	// Create a regular file at the memory directory path so MkdirAll fails.
	if err := os.WriteFile(filepath.Join(ws, "memory"), []byte{}, 0o644); err != nil {
		t.Fatalf("setup: %v", err)
	}

	stub := &stubOllamaClient{reply: "- A fact that cannot be written"}
	memStore := memory.NewUserMemoryStore(ws, 5)
	historyStore := memory.NewChatHistoryStore(50)
	logger := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	e := NewMemoryExtractor(stub, memStore, historyStore, logger)

	// Must not panic even when the write fails.
	e.ExtractAndPersist(context.Background(), "telegram", "frank", "s1", "hello", "hi")
}
