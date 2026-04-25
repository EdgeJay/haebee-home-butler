# Quickstart: Agent User Name Memory

**Feature**: 007-user-name-memory  
**Date**: 2026-04-24

## What Changes for Operators

After this feature, the butler agent will:

1. **Address known users by name** — if the memory file for a user already contains a preferred name, every response in every future session will use that name naturally.
2. **Ask new users for their name** — if no name is stored, the agent will politely ask for the user's preferred name once early in the conversation.
3. **Remember the name permanently** — once provided, the name is saved to the memory file and never asked for again.

No configuration changes are required. The feature activates automatically when the memory store is wired up (already the case in the default deployment).

---

## Memory File Format (updated)

The per-user memory file at `workspace/memory/MEMORY_<channel>_<senderID>.md` now supports a `## Preferred Name` section:

```markdown
# User Memory — 871833797 (telegram)

## Preferred Name

Alice

- [2026-04-23] Prefers informal communication
- [2026-04-23] Morning routine starts at 7:00 AM
```

- The `## Preferred Name` section is optional. Files without it continue to work exactly as before.
- To manually set or correct a user's name, edit the section body directly in the file. The engine reads the value at the start of each Dispatch call — no restart required.
- To clear a stored name, delete the `## Preferred Name` section and its body from the file. The agent will ask for the name again on the next session.

---

## How Name Learning Works

1. User sends first message → no name in memory → system prompt instructs agent to ask for name.
2. Agent asks: *"What would you like me to call you?"*
3. User replies with their name → agent responds using the name.
4. In the background, the memory extractor detects a name fact in the exchange and calls `WritePreferredName`, adding the `## Preferred Name` section to the memory file.
5. On the next message (same or future session), `ReadPreferredName` returns the name → system prompt contains explicit "address as Alice" instruction → agent uses the name consistently.

**Note on timing**: There is a brief asynchronous window between the exchange where the name is given and when it is written to disk. If the user sends a follow-up message very quickly (within the same session, before the background writer finishes), the name may not yet be in the system prompt for that one message. The agent will still use the name naturally because the conversation history already shows it. From the next session onward, the name is always pre-loaded into the system prompt.

---

## Testing the Feature

### Happy path (name already stored)
1. Ensure `workspace/memory/MEMORY_telegram_<id>.md` contains a `## Preferred Name` section.
2. Send any message to the butler.
3. Verify the butler's response addresses you by the stored name.
4. Verify no "what would you like me to call you?" prompt appears.

### Name collection path (new user)
1. Delete or rename the memory file (or remove the `## Preferred Name` section).
2. Send a message to the butler.
3. Verify the butler asks for your preferred name at some point in its response.
4. Reply with a name.
5. Check the memory file — the `## Preferred Name` section should appear within a few seconds.
6. Start a new conversation (new session ID) and verify the butler uses your name from the first response.
