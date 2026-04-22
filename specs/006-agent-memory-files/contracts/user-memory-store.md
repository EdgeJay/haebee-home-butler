# Contract: UserMemoryStore

**Package:** `internal/memory`  
**File:** `internal/memory/user_memory.go`  
**Stability:** Internal — consumed by `internal/agent/loop.go`

## Purpose

`UserMemoryStore` is the single point of access for all memory file I/O. It reads per-user Durable Facts for system prompt injection and writes new facts and daily summaries after each exchange.

---

## Constructor

```go
func NewUserMemoryStore(workspaceDir string, summaryThreshold int) *UserMemoryStore
```

- `workspaceDir`: absolute path to the workspace root (e.g., `"workspace"`). Must not be empty.
- `summaryThreshold`: session turn count above which a daily log summary is triggered. Values < 1 default to `20`.

---

## Read Methods

### ReadFacts

```go
func (s *UserMemoryStore) ReadFacts(channelType, senderID string) string
```

- Returns the full text content of `<workspaceDir>/memory/MEMORY_<channelType>_<senderID>.md`.
- Returns an empty string if the file does not exist — this is not an error.
- Returns an empty string on read error (logged internally).
- Safe for concurrent use.

**Caller contract**: Inject the returned string into the system prompt. An empty return means no memory context yet — do not inject any section header.

---

## Write Methods

### AppendFacts

```go
func (s *UserMemoryStore) AppendFacts(channelType, senderID string, facts []DurableFact) error
```

- Appends each `DurableFact` as a Markdown bullet `- [YYYY-MM-DD] <content>` to the permanent memory file.
- Creates `<workspaceDir>/memory/` and the file itself if they do not exist.
- Facts with empty `Content` are silently skipped.
- Acquires a per-user mutex; safe for concurrent use.

**Caller contract**:
- Call from a background goroutine — never block the main Dispatch return path.
- Log the returned error (if non-nil) but do **not** propagate it to the user.
- Do not call if `facts` is empty.

### AppendDailySummary

```go
func (s *UserMemoryStore) AppendDailySummary(channelType, senderID string, summary SessionSummary) error
```

- Appends a `## Session HH:MM` section with bullet points to `<workspaceDir>/memory/MEMORY_<channelType>_<senderID>_<YYYY-MM-DD>.md`.
- Creates the file (and directory) if it does not exist.
- Creates the top-level `# Memory Log — YYYY-MM-DD` header if the file is new.
- Acquires a per-user mutex; safe for concurrent use.

**Caller contract**:
- Call from a background goroutine — never block the main Dispatch return path.
- Log the returned error (if non-nil) but do **not** propagate it to the user.
- Do not call if `summary.Bullets` is empty.

---

## Path Helpers

```go
func (s *UserMemoryStore) MemoryFilePath(channelType, senderID string) string
// Returns: <workspaceDir>/memory/MEMORY_<channelType>_<senderID>.md

func (s *UserMemoryStore) DailyLogFilePath(channelType, senderID, date string) string
// Returns: <workspaceDir>/memory/MEMORY_<channelType>_<senderID>_<date>.md
// date format: YYYY-MM-DD
```

---

## Error Handling Policy

- `ReadFacts` never returns an error — failure is silent (empty string returned, error logged internally).
- `AppendFacts` and `AppendDailySummary` return errors for logging only.
- **No write error may ever reach the user's reply.**

---

## Concurrency

- One `sync.Mutex` per `<channelType>_<senderID>` key, stored in a `sync.Map`.
- Reads (`ReadFacts`) do not acquire the mutex — file reads at append-only file sizes are safe without locking.
- Writes (`AppendFacts`, `AppendDailySummary`) acquire the per-user mutex for the duration of the file open + write + close.
