# Feature Specification: Butler Skills via SKILL.md Files

**Feature Branch**: `008-butler-skills`  
**Created**: 2026-04-29  
**Status**: Draft  
**Input**: User description: "I would like to build a feature that will grant the home butler 'skills' to perform tasks. These 'skills' will be powered by SKILL.md files that follow Anthropic's Agent Skills open standard. All SKILL.md files should be stored in workspace/skills/<SKILL_NAME>/ folders."

## Clarifications

### Session 2026-04-30

- Q: What mechanism triggers the skill registry to reload at runtime — filesystem event watching, periodic polling, or a manual owner command? → A: Manual owner command only. The system must be stringent; only the owner can create skills and trigger a reload.
- Q: Who can invoke an installed skill — any household member, or is invocation role-restricted? → A: Each skill declares its allowed roles via a `metadata.allowed-roles` field in its SKILL.md frontmatter. Skills without this field are open to all household members.
- Q: How are skill instructions merged into the butler's conversation context when a skill is activated? → A: Inject the full skill body into the system prompt for the matched request only. Injection occurs only when a skill is confirmed as matched via semantic search against the `description` field — never pre-emptively. This follows the Agent Skills progressive disclosure principle: only `name` and `description` are held in memory at all times; the full body is loaded on demand to keep the context window optimised.
- Q: When semantic search finds a partial/borderline match below the high-confidence threshold, should the butler silently fall through to default behaviour, or ask the user to clarify? → A: Ask the user a clarifying question (e.g., "Did you mean to use the [Skill Name] skill?"). Only activate the skill if the user confirms.
- Q: Should skill activation events be logged, and if so should the owner be able to query usage conversationally? → A: Yes — log each activation event (skill name, confidence tier, user role, timestamp) and allow the owner to query usage summaries conversationally (e.g., "how many times was the Reminder skill used this week?").

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Butler Discovers and Applies a Skill (Priority: P1)

A household member sends the home butler a request that matches an installed skill (e.g., "remind me to take my medication at 8pm"). The butler recognises the request matches an available skill, loads that skill's instructions, and executes the task according to the skill's defined workflow — returning a confirmation response to the user.

**Why this priority**: This is the core value of the feature. Without the ability to discover and apply skills, no other story is useful.

**Independent Test**: Install a single skill in `workspace/skills/` and send the butler a matching request. The butler should respond using that skill's workflow and confirm task completion.

**Acceptance Scenarios**:

1. **Given** a skill exists with no `allowed-roles` declared and the user's request is a high-confidence match, **When** the request is received, **Then** the butler immediately loads the skill and responds according to its instructions without asking for confirmation.
2. **Given** a skill is installed and the requesting user has a permitted role, **When** the butler activates it at high confidence, **Then** the response is coherent with the skill's intended behaviour and not generic.
3. **Given** a user's request is a borderline-confidence match for an installed skill, **When** the request is received, **Then** the butler asks "Did you mean to use the [Skill Name] skill?" before activating it.
4. **Given** the butler has asked a skill clarification question, **When** the user confirms, **Then** the butler activates the skill and responds according to its instructions.
5. **Given** the butler has asked a skill clarification question, **When** the user declines, **Then** the butler handles the request via its default behaviour with no further mention of skills.
6. **Given** no installed skill meets even the borderline-confidence threshold, **When** a request is received, **Then** the butler responds using its default behaviour without errors and without mentioning skills.
7. **Given** a skill declares `metadata.allowed-roles: owner` in its frontmatter, **When** a household member without the owner role sends a matching request, **Then** the butler does NOT activate the skill and informs the user they do not have permission to use it.
8. **Given** a skill declares `metadata.allowed-roles: owner` in its frontmatter, **When** the owner sends a matching request, **Then** the butler activates the skill normally.

---

### User Story 2 - Owner Installs and Activates a New Skill (Priority: P2)

The butler owner adds a new skill by placing a folder containing a valid `SKILL.md` file under `workspace/skills/<SKILL_NAME>/`, then issues an explicit reload command to the butler (e.g., "reload skills"). Only after the owner triggers this reload does the new skill become available for matching against future user requests — no automatic detection occurs.

**Why this priority**: Skills have no value if they cannot be added or updated. Restricting reload to an explicit owner command prevents unauthorised or accidental changes from taking effect, keeping the skill set intentionally controlled.

**Independent Test**: Drop a new skill folder into `workspace/skills/` while the butler is running. Confirm the skill is NOT yet active. Then issue the reload command as the owner and verify the butler now uses the new skill without a full service restart.

**Acceptance Scenarios**:

