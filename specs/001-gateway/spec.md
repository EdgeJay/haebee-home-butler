# Feature Specification: Haebee Gateway

**Feature Branch**: `001-gateway`  
**Created**: 2026-04-05  
**Status**: Draft  
**Input**: User description: "Build the Haebee gateway — the WebSocket/HTTP server, channel adapters, and message routing layer that receives inbound messages from authorised users and dispatches them to the agent loop"

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Authorised User Sends a Message (Priority: P1)

The owner sends a text message to Haebee via the Telegram channel. The gateway receives the message, confirms the sender is on the allowlist, and routes the message to the agent loop for processing. The owner receives a response.

**Why this priority**: This is the fundamental end-to-end path. Without it, Haebee cannot do anything. Every other story builds on a working inbound message flow.

**Independent Test**: Can be fully tested by sending a message from an allowlisted Telegram account and confirming the gateway logs show receipt, authentication pass, and dispatch to the agent loop — even if the agent loop returns a stub response.

**Acceptance Scenarios**:

1. **Given** the gateway is running and the sender's Telegram user ID is in the allowlist, **When** the sender sends a text message, **Then** the gateway accepts the message, logs receipt with `user_id` and `session_id`, and dispatches it to the agent loop within 500ms.
2. **Given** the gateway has dispatched a message to the agent loop, **When** the agent loop returns a response, **Then** the gateway delivers the response back to the originating channel and sender without loss or duplication.
3. **Given** the Telegram channel credential is valid, **When** the gateway starts up, **Then** it establishes the channel connection and logs connectivity status within the structured log.

---

### User Story 2 - Unauthenticated Sender Triggers Onboarding (Priority: P2)

An unknown user messages Haebee for the first time. The gateway recognises the sender is not in the allowlist, holds their message, and triggers the onboarding flow — notifying the owner and placing the sender in a pending state. The unknown sender receives a polite holding message; they cannot invoke any tool or skill.

**Why this priority**: Security is non-negotiable per the constitution. Unauthenticated access must be blocked before any other user-facing feature is built on top of the gateway.

**Independent Test**: Can be tested by sending a message from an unlisted Telegram user ID and confirming the gateway logs show an authentication failure, the sender receives a holding response, and no agent loop dispatch occurs.

**Acceptance Scenarios**:

1. **Given** an inbound message arrives from a sender ID not in the allowlist, **When** the gateway processes it, **Then** the message is not dispatched to the agent loop, the sender receives a holding acknowledgement, and the owner is notified of the pending request.
2. **Given** a sender is in the pending state, **When** they send further messages, **Then** the gateway continues to hold them without dispatching to the agent loop.
3. **Given** a sender is in the pending state, **When** the owner explicitly approves them, **Then** subsequent messages from that sender are dispatched to the agent loop normally.

---

### User Story 3 - Gateway Health Check (Priority: P3)

An operator checks whether the gateway and its connected services are reachable by calling the `/health` endpoint. The response indicates which channel connections and auxiliary services are up or degraded.

**Why this priority**: Observability is required by the constitution. The health endpoint is needed for Docker health checks and operational monitoring, but the system can function without it for initial smoke testing.

**Independent Test**: Can be fully tested by calling `GET /health` and confirming the JSON response contains status fields for each configured service without requiring a real LLM call.

**Acceptance Scenarios**:

1. **Given** the gateway is running and all configured channels are connected, **When** `GET /health` is called, **Then** the response is `200 OK` with a JSON body listing each service and its status as `"ok"`.
2. **Given** a configured channel is unreachable at health check time, **When** `GET /health` is called, **Then** the response reflects a degraded status for that service while reporting other services accurately.
3. **Given** the gateway is starting up, **When** it cannot connect to a required channel, **Then** it logs a structured error with actionable detail and exits with a non-zero status code rather than running in a broken state.

---

### User Story 4 - Configuration Loaded and Validated at Startup (Priority: P2)

An operator brings up the Haebee container. The gateway reads its YAML configuration files, validates them against their schemas, substitutes environment variable references for secrets, and either starts cleanly or exits with a clear error identifying the misconfiguration.

**Why this priority**: A silently misconfigured gateway is more dangerous than one that refuses to start. This must be solid before any channel-specific work.

**Independent Test**: Can be tested by providing deliberately invalid or incomplete config files and confirming the gateway exits with a structured error message identifying the exact problem, without requiring a channel connection.

**Acceptance Scenarios**:

1. **Given** all required config files are present and valid, **When** the gateway starts, **Then** it loads configuration, validates it, logs a summary of loaded settings (redacting secrets), and begins listening for inbound messages.
2. **Given** a required environment variable for a secret is unset, **When** the gateway starts, **Then** it exits immediately with a structured log error naming the missing variable.
3. **Given** a YAML config file contains an unrecognised field or invalid value, **When** the gateway starts, **Then** it exits with a structured log error identifying the file, field, and reason for rejection.

