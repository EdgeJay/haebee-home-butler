# Data Model: Agent User Name Memory

**Feature**: 007-user-name-memory  
**Date**: 2026-04-24

## Extended Memory File Format

The per-user permanent memory file gains an optional `## Preferred Name` section. All other sections are unchanged.

### File: `workspace/memory/MEMORY_<channelType>_<senderID>.md`

```markdown
# User Memory — <senderID> (<channelType>)

## Preferred Name

<preferred name string — single line, trimmed>

- [YYYY-MM-DD] <durable fact>
- [YYYY-MM-DD] <durable fact>
```

**Rules**:
- The `## Preferred Name` section is absent if the user's name has never been saved.
- When present, the section body is a single non-empty, trimmed string of at most 100 characters.
- The section is inserted immediately after the `# User Memory` header line, before any bullet facts.
- The bullet-fact list that follows the section (if any) is NOT inside the `## Preferred Name` section — it precedes or follows at the file level (outside any `## ` section boundary), consistent with the existing file layout.
- Multiple `## Preferred Name` sections must not occur; `WritePreferredName` enforces uniqueness via upsert.

### Parsed Representation

```go
// PreferredName is the user's saved display name.
// Empty string means no name has been stored yet.
type PreferredName = string
```

No new struct is required; the preferred name is a plain string value returned by `UserMemoryStore.ReadPreferredName`.

---

## New Operations on UserMemoryStore

### ReadPreferredName

```
ReadPreferredName(channelType, senderID string) string
```

- Calls `ReadFacts` to get the full memory file content.
- Calls `parseSections` to extract the `## Preferred Name` section.
- Returns the trimmed section body, or an empty string if the section is absent or empty.
- Read-only; does not acquire the per-user mutex.

### WritePreferredName

```
WritePreferredName(channelType, senderID, name string) error
```

- Trims `name`; returns nil without writing if the result is empty or exceeds 100 characters.
- Reads the current file content (empty string if file does not exist).
- Calls `upsertPreferredName` (pure function) to insert or replace the `## Preferred Name` section.
- Writes the result back to disk atomically (write-to-temp, rename) under the per-user mutex.
- Creates the memory directory if it does not exist.

### upsertPreferredName (internal pure function)

```
upsertPreferredName(existing, senderID, channelType, name string) string
```

- If `existing` is empty: generates header line + `## Preferred Name` section.
- If `existing` has no `## Preferred Name` section: inserts section after the first line (the `# User Memory` header).
- If `existing` has a `## Preferred Name` section: replaces the section body with the new name.
- Returns the updated file content as a string; does not perform I/O.
- Purely functional — easy to unit-test without filesystem.

---

## Agent Loop: System Prompt Shape

The system prompt assembled in `OllamaAgentLoop.Dispatch` gains a `## User Identity` block:

```
<soul + procedures prompt>

## User Identity

<name-known instruction OR name-unknown instruction>

## User Memory

<full memory file content>
<do-not-re-ask reminder>
```

The `## User Identity` block is only inserted when `memStore` is non-nil (same condition gate as the existing `## User Memory` injection).

---

## No New Entities or External Contracts

This feature makes no changes to:
- The `gateway.AgentLoop` interface (Dispatch signature unchanged)
- The `gateway.AuthenticatedMessage` or `gateway.Response` types
- Any YAML config file schema
- Any external API or messaging channel contract
