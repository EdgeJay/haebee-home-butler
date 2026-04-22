# Feature Specification: Agent Memory Files

**Feature Branch**: `006-agent-memory-files`  
**Created**: 2026-04-23  
**Status**: Draft  
**Input**: User description: "I want to implement the memory feature of the agent as stated in the Memory Rules section in the internal/memory/templates/AGENTS.md file, including logic needed to run shell scripts to create and update memory files."

## User Scenarios & Testing *(mandatory)*

### User Story 1 — Durable Facts Persisted Across Sessions (Priority: P1)

After completing a task or learning something meaningful about a user (their preferred name, a household preference, a scheduling habit), the agent records a concise "Durable Fact" entry to that user's permanent memory file. On every subsequent session the agent reads this file so it can greet the user by name and apply their stored preferences without requiring them to repeat themselves.

**Why this priority**: This is the foundation of the entire memory system. Without persisting facts to disk, all other memory behaviour is impossible. It directly eliminates the frustration of re-stating preferences every session and is the minimum viable deliverable.

**Independent Test**: Open two separate sessions for the same user on the same channel. In session 1, tell the agent your preferred name and favourite supermarket. End the session. In session 2, verify the agent greets you by your preferred name and references the correct supermarket without being prompted again.

**Acceptance Scenarios**:

1. **Given** a user states a preference during a session, **When** the session task completes, **Then** a Durable Fact capturing that preference is appended to the user's permanent memory file under `workspace/memory/`.
2. **Given** a permanent memory file already exists for a user, **When** the agent begins a new session for that user, **Then** the agent loads the file contents as context and uses the stored preferred name in its opening greeting.
3. **Given** a user corrects a previously stored fact (e.g., changes their preferred supermarket), **When** the task completes, **Then** the new fact is recorded in the memory file and supersedes the outdated entry.
4. **Given** it is the very first session for a user on a given platform, **When** the agent attempts to read the memory file, **Then** no error occurs and the agent proceeds normally with an empty memory context.

---

### User Story 2 — No Repeated Questions Within a Session (Priority: P2)

Within a single session the agent tracks what the user has already confirmed and never asks for the same information again. Across sessions the agent naturally references relevant prior context in one concise sentence rather than reciting the full memory file or ignoring it entirely.

**Why this priority**: Without in-session deduplication the memory feature feels broken even when persistence works correctly — users would be re-asked for information they already provided minutes ago.

**Independent Test**: In a single session, state your preferred wake-up time, then continue with an unrelated task. Verify the agent never asks for your wake-up time again during that session. In a follow-up session, verify the agent mentions the wake-up time naturally rather than asking.

**Acceptance Scenarios**:

1. **Given** a user confirms a preference earlier in the current session, **When** that preference becomes relevant again later in the same session, **Then** the agent uses the confirmed value without asking the user to confirm it again.
2. **Given** a memory file contains context from a prior session, **When** that context is relevant to the current task, **Then** the agent references it naturally in at most one sentence — not by reading the file aloud.
3. **Given** stored prior-session context is not relevant to the current task, **When** the agent responds, **Then** the agent does not mention the stored context unprompted.

---

### User Story 3 — Daily Conversation Summary Prevents Context Bloat (Priority: P3)

At the conclusion of a session, or when a conversation exceeds a configurable length, the agent writes a concise summary of that session's key facts and decisions to a dated daily log file. The permanent memory file retains only Durable Facts — never raw conversation transcript.

**Why this priority**: Without summarisation the permanent memory file grows unbounded, degrading the quality of the agent's responses over time as it becomes harder to identify the most relevant facts. This story is essential for the long-term reliability of P1 and P2.

**Independent Test**: Conduct a long session with multiple task exchanges. After the session ends, verify that a correctly named dated log file exists in `workspace/memory/` containing a concise summary. Verify the permanent memory file contains only short Durable Fact bullet points — no conversation transcript.

**Acceptance Scenarios**:

1. **Given** a session contains multiple task exchanges, **When** the session ends, **Then** a dated daily log file (`MEMORY_<platform>_<senderID>_<YYYY-MM-DD>.md`) is created or appended to under `workspace/memory/` with a summary of that session's key facts.
2. **Given** a dated daily log already exists for the current day, **When** a second session for the same user occurs on the same day, **Then** the new session summary is appended to the existing file rather than creating a duplicate.
3. **Given** a session summary is being written, **When** the permanent memory file is also updated, **Then** only concise Durable Fact bullets are added to the permanent file — no raw dialogue or verbose summaries.