---

### Edge Cases

- What happens when the Telegram API is temporarily unavailable after the gateway has started? The gateway must attempt reconnection with exponential backoff and log each attempt — it must not crash.
- What happens if two messages arrive from the same sender simultaneously? The gateway must handle concurrent inbound messages without data races or message loss.
- What happens when the agent loop is slow to respond? The gateway must not block inbound processing for other senders while awaiting a response from the agent loop.
- What happens if the gateway receives a message type it does not support (e.g., a voice note, photo)? It must respond to the sender with a clear unsupported-message-type notice and log the event without crashing.
- What happens if the allowlist changes on disk while the gateway is running? Per the constitution, channel config must be hot-reloadable — the gateway must pick up the updated allowlist without a restart.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The gateway MUST accept inbound messages from at least one configured messaging channel (Telegram is the initial channel).
- **FR-002**: The gateway MUST authenticate every inbound message against the allowlist of permitted sender IDs before any further processing occurs.
- **FR-003**: The gateway MUST dispatch authenticated messages to the agent loop and return the agent loop's response to the originating channel and sender.
- **FR-004**: The gateway MUST place unauthenticated senders in a pending state, notify the owner, and send the sender a holding acknowledgement — without invoking the agent loop.
- **FR-005**: The gateway MUST expose a `GET /health` HTTP endpoint that returns a JSON payload reporting the connectivity status of all configured channels and auxiliary services.
- **FR-006**: The gateway MUST load configuration from YAML files at startup, validate each file against its schema, and exit with a clear structured error if validation fails.
- **FR-007**: The gateway MUST substitute environment variable references (`${ENV_VAR_NAME}`) in YAML config files and must never log secret values.
- **FR-008**: The gateway MUST redact known secret patterns from all log output before writing.
- **FR-009**: The gateway MUST emit structured JSON log lines for every inbound message received, every authentication decision, and every dispatch to the agent loop — each including `timestamp`, `level`, `component`, `session_id`, and `user_id` where applicable.
- **FR-010**: The gateway MUST support hot-reload of channel configuration (allowlist, channel credentials) without requiring a process restart.
- **FR-011**: The gateway MUST handle concurrent inbound messages from multiple senders without data races or message loss.
- **FR-012**: The gateway MUST respond to unsupported message types (non-text) with a user-facing notice and log the event without crashing.
- **FR-013**: The gateway MUST attempt reconnection with exponential backoff if a channel connection drops after startup.

### Key Entities

- **Inbound Message**: A raw message received from a channel, carrying sender identity, channel type, message content, and a timestamp. It is not yet authenticated.
- **Authenticated Message**: An inbound message whose sender has been verified against the allowlist. It carries a resolved user profile and session ID and is eligible for agent loop dispatch.
- **Pending Sender**: A sender whose ID is not in the allowlist and who has not yet been approved by the owner. Holds inbound messages without dispatching them.
- **Channel Adapter**: A pluggable component responsible for connecting to a single messaging channel (e.g., Telegram), receiving raw messages, and sending responses back. One adapter per channel type.
- **Allowlist**: The runtime set of approved sender IDs, derived from the channel YAML config and hot-reloadable without restart.
- **Session**: A stateful association between a sender and an ongoing agent loop interaction, identified by a `session_id`.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Authenticated inbound messages are dispatched to the agent loop within 500 milliseconds of receipt under normal operating conditions.
- **SC-002**: The gateway sustains at least 50 concurrent active sessions without message loss or data races.
- **SC-003**: The `/health` endpoint responds within 200 milliseconds under normal load.
- **SC-004**: The gateway starts up, validates config, and is ready to accept messages within 5 seconds of container start on target hardware.
- **SC-005**: 100% of inbound messages from unauthenticated senders are blocked from reaching the agent loop — verified across all test runs.
- **SC-006**: Configuration reload (allowlist change) takes effect within 10 seconds of the config file being updated, without a process restart.
- **SC-007**: The gateway recovers from a channel disconnection and resumes normal message processing within 60 seconds using automatic reconnection.

## Assumptions

- The initial channel adapter to implement is Telegram (using the Telegram Bot API long-polling or webhook model). Other channels are out of scope for this feature.
- The agent loop is treated as a black-box dependency — the gateway dispatches messages to it via an internal interface and receives responses. The agent loop implementation is a separate feature.
- User profile resolution (mapping a sender ID to a full user profile) is handled by reading the workspace `users/USER_<id>.md` files; a database-backed user store is out of scope for this feature.
- The allowlist is derived from `config/channels.yml` and does not require a separate storage mechanism for this feature.
- No rate limiting is implemented at the gateway layer in this feature — that is deferred to a future feature once the core routing is stable.
- WebSocket support (for potential future web-based channels) is out of scope for this feature; only the Telegram adapter is required.
- The gateway runs as a single process; horizontal scaling and load balancing are out of scope.
