# Research: Agent User Name Memory

**Feature**: 007-user-name-memory  
**Date**: 2026-04-24

## Decision 1: Memory File Format for Preferred Name

**Decision**: Add a dedicated `## Preferred Name` section to the existing per-user memory file (`MEMORY_<channelType>_<senderID>.md`). The section body is a single trimmed string — the user's preferred name.

**Rationale**: The existing `parseSections` function in `internal/memory/parser.go` already splits `## ` headings into a map, making structured lookup trivial without any new parsing logic. Storing the name as a free-form bullet fact (e.g., `- [2026-04-24] User's name is Alice`) would require fragile pattern matching to extract it reliably. A dedicated section gives deterministic read/write semantics with a pure Go string operation.

**Alternatives considered**:
- *Scan all fact bullets for name patterns*: Rejected — brittle; LLM output phrasing varies ("preferred name is X", "user is called X", "name: X") making reliable extraction error-prone.
- *Separate name file* (`NAME_<channelType>_<senderID>.md`): Rejected — unnecessary filesystem fragmentation; memory file already exists per user.
- *YAML config entry*: Rejected — Article III reserves YAML for runtime/infrastructure config; user-learned facts belong in Markdown workspace files.

**Memory file format after this feature**:

```markdown
# User Memory — <senderID> (<channelType>)

## Preferred Name

Alice

- [2026-04-24] Prefers informal communication
- [2026-04-24] Morning routine starts at 7:00 AM
```

The `## Preferred Name` section is inserted after the `# User Memory` header line and before any bullet facts. For users without a saved name the section is absent; the file format is otherwise unchanged.

---

## Decision 2: Where and When to Write the Preferred Name

**Decision**: Extend `MemoryExtractor.ExtractAndPersist` (runs in a background goroutine after each exchange) to scan the LLM-extracted durable-fact bullets for a name fact. When a name fact is detected and no preferred name is yet stored, call `UserMemoryStore.WritePreferredName`.

**Rationale**: The extraction prompt already instructs the LLM to capture "preferred name" as a durable fact (`durableFactExtractionPrompt`). Reusing this path avoids a redundant LLM call. The background goroutine approach is consistent with how all other fact persistence works in this codebase. The slight timing gap (name written async, available from the next Dispatch call onward) is acceptable because:
1. The conversation history already shows the name exchange, so the agent naturally continues using it within the session.
2. `SC-001` measures sessions *started* with a stored name — not same-session availability.

**Alternatives considered**:
- *Synchronous name save in Dispatch*: Rejected — would require a blocking LLM call or fragile regex on raw user input; adds latency to every Dispatch call.
- *Dedicated name-capture LLM prompt in Dispatch*: Rejected — additional LLM round trip; over-engineered for what is already handled by the extractor.

---

## Decision 3: Name-Fact Detection Pattern

**Decision**: Scan each extracted fact bullet (after LLM extraction) for case-insensitive presence of name-indicating keywords. When detected, extract the name portion and call `WritePreferredName`.

**Patterns to match** (case-insensitive, applied to trimmed bullet content):
- `preferred name is <name>`
- `name is <name>`
- `called <name>`
- `goes by <name>`
- `wants to be called <name>`
- `likes to be called <name>`

Extraction: strip the matched prefix/connective phrase; the remainder (trimmed, up to the first sentence boundary) is the name.

**Safeguards**:
- Name is non-empty after trimming.
- Name does not exceed 100 characters (prevents saving a sentence as a name).
- If multiple name facts appear in one extraction run, the first detected is used and a debug log is emitted for the rest.

**Alternatives considered**:
- *Full regex on raw LLM output*: Rejected — regex on open-ended LLM text is too brittle; scanning structured bullet strings after parsing is safer.
- *Use a second extraction prompt specifically for names*: Rejected — over-engineered; the durable-fact extraction already surfaces name facts reliably enough.

---

## Decision 4: System Prompt Injection Strategy

**Decision**: In `OllamaAgentLoop.Dispatch`, after reading the user's preferred name, prepend a targeted instruction block to the system prompt:

- **Name known**: `"The user's preferred name is <name>. Address them as <name> throughout this conversation."`
- **Name unknown**: `"You do not yet know this user's preferred name. Ask them what they would like to be called at a natural, early point in the conversation. Do not ask more than once per session."`

Both blocks are inserted between the assembled soul/procedures prompt and the `## User Memory` facts section.

**Rationale**: Placing the name instruction close to the start of the system prompt ensures high attention from the LLM. Keeping it separate from the raw memory dump allows the instruction to be precise and imperative, rather than relying on the LLM to infer name-use from buried bullet facts.

**Alternatives considered**:
- *Rely solely on the `## User Memory` dump*: Rejected — LLM may or may not infer that it should use the name proactively; explicit instruction is more reliable.
- *Append name instruction after memory dump*: Rejected — content at the end of a long system prompt receives lower attention; name instruction should be prominent.