---

### Edge Cases

- What happens when the `workspace/memory/` directory does not exist at the time of the first write?
- How does the agent behave when a memory file exists but cannot be read due to permission errors or corruption?
- How are contradictory facts handled — e.g., the user stated one wake-up time in a prior session but provides a different one today?
- How are memory files for different platforms kept separate if the same human uses both Telegram and WhatsApp?
- What happens if two simultaneous sessions for the same user on the same platform both attempt to update the same memory file at the same moment?
- What is the upper bound on memory file size before summarisation is triggered, and what happens if summarisation itself fails?

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST append at least one Durable Fact entry to the user's permanent memory file (`workspace/memory/MEMORY_<platform>_<senderID>.md`) at the end of any session in which new user information is learned.
- **FR-002**: The system MUST create the permanent memory file and any required parent directories automatically on first write if they do not already exist.
- **FR-003**: The system MUST read the user's permanent memory file at the start of each session and make its full contents available to the agent as additional context.
- **FR-004**: The system MUST treat an absent memory file as an empty context — no error is surfaced to the user when the file does not yet exist.
- **FR-005**: The system MUST write a session summary to a dated daily log file (`workspace/memory/MEMORY_<platform>_<senderID>_<YYYY-MM-DD>.md`) when a session ends or the conversation length exceeds a configurable threshold.
- **FR-006**: The system MUST append to an existing dated daily log if one already exists for today rather than overwriting or creating a duplicate.
- **FR-007**: The agent MUST NOT ask the user to confirm or re-supply information that has already been confirmed within the current session.
- **FR-008**: The agent MUST reference relevant prior-session context naturally in at most one sentence per interaction — it MUST NOT recite the full memory file verbatim.
- **FR-009**: Memory files for different platforms MUST be stored in separate files distinguished by the platform identifier in the filename.
- **FR-010**: The system MUST handle memory file write failures gracefully — a write failure MUST NOT delay or prevent the agent's reply from reaching the user.

### Key Entities *(include if feature involves data)*

- **DurableFact**: A concise, self-contained bullet statement capturing one piece of user information (e.g., "Preferred name: Alex", "Usual wake-up time: 07:00"). Stored as a bullet entry in the permanent memory file.
- **PermanentMemoryFile**: A per-user, per-platform Markdown file accumulating all Durable Facts across sessions. Filename pattern: `MEMORY_<platform>_<senderID>.md`.
- **DailyMemoryLog**: A per-user, per-platform, per-day Markdown file summarising the sessions that occurred on a given date. Filename pattern: `MEMORY_<platform>_<senderID>_<YYYY-MM-DD>.md`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: A user who states their preferred name in session 1 is greeted by that name in every subsequent session without any prompting — verifiable in 100% of repeat sessions.
- **SC-002**: The agent asks zero questions about information the user already confirmed within the same session — measurable by reviewing agent turn transcripts.
- **SC-003**: After every session in which new user information is learned, a Durable Fact entry for that information is present in the permanent memory file before the session lifecycle ends — verifiable by file inspection.
- **SC-004**: A dated daily log file exists for every day on which at least one task was completed — verifiable by checking `workspace/memory/` after any active session day.
- **SC-005**: The agent successfully delivers its reply to the user in 100% of cases where a memory write fails — verifiable by simulating write failures and observing response delivery.
- **SC-006**: The permanent memory file contains only short Durable Fact bullets after any session — no raw conversation transcript is present in the file, verifiable by content inspection.

## Assumptions

- The `workspace/memory/` directory resides on a locally mounted, writable filesystem accessible to the butler process; no network storage or cloud object store is assumed.
- The platform identifier in filenames matches the channel type string already defined in the gateway layer (e.g., `telegram`, `whatsapp`).
- Sender IDs are stable and unique per platform — the same physical user always receives the same sender ID on a given platform across sessions.
- The configurable conversation-length threshold that triggers early summarisation is an operator-level configuration value; users cannot change it themselves.
- Memory files must survive a butler process restart — in-memory caching alone is insufficient.
- Concurrent writes from two sessions of the same user on the same platform are out of scope for v1, given the home-lab single-active-session-per-user constraint.
- The agent determines what constitutes a "Durable Fact" using its own reasoning about the conversation; no structured tagging or user-driven classification is required.
- Daily log summarisation is written by the agent itself at session end; no separate summarisation service or scheduled job is required.
