# Feature Specification: Improve User Authentication, Authorisation and Permissions Controls

**Feature Branch**: `003-user-auth-permissions`  
**Created**: 2026-04-15  
**Status**: Draft  
**Input**: User description: "i would like to improve the current implementation of user authentication, authorisation and permissions controls. Currently the role assignment logic is not complete (refer to @internal/users/resolver.go), it only checks for presence of USER_<sender_id>.md file in workspace dir and role is always defaulted to invited. I want the following to be implemented: 1. Update USER_template.md file and set examples of content needed inside the markdown file to fill up info needed by UserProfile struct. 2. Detecting if sender is owner. If yes, grant owner specific permissions as stated inside USER_<platform>_<sender_id>.md file. 3. If sender is user from allowed list, check for presence of USER_<platform>_<sender_id>.md file in workspace dir. If found, grant sender permissions as stated in USER_<platform>_<sender_id>.md file. 4. If sender is not from allowed list, reject and alert owner. Standoff measures should be in place to prevent unauthorised senders from spamming and repeated messages should be ignored."

## Clarifications

### Session 2026-04-15

- Q: How is the owner's sender ID distinguished from other allowlisted senders in configuration? → A: A dedicated `owner_id` field in the channel configuration file (e.g., `config/channels.yml`), separate from the allowlist entries.
- Q: What permissions should the owner receive when their profile file is missing? → A: Full access — all available permissions are granted. The structured warning log is the signal to the operator to create the profile file.
- Q: If a non-owner's profile file declares `role: owner`, does that escalate their privileges? → A: No. `UserRoleOwner` is assigned exclusively to the sender whose ID matches `owner_id` in the channel config. The `role` field in a profile file is informational only and cannot escalate privilege.
- Q: What can an `invited` sender (allowlisted, no profile file) do when they send a message? → A: Conversational responses only — the agent may reply in plain text, but all tool and skill invocations are rejected. This distinguishes them from unauthorised senders who receive no response.
- Q: Should the standoff store have an active cleanup mechanism beyond natural TTL expiry? → A: No explicit cleanup — expired entries are evicted lazily on next access. At home-lab scale, unbounded growth is not a practical concern.

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Owner Is Correctly Identified and Granted Permissions (Priority: P1)

When a message arrives from the owner's sender ID, the system resolves their role as `owner` and grants them all permissions declared in their `USER_<platform>_<sender_id>.md` profile file — not just a default invited role.

**Why this priority**: The owner role is the root trust anchor for the entire authorisation model. Until owner detection works correctly, no other role or permission decision can be trusted.

**Independent Test**: Send a message from the configured owner's sender ID. The system must resolve role as `owner` and apply the permissions listed in the owner's profile file. Can be verified by observing that owner-only commands are accepted.

**Acceptance Scenarios**:

1. **Given** the owner's sender ID is in the allowed list and their `USER_<platform>_<sender_id>.md` file exists, **When** a message is received from that sender ID, **Then** the system resolves role as `owner` and grants permissions listed in that profile.
2. **Given** the owner's profile lists specific permissions (e.g., `manage_users`, `run_automations`), **When** the owner sends a request requiring one of those permissions, **Then** the request is accepted and processed.
3. **Given** the owner's `USER_<platform>_<sender_id>.md` file is missing, **When** a message is received from the owner's sender ID, **Then** the system assigns `UserRoleOwner` with full access (all permissions), logs a structured warning identifying the missing profile path, and does not treat them as an unauthorised sender.

---

### User Story 2 - Allowed Sender Is Resolved with Profile Permissions (Priority: P2)

When a message arrives from a sender listed in the allowlist (but not the owner), the system checks for their `USER_<platform>_<sender_id>.md` profile. If found, permissions are read from that file. If not found, the sender is treated as an invited user with no permissions.

**Why this priority**: This is the standard path for known, trusted users. Correct permission resolution enables fine-grained feature access per user.

**Independent Test**: Add a non-owner sender to the allowlist with a profile file granting specific permissions. Send a message from that sender. Verify the system grants exactly the permissions in their profile and no more.

**Acceptance Scenarios**:

