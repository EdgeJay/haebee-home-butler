# Feature Specification: OpenObserve Log Monitoring

**Feature Branch**: `002-openobserve-logging`  
**Created**: 2026-04-12  
**Last Updated**: 2026-04-12  
**Status**: Draft  
**Input**: User description: "I would like to add better monitoring of the butler service since it is now logging using structured JSON format via slog. I want to be able to view and inspect the logs using user-friendly web user interface that allows me to query and understand log outputs via easily understood widgets. To fulfill this, I want to use OpenObserve which is an open-source log management solution that can be installed easily and run locally via Docker. Create the specs needed to get OpenObserve setup and running alongside butler, Cloudflared in Docker environment, and butler service's logs are piped to the new OpenObserve service."

**Amendment**: OpenObserve web UI must only be accessible to authorised personnel, authenticated via secure login before being permitted to view logs. (Added 2026-04-12)

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Authenticate Before Accessing Logs (Priority: P1)

As the home butler operator, I want the OpenObserve web UI to require a secure login before any log data is visible, so that butler's operational logs — which may contain sensitive context such as user IDs and session identifiers — are never exposed to unauthenticated visitors.

**Why this priority**: Log data contains personally identifying context. If the UI were publicly accessible without authentication, any person with the URL (including through the Cloudflare Tunnel) could read all butler activity. Authentication is a prerequisite for all other stories — the UI must be secured before it is useful.

**Independent Test**: Can be fully tested by opening the OpenObserve UI URL in a browser without any prior login, and confirming that a login screen is presented and no log data is visible until valid credentials are entered.

**Acceptance Scenarios**:

1. **Given** the Docker stack is running and the OpenObserve UI URL is accessed in a fresh browser session, **When** the operator navigates to any page within the UI, **Then** they are redirected to a login screen before any log data is shown.
2. **Given** a login screen is displayed, **When** the operator enters valid credentials, **Then** they are granted access to the Logs explorer and all other UI features.
3. **Given** a login screen is displayed, **When** an incorrect username or password is submitted, **Then** access is denied and an error is shown — no log data is revealed.
4. **Given** an authenticated session has timed out or been invalidated, **When** the operator attempts to access any UI page, **Then** they are redirected back to the login screen.
5. **Given** the OpenObserve UI is accessible via the Cloudflare Tunnel, **When** an unauthenticated request is made to any UI route via the tunnel, **Then** only the login screen is returned — no log data, no API response containing logs.

---

### User Story 2 - View Live and Historical Butler Logs (Priority: P2)

As the home butler operator, I want to open the Logs explorer and see butler's structured log output — both recent entries and historical records — so I can understand what the system is doing at any point in time.

**Why this priority**: The core observability value of the feature. Secured by Story 1; once authenticated, this is the primary action the operator takes.

**Independent Test**: Can be fully tested by authenticating and then confirming that butler log entries appear in the Logs explorer with all structured fields intact (timestamp, level, message, and context fields like `session_id`, `user_id`).

**Acceptance Scenarios**:

1. **Given** the operator is authenticated and the full Docker stack is running, **When** they open the Logs explorer, **Then** butler log entries are visible with their structured fields intact.
2. **Given** butler emits a log entry (e.g., on webhook receipt), **When** the authenticated operator views the Logs explorer, **Then** that entry appears within 30 seconds with all structured fields present.
3. **Given** butler has been running for multiple hours, **When** the operator queries a past time range, **Then** historical entries from that range are returned.

---

### User Story 3 - Filter and Query Logs by Structured Fields (Priority: P3)

As the home butler operator, I want to filter log entries by fields such as severity level, message content, or context fields (e.g., `user_id`, `session_id`), so I can isolate relevant events quickly without scrolling through all output.

**Why this priority**: Field-level filtering turns raw log volume into an investigative tool. Depends on Story 2 (logs must be visible before they can be filtered).

**Independent Test**: Can be fully tested by applying a filter (e.g., `level = error`) in the Logs explorer and confirming that only matching entries are shown.

**Acceptance Scenarios**:

1. **Given** a mix of log levels is present, **When** the operator filters by `level = error`, **Then** only error-level entries are displayed.
2. **Given** entries contain a `user_id` field, **When** the operator filters by a specific `user_id`, **Then** only entries for that user are shown.
3. **Given** a search term is entered in a keyword field, **When** the search is submitted, **Then** only entries whose message or field values contain that term are returned.

---

### User Story 4 - Monitor Logs Remotely via Cloudflare Tunnel (Priority: P4)

As the home butler operator, I want to access the authenticated OpenObserve web UI from any browser — not just the local machine — through the same Cloudflare Tunnel infrastructure already in use, so I can inspect logs when away from home.

**Why this priority**: Remote access multiplies operational value. Depends on Story 1 — remote access is only acceptable once the UI is secured behind authentication.

**Independent Test**: Can be fully tested by accessing the OpenObserve web UI via a Cloudflare Tunnel URL from a device on a different network, confirming that the login screen is presented, and after authentication the Logs explorer shows live data.

**Acceptance Scenarios**:

1. **Given** the Cloudflare Tunnel is active, **When** the operator accesses the OpenObserve UI URL from an external device without a prior session, **Then** only the login screen is returned — no log data is exposed before authentication.
2. **Given** the operator authenticates via the tunnel, **When** they open the Logs explorer, **Then** live butler log entries are visible.

