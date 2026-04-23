package memory

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// --- NewUserMemoryStore threshold defaulting ---

func TestNewUserMemoryStore_ThresholdDefault(t *testing.T) {
	cases := []int{0, -1, -100}
	for _, v := range cases {
		s := NewUserMemoryStore("/tmp/workspace", v)
		if s.summaryThreshold != defaultSummaryThreshold {
			t.Errorf("NewUserMemoryStore(threshold=%d): want %d, got %d",
				v, defaultSummaryThreshold, s.summaryThreshold)
		}
	}
}

func TestNewUserMemoryStore_ExplicitThreshold(t *testing.T) {
	s := NewUserMemoryStore("/tmp/workspace", 5)
	if s.SummaryThreshold() != 5 {
		t.Errorf("expected SummaryThreshold()=5, got %d", s.SummaryThreshold())
	}
}

// --- Path format ---

func TestMemoryFilePath_Format(t *testing.T) {
	s := NewUserMemoryStore("/ws", 20)
	got := s.MemoryFilePath("telegram", "user123")
	want := filepath.Join("/ws", "memory", "MEMORY_telegram_user123.md")
	if got != want {
		t.Errorf("MemoryFilePath: want %q, got %q", want, got)
	}
}

func TestDailyLogFilePath_Format(t *testing.T) {
	s := NewUserMemoryStore("/ws", 20)
	got := s.DailyLogFilePath("telegram", "user123", "2026-04-23")
	want := filepath.Join("/ws", "memory", "MEMORY_telegram_user123_2026-04-23.md")
	if got != want {
		t.Errorf("DailyLogFilePath: want %q, got %q", want, got)
	}
}

// --- ReadFacts ---

func TestReadFacts_AbsentFile_ReturnsEmpty(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	got := s.ReadFacts("telegram", "nobody")
	if got != "" {
		t.Errorf("expected empty string for absent file, got %q", got)
	}
}

func TestReadFacts_PresentFile_ReturnsContent(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	// Write a file at the expected path.
	memDir := filepath.Join(dir, "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# User Memory — alice (telegram)\n\n- [2026-04-23] Preferred name: Alice\n"
	path := s.MemoryFilePath("telegram", "alice")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	got := s.ReadFacts("telegram", "alice")
	if got != content {
		t.Errorf("ReadFacts: want %q, got %q", content, got)
	}
}

// --- AppendFacts ---

func TestAppendFacts_CreatesDirectoryAndFile(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	facts := []DurableFact{
		{Date: "2026-04-23", Content: "Preferred name: Bob"},
	}
	if err := s.AppendFacts("telegram", "bob", facts); err != nil {
		t.Fatalf("AppendFacts returned error: %v", err)
	}

	path := s.MemoryFilePath("telegram", "bob")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected file to exist at %s: %v", path, err)
	}
}