1. **Given** a new skill folder is placed in `workspace/skills/` at runtime but no reload command is issued, **When** a matching request is received, **Then** the butler does NOT use the new skill (registry unchanged).
2. **Given** a new skill folder is placed in `workspace/skills/` and the owner issues the reload command, **When** a matching request is subsequently received, **Then** the butler uses the new skill without requiring a full service restart.
3. **Given** an existing skill's `SKILL.md` is updated and the owner issues the reload command, **When** the next matching request arrives, **Then** the butler uses the updated instructions.
4. **Given** a skill folder is removed and the owner issues the reload command, **When** a request that previously matched it is received, **Then** the butler falls back to default behaviour gracefully.
5. **Given** a household member (non-owner) attempts to issue the reload command, **When** the command is processed, **Then** the butler refuses and informs the user that only the owner can reload skills.

---

### User Story 3 - Butler Reports Available Skills (Priority: P3)

A household member or owner asks the butler "what can you do?" or "list your skills." The butler responds with the names and descriptions of all currently loaded skills, so users know what specialised capabilities are available.

**Why this priority**: Discovery improves usability. Users cannot leverage skills they are unaware of.

**Independent Test**: Install two or more skills and trigger a reload, then ask the butler to list its capabilities. Verify the response includes the name and description from each loaded skill.

**Acceptance Scenarios**:

1. **Given** three skills are loaded in the registry and the requesting user has permission to invoke all three, **When** a user asks "what skills do you have?", **Then** the butler lists all three by name and short description.
2. **Given** three skills are loaded but one is restricted to the owner role and the requesting user is not the owner, **When** the user asks for the skills list, **Then** the butler lists only the two skills the user is permitted to invoke.
3. **Given** no skills are loaded (or none the user can invoke), **When** a user asks for the skills list, **Then** the butler states it has no specialised skills available to them.

---

### User Story 4 - Invalid or Malformed Skill is Ignored (Priority: P4)

The owner accidentally places a malformed or incomplete `SKILL.md` (missing required frontmatter fields such as `name` or `description`) in `workspace/skills/` and then triggers a reload. The butler skips that skill during the reload, logs a warning, and continues operating normally without crashing.

**Why this priority**: Resilience is important in a home environment where non-technical users may manage files. The butler must never fail due to a bad skill file.

**Independent Test**: Place a skill folder with a missing `name` field in `workspace/skills/` and trigger a reload. Confirm the butler completes the reload without error and excludes the invalid skill from its active skill set.

**Acceptance Scenarios**:

1. **Given** a skill folder contains a `SKILL.md` missing required fields, **When** a reload is triggered, **Then** the butler skips that skill and records a warning.
2. **Given** a skill folder contains no `SKILL.md` at all, **When** a reload is triggered, **Then** the butler ignores the folder without error.
3. **Given** valid and invalid skill folders coexist, **When** a reload is triggered, **Then** only valid skills are active in the registry.

---

### User Story 5 - Owner Queries Skill Usage History (Priority: P3)

The butler owner asks a conversational question about how skills have been used (e.g., "how many times was the Reminder skill used this week?" or "show me a summary of skill usage"). The butler reads from a persistent activation log and returns a summary covering the requested scope.

**Why this priority**: Gives the owner visibility into whether skills are being matched correctly and how frequently they are used — useful for tuning or removing underused skills. Shares priority P3 with skill listing since both are discovery/audit capabilities rather than core task execution.

**Independent Test**: Activate a skill multiple times across different users and confidence tiers, then ask the owner "show me skill usage this week." Verify the response accurately reflects the logged activations.

**Acceptance Scenarios**:

1. **Given** several skill activations have occurred, **When** the owner asks "how many times was the [Skill Name] skill used this week?", **Then** the butler returns the correct count for that skill within the requested time window.
2. **Given** activations from multiple skills and multiple user roles have been logged, **When** the owner asks for a usage summary, **Then** the butler lists each skill with its activation count, broken down by user role.
3. **Given** no activations have been recorded yet, **When** the owner queries usage, **Then** the butler states that no skill activations have been recorded.
4. **Given** a household member (non-owner) asks for the skill usage summary, **When** the request is processed, **Then** the butler refuses and informs the user that usage history is only available to the owner.
5. **Given** the owner requests usage for a specific time window (e.g., "last month"), **When** the request is processed, **Then** the butler filters the log to that window and returns only matching entries.

---

### Edge Cases

