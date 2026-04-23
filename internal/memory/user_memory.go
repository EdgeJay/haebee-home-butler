package memory

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const defaultSummaryThreshold = 20

// DurableFact is a single piece of user information extracted from a
// conversation exchange, ready to be appended to a permanent memory file.
type DurableFact struct {
	Date    string // ISO date YYYY-MM-DD; never empty
	Content string // Fact text, trimmed whitespace; never empty
}

// SessionSummary is a concise multi-bullet summary of a single session's key
// exchanges, ready to be appended to a daily memory log file.
type SessionSummary struct {
	Time    string   // HH:MM (local time); becomes the "## Session HH:MM" heading
	Bullets []string // 1–5 non-empty bullet strings summarising the session
}

// UserMemoryStore manages per-user permanent memory files and daily session
// logs in the workspace memory directory. It is safe for concurrent use.
type UserMemoryStore struct {
	workspaceDir     string
	summaryThreshold int
	mutexes          sync.Map // keyed by "<channelType>_<senderID>", value *sync.Mutex
}

// NewUserMemoryStore constructs an empty store rooted at workspaceDir.
// If summaryThreshold is less than 1 it defaults to 20.
func NewUserMemoryStore(workspaceDir string, summaryThreshold int) *UserMemoryStore {
	if summaryThreshold < 1 {
		summaryThreshold = defaultSummaryThreshold
	}
	return &UserMemoryStore{
		workspaceDir:     workspaceDir,
		summaryThreshold: summaryThreshold,
	}
}

// SummaryThreshold returns the session turn count above which a daily summary
// is triggered.
func (s *UserMemoryStore) SummaryThreshold() int {
	return s.summaryThreshold
}

// MemoryFilePath returns the absolute path to the permanent memory file for
// the given user: <workspaceDir>/memory/MEMORY_<channelType>_<senderID>.md
func (s *UserMemoryStore) MemoryFilePath(channelType, senderID string) string {
	return filepath.Join(s.workspaceDir, "memory",
		fmt.Sprintf("MEMORY_%s_%s.md", channelType, senderID))
}

// DailyLogFilePath returns the absolute path to the dated daily log file for
// the given user: <workspaceDir>/memory/MEMORY_<channelType>_<senderID>_<date>.md
func (s *UserMemoryStore) DailyLogFilePath(channelType, senderID, date string) string {
	return filepath.Join(s.workspaceDir, "memory",
		fmt.Sprintf("MEMORY_%s_%s_%s.md", channelType, senderID, date))
}

// ReadFacts returns the full content of the permanent memory file for the
// given user. Returns an empty string if the file does not exist. On any
// other read error, logs the error and returns an empty string. Safe for
// concurrent use without acquiring the per-user mutex.
func (s *UserMemoryStore) ReadFacts(channelType, senderID string) string {
	path := s.MemoryFilePath(channelType, senderID)
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			slog.Error("memory: failed to read facts file",
				slog.String("component", "memory.UserMemoryStore"),
				slog.String("path", path),
				slog.String("error", err.Error()),
			)
		}
		return ""
	}
	return string(data)
}

// userMutex returns the per-user mutex for the given key, creating it if needed.
func (s *UserMemoryStore) userMutex(channelType, senderID string) *sync.Mutex {
	key := channelType + "_" + senderID
	v, _ := s.mutexes.LoadOrStore(key, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// AppendFacts appends Durable Fact bullets to the permanent memory file,
// creating the file and the memory/ directory if needed. Facts with empty
// Content (after trimming) are skipped. Safe for concurrent use via a
// per-user mutex.
func (s *UserMemoryStore) AppendFacts(channelType, senderID string, facts []DurableFact) error {
	// Filter empty facts up front to avoid taking the lock needlessly.
	var valid []DurableFact
	for _, f := range facts {
		if strings.TrimSpace(f.Content) != "" {
			valid = append(valid, f)
		}
	}
	if len(valid) == 0 {
		return nil
	}

	path := s.MemoryFilePath(channelType, senderID)
	dir := filepath.Dir(path)

	mu := s.userMutex(channelType, senderID)
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("memory: create directory %s: %w", dir, err)
	}

	// Detect whether the file is new so we can write the header.
	isNew := false
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		isNew = true
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("memory: open facts file %s: %w", path, err)
	}
	defer f.Close()

	if isNew {
		if _, err := fmt.Fprintf(f, "# User Memory — %s (%s)\n\n", senderID, channelType); err != nil {
			return fmt.Errorf("memory: write header to %s: %w", path, err)
		}
	}

	for _, fact := range valid {
		if _, err := fmt.Fprintf(f, "- [%s] %s\n", fact.Date, strings.TrimSpace(fact.Content)); err != nil {
			return fmt.Errorf("memory: write fact to %s: %w", path, err)
		}
	}
	return nil
}

// AppendDailySummary appends a session summary section to the dated daily log
// file, creating the file and memory/ directory if needed. Skips silently if
// summary.Bullets is empty. Safe for concurrent use via a per-user mutex.
func (s *UserMemoryStore) AppendDailySummary(channelType, senderID string, summary SessionSummary) error {
	// Filter empty bullets.
	var bullets []string
	for _, b := range summary.Bullets {
		if strings.TrimSpace(b) != "" {
			bullets = append(bullets, b)
		}
	}
	if len(bullets) == 0 {
		return nil
	}

	date := time.Now().Format("2006-01-02")
	path := s.DailyLogFilePath(channelType, senderID, date)
	dir := filepath.Dir(path)

	mu := s.userMutex(channelType, senderID)
	mu.Lock()
	defer mu.Unlock()

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("memory: create directory %s: %w", dir, err)
	}

	isNew := false
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		isNew = true
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		return fmt.Errorf("memory: open daily log %s: %w", path, err)
	}
	defer f.Close()

	if isNew {
		if _, err := fmt.Fprintf(f, "# Memory Log — %s\n\n", date); err != nil {
			return fmt.Errorf("memory: write header to %s: %w", path, err)
		}
	}

	if _, err := fmt.Fprintf(f, "## Session %s\n", summary.Time); err != nil {
		return fmt.Errorf("memory: write session heading to %s: %w", path, err)
	}
	for _, b := range bullets {
		if _, err := fmt.Fprintf(f, "- %s\n", strings.TrimSpace(b)); err != nil {
			return fmt.Errorf("memory: write bullet to %s: %w", path, err)
		}
	}
	// Blank line between sessions for readability.
	if _, err := fmt.Fprintln(f); err != nil {
		return fmt.Errorf("memory: write separator to %s: %w", path, err)
	}
	return nil
}
