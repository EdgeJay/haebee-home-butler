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
	content := "# User Memory — alice (telegram)\n\n## Facts\n\n- [2026-04-23] Preferred name: Alice\n"
	path := s.MemoryFilePath("telegram", "alice")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	got := s.ReadFacts("telegram", "alice")
	if got != content {
		t.Errorf("ReadFacts: want %q, got %q", content, got)
	}
}

// --- PermanentMemoryFileExists ---

func TestPermanentMemoryFileExists_AbsentFile_ReturnsFalse(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	if s.PermanentMemoryFileExists("telegram", "nobody") {
		t.Error("expected false for absent file, got true")
	}
}

func TestPermanentMemoryFileExists_PresentFile_ReturnsTrue(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	memDir := filepath.Join(dir, "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := s.MemoryFilePath("telegram", "alice")
	if err := os.WriteFile(path, []byte("# User Memory — alice (telegram)\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !s.PermanentMemoryFileExists("telegram", "alice") {
		t.Error("expected true for present file, got false")
	}
}

func TestPermanentMemoryFileExists_TrueAfterAppendFacts(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	if s.PermanentMemoryFileExists("telegram", "bob") {
		t.Fatal("expected false before any write")
	}
	if err := s.AppendFacts("telegram", "bob", []DurableFact{
		{Date: "2026-04-25", Content: "Likes coffee"},
	}); err != nil {
		t.Fatalf("AppendFacts: %v", err)
	}
	if !s.PermanentMemoryFileExists("telegram", "bob") {
		t.Error("expected true after AppendFacts, got false")
	}
}

func TestPermanentMemoryFileExists_TrueAfterWritePreferredName(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	if s.PermanentMemoryFileExists("telegram", "carol") {
		t.Fatal("expected false before any write")
	}
	if err := s.WritePreferredName("telegram", "carol", "Carol"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}
	if !s.PermanentMemoryFileExists("telegram", "carol") {
		t.Error("expected true after WritePreferredName, got false")
	}
}

func TestPermanentMemoryFileExists_IsolatedPerUser(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	if err := s.AppendFacts("telegram", "user1", []DurableFact{
		{Date: "2026-04-25", Content: "Fact for user1"},
	}); err != nil {
		t.Fatalf("AppendFacts: %v", err)
	}

	if !s.PermanentMemoryFileExists("telegram", "user1") {
		t.Error("expected true for user1, got false")
	}
	if s.PermanentMemoryFileExists("telegram", "user2") {
		t.Error("expected false for user2 (different user), got true")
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
	if !strings.Contains(content, "## Facts") {
		t.Errorf("missing facts heading; got:\n%s", content)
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

	// Header and facts heading must appear exactly once each.
	if count := strings.Count(content, "# User Memory"); count != 1 {
		t.Errorf("expected header once, found %d times in:\n%s", count, content)
	}
	if count := strings.Count(content, "## Facts"); count != 1 {
		t.Errorf("expected facts heading once, found %d times in:\n%s", count, content)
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

// --- parsePreferredName ---

func TestParsePreferredName(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    string
	}{
		{
			name:    "empty content",
			content: "",
			want:    "",
		},
		{
			name:    "no section",
			content: "# User Memory — id (telegram)\n\n## Facts\n\n- [2026-04-24] Some fact\n",
			want:    "",
		},
		{
			name:    "section with name",
			content: "# User Memory — id (telegram)\n\n## Preferred Name\n\nAlice\n\n## Facts\n\n- [2026-04-24] Some fact\n",
			want:    "Alice",
		},
		{
			name:    "section name trimmed",
			content: "# User Memory — id (telegram)\n\n## Preferred Name\n\n  Bob  \n\n",
			want:    "Bob",
		},
		{
			name:    "section at end of file no facts",
			content: "# User Memory — id (telegram)\n\n## Preferred Name\n\nCharlie\n",
			want:    "Charlie",
		},
		{
			name:    "section body empty",
			content: "# User Memory — id (telegram)\n\n## Preferred Name\n\n",
			want:    "",
		},
		{
			name:    "section name stops at first line",
			content: "# User Memory — id (telegram)\n\n## Preferred Name\n\nDiana\nExtra line\n",
			want:    "Diana",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parsePreferredName(tc.content)
			if got != tc.want {
				t.Errorf("parsePreferredName: want %q, got %q", tc.want, got)
			}
		})
	}
}

// --- upsertPreferredName ---

func TestUpsertPreferredName(t *testing.T) {
	cases := []struct {
		name        string
		existing    string
		senderID    string
		channelType string
		newName     string
		wantContain []string // substrings that must appear in result
		wantAbsent  []string // substrings that must NOT appear in result
	}{
		{
			name:        "empty file creates header and section",
			existing:    "",
			senderID:    "u1",
			channelType: "telegram",
			newName:     "Alice",
			wantContain: []string{"# User Memory — u1 (telegram)", "## Preferred Name", "Alice"},
		},
		{
			name:        "header only inserts section after header",
			existing:    "# User Memory — u1 (telegram)\n",
			senderID:    "u1",
			channelType: "telegram",
			newName:     "Bob",
			wantContain: []string{"# User Memory — u1 (telegram)", "## Preferred Name", "Bob"},
		},
		{
			name:        "header and facts inserts section before facts",
			existing:    "# User Memory — u1 (telegram)\n\n## Facts\n\n- [2026-04-24] Some fact\n",
			senderID:    "u1",
			channelType: "telegram",
			newName:     "Carol",
			wantContain: []string{"## Preferred Name", "Carol", "## Facts", "- [2026-04-24] Some fact"},
		},
		{
			name:        "facts preserved after section insert",
			existing:    "# User Memory — u1 (telegram)\n\n## Facts\n\n- [2026-04-24] Old fact\n",
			senderID:    "u1",
			channelType: "telegram",
			newName:     "Dave",
			wantContain: []string{"Dave", "## Facts", "Old fact"},
		},
		{
			name:        "existing section name is replaced",
			existing:    "# User Memory — u1 (telegram)\n\n## Preferred Name\n\nOldName\n\n",
			senderID:    "u1",
			channelType: "telegram",
			newName:     "Eve",
			wantContain: []string{"## Preferred Name", "Eve"},
			wantAbsent:  []string{"OldName"},
		},
		{
			name:        "existing section with facts preserves facts",
			existing:    "# User Memory — u1 (telegram)\n\n## Preferred Name\n\nOld\n\n## Facts\n\n- [2026-04-24] Kept fact\n",
			senderID:    "u1",
			channelType: "telegram",
			newName:     "Frank",
			wantContain: []string{"Frank", "## Facts", "Kept fact"},
			wantAbsent:  []string{"Old\n"},
		},
		{
			name:        "header appears exactly once on empty input",
			existing:    "",
			senderID:    "u2",
			channelType: "telegram",
			newName:     "Grace",
			wantContain: []string{"# User Memory — u2 (telegram)"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := upsertPreferredName(tc.existing, tc.senderID, tc.channelType, tc.newName)
			for _, sub := range tc.wantContain {
				if !strings.Contains(got, sub) {
					t.Errorf("want %q in result; got:\n%s", sub, got)
				}
			}
			for _, sub := range tc.wantAbsent {
				if strings.Contains(got, sub) {
					t.Errorf("want %q absent from result; got:\n%s", sub, got)
				}
			}
			// Verify the result round-trips: parsePreferredName should return the new name.
			if parsed := parsePreferredName(got); parsed != tc.newName {
				t.Errorf("round-trip: parsePreferredName(%q) = %q; want %q", got, parsed, tc.newName)
			}
		})
	}
}

func TestUpsertPreferredName_HeaderAppearsOnce(t *testing.T) {
	result := upsertPreferredName("", "u1", "telegram", "Henry")
	if count := strings.Count(result, "# User Memory"); count != 1 {
		t.Errorf("expected header once, found %d times in:\n%s", count, result)
	}
}

func TestUpsertPreferredName_SectionHeadingAppearsOnce(t *testing.T) {
	// Start with a file that already has the section; upsert again.
	first := upsertPreferredName("", "u1", "telegram", "Iris")
	second := upsertPreferredName(first, "u1", "telegram", "Ivy")
	if count := strings.Count(second, "## Preferred Name"); count != 1 {
		t.Errorf("expected section heading once after double-upsert, found %d times in:\n%s", count, second)
	}
}

// --- ReadPreferredName ---

func TestReadPreferredName_AbsentFile(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	got := s.ReadPreferredName("telegram", "nobody")
	if got != "" {
		t.Errorf("ReadPreferredName on absent file: want empty, got %q", got)
	}
}

func TestReadPreferredName_NoSection(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	memDir := filepath.Join(dir, "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# User Memory — u1 (telegram)\n\n## Facts\n\n- [2026-04-24] Some fact\n"
	if err := os.WriteFile(s.MemoryFilePath("telegram", "u1"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got := s.ReadPreferredName("telegram", "u1")
	if got != "" {
		t.Errorf("ReadPreferredName with no section: want empty, got %q", got)
	}
}

func TestReadPreferredName_WithSection(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	memDir := filepath.Join(dir, "memory")
	if err := os.MkdirAll(memDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# User Memory — u1 (telegram)\n\n## Preferred Name\n\nJane\n\n## Facts\n\n- [2026-04-24] Some fact\n"
	if err := os.WriteFile(s.MemoryFilePath("telegram", "u1"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got := s.ReadPreferredName("telegram", "u1")
	if got != "Jane" {
		t.Errorf("ReadPreferredName: want %q, got %q", "Jane", got)
	}
}

// --- WritePreferredName ---

func TestWritePreferredName_EmptyNameIsNoop(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	if err := s.WritePreferredName("telegram", "u1", ""); err != nil {
		t.Fatalf("WritePreferredName with empty name: unexpected error: %v", err)
	}
	if _, err := os.Stat(s.MemoryFilePath("telegram", "u1")); !os.IsNotExist(err) {
		t.Error("WritePreferredName with empty name should not create a file")
	}
}

func TestWritePreferredName_WhitespaceOnlyIsNoop(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	if err := s.WritePreferredName("telegram", "u1", "   "); err != nil {
		t.Fatalf("WritePreferredName with whitespace-only name: unexpected error: %v", err)
	}
	if _, err := os.Stat(s.MemoryFilePath("telegram", "u1")); !os.IsNotExist(err) {
		t.Error("WritePreferredName with whitespace name should not create a file")
	}
}

func TestWritePreferredName_TooLongNameIsNoop(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	longName := strings.Repeat("A", maxPreferredNameLen+1)
	if err := s.WritePreferredName("telegram", "u1", longName); err != nil {
		t.Fatalf("WritePreferredName with long name: unexpected error: %v", err)
	}
	if _, err := os.Stat(s.MemoryFilePath("telegram", "u1")); !os.IsNotExist(err) {
		t.Error("WritePreferredName with overlong name should not create a file")
	}
}

func TestWritePreferredName_ExactlyMaxLenIsAccepted(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	maxName := strings.Repeat("B", maxPreferredNameLen)
	if err := s.WritePreferredName("telegram", "u1", maxName); err != nil {
		t.Fatalf("WritePreferredName with max-length name: %v", err)
	}
	got := s.ReadPreferredName("telegram", "u1")
	if got != maxName {
		t.Errorf("ReadPreferredName after write: want %q, got %q", maxName, got)
	}
}

func TestWritePreferredName_CreatesFileWhenAbsent(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)
	if err := s.WritePreferredName("telegram", "u1", "Kate"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}
	if _, err := os.Stat(s.MemoryFilePath("telegram", "u1")); err != nil {
		t.Fatalf("expected file to exist: %v", err)
	}
	got := s.ReadPreferredName("telegram", "u1")
	if got != "Kate" {
		t.Errorf("ReadPreferredName after write: want %q, got %q", "Kate", got)
	}
}

func TestWritePreferredName_AddsSectionToExistingFile(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	// Seed the file with a fact.
	if err := s.AppendFacts("telegram", "u2", []DurableFact{
		{Date: "2026-04-24", Content: "Likes tea"},
	}); err != nil {
		t.Fatalf("AppendFacts: %v", err)
	}

	if err := s.WritePreferredName("telegram", "u2", "Leo"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}

	got := s.ReadPreferredName("telegram", "u2")
	if got != "Leo" {
		t.Errorf("ReadPreferredName: want %q, got %q", "Leo", got)
	}

	// Original facts must still be present.
	content := s.ReadFacts("telegram", "u2")
	if !strings.Contains(content, "Likes tea") {
		t.Errorf("existing fact lost after WritePreferredName; content:\n%s", content)
	}
}

func TestWritePreferredName_UpdatesExistingSection(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	if err := s.WritePreferredName("telegram", "u3", "Mary"); err != nil {
		t.Fatalf("first WritePreferredName: %v", err)
	}
	if err := s.WritePreferredName("telegram", "u3", "Maria"); err != nil {
		t.Fatalf("second WritePreferredName: %v", err)
	}

	got := s.ReadPreferredName("telegram", "u3")
	if got != "Maria" {
		t.Errorf("ReadPreferredName after update: want %q, got %q", "Maria", got)
	}

	// Section heading must appear exactly once.
	content := s.ReadFacts("telegram", "u3")
	if count := strings.Count(content, "## Preferred Name"); count != 1 {
		t.Errorf("expected section heading once, found %d times; content:\n%s", count, content)
	}
}

func TestWritePreferredName_FactsPreservedAfterUpdate(t *testing.T) {
	dir := t.TempDir()
	s := NewUserMemoryStore(dir, 20)

	// Write initial name.
	if err := s.WritePreferredName("telegram", "u4", "Nick"); err != nil {
		t.Fatalf("WritePreferredName: %v", err)
	}
	// Append a fact.
	if err := s.AppendFacts("telegram", "u4", []DurableFact{
		{Date: "2026-04-24", Content: "Prefers mornings"},
	}); err != nil {
		t.Fatalf("AppendFacts: %v", err)
	}
	// Update the name.
	if err := s.WritePreferredName("telegram", "u4", "Nicky"); err != nil {
		t.Fatalf("second WritePreferredName: %v", err)
	}

	if got := s.ReadPreferredName("telegram", "u4"); got != "Nicky" {
		t.Errorf("ReadPreferredName after update: want %q, got %q", "Nicky", got)
	}
	content := s.ReadFacts("telegram", "u4")
	if !strings.Contains(content, "Prefers mornings") {
		t.Errorf("fact lost after name update; content:\n%s", content)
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