- What happens when two skills have the same `name` field but live in differently-named folders? The system should use the folder name as the canonical identifier and reject or warn about the duplicate name.
- What happens when a `SKILL.md` file is very large (exceeds recommended 500-line guidance)? The butler should load it but may warn about performance impact.
- What happens when a skill references an asset file (e.g., `scripts/run.sh`) that does not exist? The butler should surface a clear error when attempting to use that specific skill, without affecting other skills.
- What happens when a skill's description is so broad it matches nearly every user request? The butler should apply a confidence threshold and prefer the most specific match.
- What happens if the owner issues a reload command while a skill is actively being used to handle an in-flight request? The in-flight request completes using the pre-reload registry; the new registry takes effect for subsequent requests.
- What happens when a skill's `allowed-roles` value is unrecognised (e.g., a typo)? The butler should treat it as a restricted skill, deny access to all non-owner users, and log a warning about the unrecognised role value.
- What happens when a user tries to invoke a role-restricted skill and has no role assigned? The butler denies access and informs the user they lack the required permission.
- What happens when the butler asks a clarifying question for a borderline skill match but the user's follow-up response is itself ambiguous? The butler treats the response as a decline and falls through to default behaviour.
- What happens when multiple skills are at borderline-confidence for the same request? The butler asks about the single highest-scoring candidate only; it does not present multiple options simultaneously.
- What happens when the skill activation log grows very large over time? The log format should support efficient time-bounded queries; archiving or rotation strategy is out of scope for this feature.
- What happens when the owner queries usage for a skill name that no longer exists in the registry? The butler should still return historical counts from the log, noting that the skill is no longer installed.
- What happens if the activation log file is missing or unreadable when a usage query is made? The butler informs the owner that usage data is unavailable and logs an error, but continues operating normally.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The butler MUST scan the `workspace/skills/` directory at startup and load the metadata-only portion (`name`, `description`, and `metadata` frontmatter fields) of all valid skill definitions found in immediate subdirectories. Full skill body content MUST NOT be loaded at this stage.
- **FR-002**: Each skill MUST be represented by a folder containing at minimum a `SKILL.md` file with valid frontmatter fields: `name` (1–64 chars, lowercase alphanumeric and hyphens) and `description` (1–1024 chars). Skills MAY declare an optional `metadata.allowed-roles` field containing one or more role names (comma-separated) that are permitted to invoke the skill.
- **FR-003**: The butler MUST perform semantic search against the in-memory `description` fields of all loaded skills to find the best candidate match for an incoming user request. Matching follows a three-tier confidence model:
  - **High confidence**: The skill is activated immediately (proceed to FR-004).
  - **Borderline confidence**: The butler presents a clarifying question naming the candidate skill (e.g., "Did you mean to use the [Skill Name] skill?") and waits for user confirmation before activating. If the user confirms, the skill is activated; if the user declines or does not confirm, the request is handled via default behaviour.
  - **Low confidence / no match**: The request is handled entirely via the butler's default behaviour with no mention of skills.
- **FR-004**: Only when a skill is confirmed as matched (FR-003) MUST the butler load the full body of that skill's `SKILL.md` from disk and inject it into the system prompt for that request. No skill body content is loaded or injected unless a match is confirmed. This ensures the context window is not burdened by unrelated skill instructions.
- **FR-005**: The butler MUST reload the skill registry only when an explicit reload command is issued by the owner; no automatic filesystem watching or periodic polling occurs. The skill registry MUST NOT change between reload events.
- **FR-006**: Skills MAY include optional supporting files in subdirectories (`scripts/`, `references/`, `assets/`) that the butler can reference when executing the skill.
- **FR-007**: The butler MUST gracefully skip any skill folder with a missing, unreadable, or invalid `SKILL.md` during a reload or startup scan, and log a warning identifying the problematic folder.
- **FR-008**: The butler MUST be able to respond to requests for a list of currently available skills, including each skill's name and description.
- **FR-009**: Skill folder names MUST match the `name` field in the corresponding `SKILL.md` frontmatter; mismatches MUST be treated as invalid.
- **FR-010**: The skills system MUST be AI-provider-agnostic — no provider-specific folder naming conventions (e.g., `.claude/`) should be used; the `workspace/skills/` path is the sole location.
- **FR-011**: The skill reload command MUST be restricted to the owner; any attempt by a non-owner household member to issue this command MUST be rejected with a clear refusal message.
- **FR-012**: Before activating a matched skill, the butler MUST check the skill's `metadata.allowed-roles` field against the requesting user's role. If the user's role is not listed, the butler MUST decline to activate the skill and respond with a clear permission-denied message.
- **FR-013**: A skill with no `metadata.allowed-roles` field declared MUST be treated as open to all authenticated household members.
- **FR-014**: An unrecognised value in `metadata.allowed-roles` MUST be treated as a restricted role — access denied to all non-owner users — and a warning MUST be logged at load time.
- **FR-015**: The skills listing returned in response to a user's discovery request (FR-008) MUST be filtered to include only skills the requesting user is permitted to invoke.
- **FR-016**: Every confirmed skill activation (whether triggered directly at high confidence or confirmed by the user after a borderline-confidence clarification) MUST be recorded as an entry in a persistent skill activation log. Each entry MUST capture: skill name, confidence tier (high or borderline-confirmed), user role, and timestamp.
- **FR-017**: The butler MUST be able to answer owner queries about skill usage by reading the activation log and returning counts or summaries scoped by skill name, user role, or time window as requested. This capability MUST be restricted to the owner.
- **FR-018**: The skill activation log MUST be stored on the filesystem in the `workspace/skills/` directory, consistent with the project's filesystem-based persistence approach. The log format MUST support time-bounded queries without requiring a full scan in all cases.