1. **Given** a sender is on the allowlist and their `USER_<platform>_<sender_id>.md` file exists, **When** a message arrives from that sender, **Then** the system grants the permissions declared in their profile file.
2. **Given** a sender is on the allowlist but has no `USER_<platform>_<sender_id>.md` file, **When** a message arrives from that sender, **Then** the system assigns `UserRoleInvited` with no permissions, permits conversational plain-text replies only, rejects any tool or skill invocation, logs the missing profile, and sends a one-time alert to the owner identifying the sender and noting that their profile file is absent.
3. **Given** a sender is on the allowlist with a profile granting permission `X` but not `Y`, **When** the sender attempts an action requiring permission `Y`, **Then** the action is rejected.
4. **Given** the owner has already been alerted about a missing profile for an allowed sender, **When** further messages arrive from the same sender before the profile is created, **Then** no additional duplicate alerts are sent to the owner.

---

### User Story 3 - Unauthorised Sender Is Rejected and Owner Is Alerted (Priority: P3)

When a message arrives from a sender not on the allowlist, the system silently rejects the message and notifies the owner. Repeated messages from the same unauthorised sender are ignored after the first alert to prevent spam.

**Why this priority**: This closes the gap where unauthorised senders could trigger processing or repeated owner notifications. Standoff logic is essential for operational stability.

**Independent Test**: Send a message from an unknown sender ID. Verify the system sends one alert to the owner and ignores all subsequent messages from that sender within the standoff window.

**Acceptance Scenarios**:

1. **Given** a sender is not on the allowlist, **When** a message is received from that sender, **Then** the message is not processed and the owner receives an alert identifying the sender ID.
2. **Given** an unauthorised sender has already triggered an alert within the standoff window, **When** further messages arrive from the same sender, **Then** no additional alerts are sent and the messages are silently dropped.
3. **Given** the standoff window for an unauthorised sender has expired, **When** a new message arrives from that sender, **Then** the owner is alerted once more and the standoff window resets.
4. **Given** the owner cannot be reached to receive an alert, **When** an unauthorised sender triggers rejection, **Then** the event is logged with sufficient detail for later review.

---

### User Story 4 - USER_template.md Provides a Complete, Accurate Profile Example (Priority: P4)

A developer or operator setting up a new user profile can consult `USER_template.md` and understand exactly what fields are required, what values are valid, and how the file is structured — without needing to read source code.

**Why this priority**: Operator ergonomics. Incorrect profile files silently produce wrong permissions, so a clear template prevents misconfiguration.

**Independent Test**: Follow only the template to create a new user profile file. Load the profile through the resolver and confirm all `UserProfile` fields are populated correctly.

**Acceptance Scenarios**:

1. **Given** a new operator reads `USER_template.md`, **When** they create a new `USER_<platform>_<sender_id>.md` following the template, **Then** the resolver correctly populates all fields of `UserProfile` without errors.
2. **Given** the template includes example values for `role` (both `owner` and `invited`), **When** an operator sets `role: owner`, **Then** the resolver assigns `UserRoleOwner`.
3. **Given** the template lists example permissions, **When** an operator copies a subset of them into a new profile, **Then** only those specific permissions are granted to that user.

---

### Edge Cases

