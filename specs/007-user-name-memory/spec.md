# Feature Specification: Agent User Name Memory

**Feature Branch**: `007-user-name-memory`  
**Created**: 2026-04-24  
**Status**: Draft  
**Input**: User description: "I would like the butler agent to check user memory files for the user's name and include it as part of the system prompt so that it recognises the user and won't ask for the name again. If the user's name is not found in memory, the agent should ask for it and save it as part of the memory file."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Recognised Returning User (Priority: P1)

A user who has previously provided their name starts a new conversation with the butler. From the very first response, the butler addresses them by their preferred name without needing to ask for it again. The user experiences a personalised, welcoming interaction every time.

**Why this priority**: This is the primary value of the feature — eliminating repetitive name-asking and creating continuity between sessions. Without this working, the feature has no end-user benefit.

**Independent Test**: Can be fully tested by starting a conversation as a user whose memory file already contains a stored name, and verifying the butler greets and refers to them by name throughout the session.

**Acceptance Scenarios**:

1. **Given** a user has a saved name in their memory file, **When** they send any message to the butler, **Then** the butler addresses them by their stored name in its response without prompting for identification.
2. **Given** a user has a saved name in their memory file, **When** they start a new conversation session, **Then** the butler does not ask for the user's name at any point during that session.

---

### User Story 2 - First-Time Name Collection (Priority: P2)

A user without a stored name has a conversation with the butler. The butler recognises it does not know the user's name and politely asks for their preferred name during the interaction. Once the user provides it, the butler saves it and uses it for the rest of the conversation and all future sessions.

**Why this priority**: This is the data-capture path that enables Story 1. It must work reliably to populate memory for future sessions.

**Independent Test**: Can be fully tested by starting a conversation as a user with no memory file or no name stored, verifying the butler asks for the name, providing a name in response, and confirming the name is recalled correctly in a subsequent new conversation.

**Acceptance Scenarios**:

1. **Given** a user has no stored name in their memory file, **When** they send their first message to the butler, **Then** the butler asks for the user's preferred name as part of its response.
2. **Given** the butler has asked for the user's name and the user provides it, **When** the user's response is received, **Then** the butler saves the name to the user's memory file and addresses the user by that name for the remainder of the session.
3. **Given** a name was saved during a previous session, **When** the same user starts a new conversation, **Then** the butler addresses them by name and does not ask for it again.

---

### Edge Cases

- What happens when a user declines to share their name? The butler should acknowledge gracefully and not ask again during that session. A subsequent session should make one more attempt, but persistent refusals should be respected without repeated prompting.
- What happens when a user provides a blank or non-name response (e.g., "I don't know" or just whitespace) when asked? The butler should ask once more for clarification before moving on without saving.
- What happens when the user's memory file does not exist yet? The system should create the memory file as part of the name-saving flow, consistent with how memory files are initialised elsewhere in the system.
- What happens when the memory file exists but contains no name entry? The butler should treat this identically to the "no name found" scenario and proceed with the name-collection flow.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: At the start of processing each user message, the system MUST read the user's memory file and check for a stored preferred name.
- **FR-002**: When a stored name is found, the system MUST make that name available to the agent for the full conversation so the butler addresses the user by name throughout.
- **FR-003**: When no stored name is found, the agent MUST ask the user for their preferred name as part of its conversational response.
- **FR-004**: When the user provides a name in response to the agent's request, the system MUST save that name to the user's memory file before responding further.
- **FR-005**: The system MUST NOT ask for the user's name in any session where a valid name is already stored in the memory file.
- **FR-006**: If a user declines or fails to provide a valid name, the system MUST handle this gracefully — acknowledging the choice and continuing the conversation — without saving an empty or invalid name.

### Key Entities

- **User Memory File**: A per-user persistent record (keyed by channel type and sender ID) that stores facts the agent has learned about the user. This feature adds a "preferred name" field to this record.
- **Preferred Name**: The display name the user has chosen to be called — may be a first name, nickname, or full name, as the user decides. It is a free-text string stored in the memory file.
- **Agent Conversation Context**: The information made available to the agent at the start of each conversation. The stored name is included here so the agent consistently uses it without requiring the user to re-introduce themselves mid-session.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of conversations started by users with a stored name result in the butler addressing the user by that name, with zero name-request prompts appearing in those sessions.
- **SC-002**: Users without a stored name are asked for it exactly once per session; after providing it, they are never asked again in any subsequent session.
- **SC-003**: The name lookup and injection into the agent context adds no perceptible delay — user-facing response time remains within the same range as before the feature was introduced.
- **SC-004**: Names are stored correctly and retrieved accurately across sessions with a 100% fidelity rate (the retrieved name always matches what the user provided).

## Assumptions

- The per-user memory file infrastructure from feature 006 is in place; each user already has (or can have) a memory file identified by their channel type and sender ID.
- "Preferred name" is a single free-text value chosen by the user — the system does not attempt to validate, normalise, or split it into first/last name components.
- The agent asks for the user's name conversationally as part of a natural greeting or introduction, not via a structured form or separate prompt step.
- Changing or correcting an already-stored name is out of scope for this feature; only initial capture and recall are covered here.
- The feature applies to all supported messaging channels uniformly — no channel-specific name-handling logic is needed.