### Key Entities

- **Skill**: A named, self-contained capability bundle stored as a folder under `workspace/skills/`. Defined by a `SKILL.md` file with frontmatter metadata and body instructions. May include optional supporting files.
- **Skill Metadata**: The frontmatter section of `SKILL.md` containing `name`, `description`, and optional fields (`license`, `compatibility`, `metadata`, `allowed-tools`). The home butler extends the standard `metadata` block with an optional `allowed-roles` key (comma-separated role names) to declare which user roles may invoke the skill. Loaded at startup or reload for discovery and held in the Skill Registry — the only skill data kept in memory at all times.
- **Skill Instructions**: The Markdown body of `SKILL.md`, containing step-by-step guidance, examples, and edge-case handling. Loaded from disk on demand only when the skill has been confirmed as matched for a specific request, then injected into the system prompt for that request. Not held in memory between requests.
- **Skill Registry**: The in-memory collection of skill metadata (name, description, allowed-roles) for all currently valid skills. Populated at startup and updated only when the owner issues an explicit reload command. Does not hold full skill body content — only the fields needed for matching and access control.
- **Skill Activation Log**: A persistent, append-only record stored on the filesystem under `workspace/skills/`. Each entry records a confirmed skill activation: skill name, confidence tier (high or borderline-confirmed), user role, and timestamp. Queryable by the owner to audit usage patterns. Never exposed to non-owner household members.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: All valid skills in `workspace/skills/` are available for use within 5 seconds of the butler starting or completing a reload.
- **SC-002**: When a user request clearly matches an installed skill, the butler applies that skill in 100% of cases (zero misses for unambiguous matches).
- **SC-003**: The butler continues operating normally when one or more invalid skill folders are present — zero crashes or degraded responses attributable to malformed skills.
- **SC-004**: Users can discover all currently loaded skills in a single interaction, with the butler returning names and descriptions for every skill in the registry.
- **SC-005**: Following an owner-issued reload command, the updated skill registry is fully operational within 5 seconds.
- **SC-006**: An owner can add a skill by placing a correctly structured folder and issuing the reload command — no code changes or configuration edits required.
- **SC-007**: A reload command issued by a non-owner is rejected 100% of the time with no change to the skill registry.
- **SC-008**: A skill invocation attempt by a user whose role is not listed in the skill's `allowed-roles` is denied 100% of the time, with a clear permission-denied response returned to the user.
- **SC-009**: The skills listing shown to any user contains only skills that user is permitted to invoke — no role-restricted skills are disclosed to unauthorised users.
- **SC-010**: The system prompt size does not grow with the number of installed skills during normal operation; skill body content contributes to the context window only for the single request in which its skill is matched.
- **SC-011**: When a borderline-confidence skill match is found, the butler presents a clarifying question in 100% of such cases before activating the skill; no skill is activated without explicit user confirmation in the borderline scenario.
- **SC-012**: Every confirmed skill activation is recorded in the activation log; zero activations are silently lost between the moment of activation and log persistence.
- **SC-013**: The owner can obtain a correct usage count for any installed skill within a specified time window in a single conversational exchange.
- **SC-014**: A usage query issued by a non-owner household member is denied 100% of the time with no log data disclosed.

## Assumptions

- The `workspace/skills/` directory is managed by the butler owner who has filesystem access; household members do not add skills directly.
- New or updated skills placed in `workspace/skills/` take effect only after the owner explicitly issues a reload command; the butler does not detect filesystem changes on its own.
- Skills are expected to be small and focused; the system is not designed to handle skills with tens of thousands of lines of instructions.
- The butler already has an established mechanism for processing user requests and generating responses (from features 004–007); skill activation augments this pipeline rather than replacing it.
- Only the immediate subdirectories of `workspace/skills/` are scanned for skills; deeply nested skill folders are out of scope for this feature.
- Skill matching is performed via semantic search against the `description` field of each skill in the registry. Only metadata (`name`, `description`, `allowed-roles`) is held in memory; full skill body content is read from disk only on a confirmed match.
- The progressive disclosure model from the Agent Skills open standard is foundational: Stage 1 — metadata loaded at startup; Stage 2 — full body injected into system prompt on match; Stage 3 — supporting files referenced by the skill body loaded as needed.
- Concurrent modification of skill files during active execution of that skill is an edge case that may produce undefined behaviour; this is acceptable for a home environment.
- Mobile or web UI for managing skills is out of scope; skill management is filesystem-based only.