func TestAppendFacts_WritesHeaderAndBullet(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	facts := []DurableFact{
		{Date: "2026-04-23", Content: "Favourite colour: blue"},
	}
	if err := s.AppendFacts("telegram", "carol", facts); err != nil {
		t.Fatalf("AppendFacts: %v", err)
	}

	data, err := os.ReadFile(s.MemoryFilePath("telegram", "carol"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "# User Memory — carol (telegram)") {
		t.Errorf("missing header; got:\n%s", content)
	}
	if !strings.Contains(content, "- [2026-04-23] Favourite colour: blue") {
		t.Errorf("missing fact bullet; got:\n%s", content)
	}
}

func TestAppendFacts_AppendsOnSubsequentCalls(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	if err := s.AppendFacts("telegram", "dave", []DurableFact{
		{Date: "2026-04-23", Content: "First fact"},
	}); err != nil {
		t.Fatalf("first AppendFacts: %v", err)
	}
	if err := s.AppendFacts("telegram", "dave", []DurableFact{
		{Date: "2026-04-24", Content: "Second fact"},
	}); err != nil {
		t.Fatalf("second AppendFacts: %v", err)
	}

	data, _ := os.ReadFile(s.MemoryFilePath("telegram", "dave"))
	content := string(data)

	// Header must appear exactly once.
	if count := strings.Count(content, "# User Memory"); count != 1 {
		t.Errorf("expected header once, found %d times in:\n%s", count, content)
	}
	if !strings.Contains(content, "First fact") {
		t.Errorf("missing first fact; got:\n%s", content)
	}
	if !strings.Contains(content, "Second fact") {
		t.Errorf("missing second fact; got:\n%s", content)
	}
}

func TestAppendFacts_EmptyContentSkipped(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	facts := []DurableFact{
		{Date: "2026-04-23", Content: "   "},
		{Date: "2026-04-23", Content: ""},
	}
	if err := s.AppendFacts("telegram", "eve", facts); err != nil {
		t.Fatalf("AppendFacts: %v", err)
	}

	// No file should be created when all facts are empty.
	if _, err := os.Stat(s.MemoryFilePath("telegram", "eve")); !os.IsNotExist(err) {
		t.Errorf("expected no file for all-empty facts, but file exists")
	}
}

// --- AppendDailySummary ---

func TestAppendDailySummary_CreatesLogWithHeaderAndSession(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	summary := SessionSummary{
		Time:    "14:35",
		Bullets: []string{"Discussed grocery list", "User confirmed preferred store"},
	}
	if err := s.AppendDailySummary("telegram", "frank", summary); err != nil {
		t.Fatalf("AppendDailySummary: %v", err)
	}

	date := time.Now().Format("2006-01-02")
	path := s.DailyLogFilePath("telegram", "frank", date)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	content := string(data)

	if !strings.Contains(content, "# Memory Log — "+date) {
		t.Errorf("missing date header; got:\n%s", content)
	}
	if !strings.Contains(content, "## Session 14:35") {
		t.Errorf("missing session heading; got:\n%s", content)
	}
	if !strings.Contains(content, "- Discussed grocery list") {
		t.Errorf("missing first bullet; got:\n%s", content)
	}
	if !strings.Contains(content, "- User confirmed preferred store") {
		t.Errorf("missing second bullet; got:\n%s", content)
	}
}

func TestAppendDailySummary_EmptyBulletsSkipped(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	summary := SessionSummary{
		Time:    "10:00",
		Bullets: []string{"", "  "},
	}
	if err := s.AppendDailySummary("telegram", "grace", summary); err != nil {
		t.Fatalf("AppendDailySummary: %v", err)
	}

	date := time.Now().Format("2006-01-02")
	path := s.DailyLogFilePath("telegram", "grace", date)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("expected no file for all-empty bullets, but file exists")
	}
}

func TestAppendDailySummary_AppendsTwoSessions(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	if err := s.AppendDailySummary("telegram", "henry", SessionSummary{
		Time:    "09:00",
		Bullets: []string{"Morning session"},
	}); err != nil {
		t.Fatalf("first AppendDailySummary: %v", err)
	}
	if err := s.AppendDailySummary("telegram", "henry", SessionSummary{
		Time:    "18:00",
		Bullets: []string{"Evening session"},
	}); err != nil {
		t.Fatalf("second AppendDailySummary: %v", err)
	}

	date := time.Now().Format("2006-01-02")
	data, _ := os.ReadFile(s.DailyLogFilePath("telegram", "henry", date))
	content := string(data)

	// Header must appear exactly once.
	if count := strings.Count(content, "# Memory Log"); count != 1 {
		t.Errorf("expected header once, found %d times in:\n%s", count, content)
	}
	if !strings.Contains(content, "## Session 09:00") {
		t.Errorf("missing morning session heading; got:\n%s", content)
	}
	if !strings.Contains(content, "## Session 18:00") {
		t.Errorf("missing evening session heading; got:\n%s", content)
	}
}