---

### Edge Cases

- What happens when OpenObserve is unavailable (container down) — does butler continue operating normally, or does log shipping block the main process?
- What happens when the OpenObserve data volume fills up — are older logs automatically rotated, or does ingestion fail silently?
- What happens if log entries arrive faster than OpenObserve can ingest — are entries buffered, dropped, or do they cause back-pressure on butler?
- How does the operator recover log history if the Docker volume is accidentally deleted?
- What happens if the operator loses or forgets their OpenObserve credentials — is there a recovery path that does not expose log data?
- What happens if an invalid or expired session token is replayed — does the system reject the request and force re-authentication?

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The local Docker environment MUST include an OpenObserve service that starts alongside butler and Cloudflared via a single compose command.
- **FR-002**: Butler's log output MUST be automatically collected and forwarded to OpenObserve without requiring changes to butler's application code.
- **FR-003**: Log entries forwarded to OpenObserve MUST preserve all structured fields emitted by butler's JSON logger (e.g., `time`, `level`, `msg`, plus any context fields such as `session_id` and `user_id`).
- **FR-004**: The OpenObserve web UI MUST require authentication before any log data or UI content is accessible — unauthenticated requests MUST be redirected to a login screen.
- **FR-005**: Authentication credentials (username and password) MUST be configurable via the existing `.env` file and MUST NOT be hard-coded in compose files or committed to version control.
- **FR-006**: The OpenObserve web UI MUST enforce a minimum password strength sufficient to resist guessing — default or trivially weak passwords MUST NOT be accepted.
- **FR-007**: An authenticated session MUST expire after a period of inactivity, requiring the operator to re-authenticate.
- **FR-008**: The OpenObserve web UI MUST be accessible via a browser at a stable local URL when the stack is running.
- **FR-009**: The OpenObserve web UI MUST be reachable via the Cloudflare Tunnel at a dedicated route or subdomain, with the authentication requirement applied equally to tunnel-accessed requests.
- **FR-010**: OpenObserve log data MUST be persisted to a named Docker volume so that log history survives container restarts and stack teardowns.
- **FR-011**: Stopping or restarting OpenObserve MUST NOT cause butler to crash or stop accepting webhook requests.
- **FR-012**: The compose configuration MUST support the existing `make dev` and `make dev-down` workflow without additional manual steps.

### Key Entities

- **Authorised Operator**: A person who holds valid credentials to access the OpenObserve web UI. In scope: the home butler owner. Multi-user management is out of scope for v1.
- **Log Entry**: A single structured JSON log record emitted by butler, containing at minimum `time`, `level`, and `msg`, plus optional context fields (`session_id`, `user_id`, `update_id`, etc.).
- **Log Stream**: The continuous flow of log entries from butler that is collected and shipped to OpenObserve.
- **OpenObserve Stream**: The logical destination within OpenObserve where butler log entries are stored and made queryable.
- **Log Shipper**: A component responsible for reading butler's log output and delivering it to OpenObserve — runs as part of the Docker environment, independent of butler's application code.
- **Authenticated Session**: A time-limited credential issued after successful login that grants access to the OpenObserve UI.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The full stack (butler, Cloudflared, OpenObserve, log shipper) starts successfully with a single `make dev` command and no additional manual steps beyond populating `.env`.
- **SC-002**: Accessing any OpenObserve UI page without a valid session — whether locally or via the Cloudflare Tunnel — returns only a login screen; zero log data is exposed to unauthenticated requests.
- **SC-003**: An authenticated operator can log in and reach the Logs explorer in under 30 seconds from a cold browser session.
- **SC-004**: A log entry emitted by butler appears in the OpenObserve Logs explorer within 30 seconds of being produced.
- **SC-005**: All structured fields present in butler's JSON log output are individually filterable in the OpenObserve UI — no field data is lost or collapsed into a single raw text blob.
- **SC-006**: At least 7 days of butler log history is retained and queryable in OpenObserve under normal home-assistant operating volumes.
- **SC-007**: Stopping the OpenObserve container causes no observable disruption to butler's webhook handling — the gateway continues accepting and responding to Telegram messages.
- **SC-008**: The OpenObserve UI is accessible and fully functional via the Cloudflare Tunnel URL, with authentication enforced, without requiring a VPN or direct network access to the host machine.

## Assumptions

- Butler's Docker container writes all log output to stdout, which is the standard capture point for container log collection.
- Log volume under normal home-assistant use is low (tens to low hundreds of entries per hour), so a lightweight single-container log shipper alongside OpenObserve is sufficient.
- The operator uses the same `.env` file already in place for Telegram and Cloudflare credentials; OpenObserve credentials will be added to this same file.
- The Cloudflare Tunnel already in use can be configured to route an additional path or subdomain to the OpenObserve UI port — no new tunnel account is required.
- OpenObserve's built-in authentication mechanism (username and password) is sufficient for this use case; external identity providers (SSO, OAuth2) are out of scope for v1.
- A single OpenObserve organisation and stream is sufficient; multi-tenancy or multiple streams are out of scope for v1.
- High-availability or clustered OpenObserve deployment is out of scope; a single-node instance is sufficient for a home assistant.
- The operator is the primary user of the OpenObserve UI; provisioning or managing additional user accounts is out of scope for v1.