- If the owner's profile file is missing, they receive full access with a structured warning logged (see FR-006). They are never treated as unauthorised.
- What if the allowlist itself is empty — are all senders treated as unauthorised? *(Deferred to planning)*
- What if a profile file is present but contains no permissions — should the user have any access? *(Deferred to planning)*
- If an allowlisted sender's profile declares `role: owner` but their ID does not match `owner_id` in config, they are treated as `UserRoleInvited`. Config is the sole authority for owner status (see FR-004a).
- The standoff store has no active cleanup mechanism; expired entries are evicted lazily on next access. At home-lab scale this is sufficient — no background goroutine or size cap is required.
- The owner is identified by the `owner_id` config field independently of the allowlist; they can be detected as owner whether or not their sender ID also appears in the allowlist.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The `USER_template.md` file MUST include example values for all fields used by the `UserProfile` struct: `SenderID`, `DisplayName`, `Role`, `Permissions`, and a sample raw markdown body.
- **FR-002**: The `USER_template.md` MUST show examples for both `owner` and `invited` role values.
- **FR-003**: The `USER_template.md` MUST include an example `Permissions` list with at least three example permission entries and a comment explaining how to add or remove permissions.
- **FR-004**: The resolver MUST determine whether the incoming sender ID belongs to the owner before assigning a role. Owner identity MUST be derived from a dedicated `owner_id` field in the channel configuration file (e.g., `config/channels.yml`); it MUST NOT be inferred from the allowlist or any other source.
- **FR-004a**: The `role` field inside a `USER_<platform>_<sender_id>.md` profile file is informational only. It MUST NOT be used to grant `UserRoleOwner`; only the `owner_id` config field determines owner status. A profile declaring `role: owner` for a sender who does not match `owner_id` MUST be treated as `UserRoleInvited`.
- **FR-005**: When the sender is identified as the owner, the resolver MUST read their `USER_<platform>_<sender_id>.md` profile and assign `UserRoleOwner` along with the permissions listed in that file.
- **FR-006**: When the owner's profile file is missing, the resolver MUST assign `UserRoleOwner` with full access (all available permissions) and log a structured warning identifying the missing file path.
- **FR-007**: When the sender is on the allowlist but is not the owner, the resolver MUST check for the presence of `USER_<platform>_<sender_id>.md` in the workspace users directory.
- **FR-008**: If the profile file is found for an allowed sender, the resolver MUST parse and apply the permissions declared in that file.
- **FR-009**: If the profile file is not found for an allowed sender, the resolver MUST assign `UserRoleInvited` with no permissions, log a structured warning, and permit conversational plain-text responses only. All tool and skill invocations from a zero-permission `invited` sender MUST be rejected.
- **FR-016**: When an allowed sender's profile file is missing, the system MUST send a one-time alert to the owner identifying the sender and stating that their profile file needs to be created. Duplicate alerts for the same sender MUST be suppressed until the condition is resolved (i.e., the profile file is created).
- **FR-010**: When a message arrives from a sender not on the allowlist, the system MUST reject the message without processing it.
- **FR-011**: On the first rejection of an unauthorised sender, the system MUST send an alert to the owner identifying the sender ID and the time of the attempt.
- **FR-012**: After alerting the owner about an unauthorised sender, the system MUST enter a standoff period during which further messages from that same sender are silently dropped with no additional alerts sent.
- **FR-013**: The standoff period duration MUST be configurable.
- **FR-014**: Once the standoff period expires, if a new message arrives from the same previously-unauthorised sender, the system MUST alert the owner once more and reset the standoff window.
- **FR-015**: All rejection and alert events MUST be logged with structured fields including sender ID, timestamp, and reason for rejection.

### Key Entities

- **UserProfile**: Represents a resolved user with `SenderID`, `DisplayName`, `Role` (`owner` or `invited`), `Permissions` (explicit list), and `RawMarkdown` (full profile content for agent context injection).
- **Allowlist**: The configured set of sender IDs permitted to interact with the system. The owner's sender ID must be identifiable within or alongside this list.
- **Standoff Record**: A time-bounded record of an unauthorised sender that has already triggered an owner alert, used to suppress duplicate alerts within the standoff window.
- **Owner Alert**: A notification sent to the owner's channel when an unauthorised sender is detected for the first time (or after their standoff window expires).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: 100% of messages from the owner's sender ID are resolved with `UserRoleOwner` and the permissions from their profile file, with zero misclassifications.
- **SC-002**: 100% of messages from allowlisted non-owner senders with a valid profile file are granted exactly the permissions declared in that file — no more, no less.
- **SC-003**: 100% of messages from senders not on the allowlist are rejected without being processed.
- **SC-004**: The owner receives exactly one alert per unauthorised sender per standoff window — no duplicate alerts within the window.
- **SC-005**: A new operator can correctly create a working user profile file using only `USER_template.md` as a reference, without consulting source code.
- **SC-006**: All rejection and alert events are captured in structured logs and visible in the log monitoring dashboard within the normal log ingestion delay.
- **SC-007**: The owner receives exactly one alert per allowed sender whose profile file is missing — no duplicate alerts until the profile is created and the condition is resolved.

## Assumptions

- Owner identity is determined by a dedicated `owner_id` field in the channel configuration file (e.g., `config/channels.yml`). The allowlist and the `owner_id` field are separate concerns; the owner can be identified independently of whether their sender ID also appears in the allowlist.
- The owner's sender ID is unique; there is exactly one owner at any given time.
- The `USER_<platform>_<sender_id>.md` profile file format uses a parseable structure (e.g., YAML frontmatter or a defined markdown section) that the resolver can extract `Role` and `Permissions` from. The exact format will be defined during planning.
- The standoff store is in-memory and does not persist across restarts; a restart clears all standoff records. Persistence across restarts is out of scope for this feature. Expired entries are evicted lazily on next access; no background cleanup goroutine or size cap is required at home-lab scale.
- "Alerting the owner" means sending a Telegram message to the owner's chat via the existing butler messaging mechanism.
- The allowlist is the single source of truth for permitted senders; senders not on the allowlist are never processed regardless of any other condition.
- Mobile or web UI for managing user profiles is out of scope; profiles are managed by editing markdown files directly.
