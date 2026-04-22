# Feature Specification: Ollama Chat History

**Feature Branch**: `005-ollama-chat-history`  
**Created**: 2026-04-21  
**Status**: Draft  
**Input**: User description: "As the butler service interacts with Ollama via API, the interaction is stateless and Ollama does not remember previous messages, I would like the chat history between Ollama and butler service be recorded for each session so Ollama can see the chat history before each message sent from butler."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Contextual Replies Using Conversation History (Priority: P1)

A user sends a follow-up message in an ongoing conversation. The butler service includes the full conversation history from the current session when sending the message to Ollama, allowing Ollama to give a contextually aware reply (e.g., referring back to earlier questions or facts).

**Why this priority**: This is the core value of the feature. Without chat history, every message to Ollama appears as a brand-new conversation, breaking the user's ability to have a natural multi-turn dialogue. This is the minimum viable outcome.

**Independent Test**: Can be fully tested by sending two related messages in a single session and verifying that the second response from Ollama refers to or correctly builds upon context from the first message.

**Acceptance Scenarios**:

1. **Given** a user has exchanged one or more messages in the current session, **When** the user sends a new message, **Then** the butler service includes all prior messages and responses from the session as context when contacting Ollama.
2. **Given** Ollama receives the message with full history, **When** Ollama responds, **Then** the response is contextually relevant to the prior conversation.

---

### User Story 2 - Session Isolation (Priority: P2)

Each user session maintains its own independent chat history. One user's conversation history does not bleed into another user's session, even if they are using the butler service concurrently.

**Why this priority**: Correctness and privacy depend on each session having its own isolated history. Sharing history across sessions would produce incorrect, confusing, or potentially sensitive responses.

**Independent Test**: Can be fully tested by initiating two separate sessions simultaneously and verifying that the history accumulated in one session does not appear in the other.

**Acceptance Scenarios**:

1. **Given** two sessions are active at the same time, **When** each user sends messages, **Then** each session's history only contains messages from that session.
2. **Given** a new session begins, **When** the first message is sent, **Then** no history from any prior or concurrent session is included.

---

### User Story 3 - History Reset on New Session (Priority: P3)

When a user starts a new session (e.g., reconnects or opens a fresh conversation), their chat history begins fresh with no carry-over from previous sessions.

**Why this priority**: Prevents stale context from old conversations from polluting new sessions, ensuring clean, predictable interactions.

**Independent Test**: Can be fully tested by ending a session, starting a new one, sending a message, and verifying Ollama receives no history from the previous session.

**Acceptance Scenarios**:

1. **Given** a previous session has ended, **When** the same user starts a new session and sends a message, **Then** Ollama receives only the new message with no prior history.

---

### Edge Cases

- What happens when the accumulated chat history exceeds Ollama's context window limit?
- How does the system handle a session that is interrupted mid-conversation (e.g., network failure)?
- What happens if a user sends a message before any prior history exists (first message in a session)?

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST maintain an ordered record of all messages sent to and received from Ollama within a session.
- **FR-002**: The system MUST include the full session chat history as context in each outbound request to Ollama, formatted as an ordered message list (user turns and assistant turns).
- **FR-003**: Each session MUST have its own independent chat history that is not shared with any other session.
- **FR-004**: Chat history for a session MUST begin empty when the session starts and persist in memory for the lifetime of the session.
- **FR-005**: When a session ends, its chat history MUST be discarded so it cannot carry over into future sessions.
- **FR-006**: The system MUST append each new user message and each Ollama response to the session's history after every exchange.
- **FR-007**: The system MUST handle the case where the chat history grows large by truncating or trimming older messages to remain within reasonable size bounds, prioritising the most recent turns.

### Key Entities

- **Session**: Represents one continuous conversation between a user and the butler service. Identified by a session ID. Contains an ordered list of chat turns.
- **Chat Turn**: A single exchange unit, consisting of a role (user or assistant) and the message content. Ordered within a session by time of occurrence.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Users can conduct multi-turn conversations where Ollama's responses demonstrably reference or build upon earlier messages in the same session.
- **SC-002**: 100% of outbound requests to Ollama include the correct session history — no missing or cross-session history in any observed exchange.
- **SC-003**: Concurrent sessions produce independent histories with zero cross-contamination, verified across all tested concurrent session pairs.
- **SC-004**: A new session always starts with an empty history — no residual messages from any previous session appear in any new session request.
- **SC-005**: The system degrades gracefully when history is large, keeping all sessions functional without errors or failures due to history size.

## Assumptions

- A "session" maps to the existing channel/session identification mechanism already present in the butler service (e.g., a per-user, per-channel conversation identifier).
- Chat history is maintained in-memory for the duration of the process; persistent storage across service restarts is out of scope for this feature.
- The history is stored and transmitted as an ordered sequence of role/content pairs, consistent with Ollama's native chat API format.
- Truncation strategy when history grows too large defaults to dropping the oldest turns (sliding window), preserving the most recent context.
- Concurrent session access is handled safely to avoid race conditions when multiple users are active simultaneously.
- The definition of "session end" follows the existing session lifecycle in the butler service (e.g., explicit disconnect, timeout, or channel close).
