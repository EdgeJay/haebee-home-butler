# Feature Specification: Workspace Agent Configuration Files

**Feature Branch**: `004-workspace-agent-files`  
**Created**: 2026-04-18  
**Status**: Draft  
**Input**: User description: "it is time to work on the workspace files needed to setup the agent: AGENTS.md, SOUL.md and IDENTITY.md. I would like to setup template files for the 3 markdown files and they should be loaded during the startup of the butler service. There should be loaders and parsers setup to read and load the files. The content of the markdown files will be used to either build context in messages sent to LLM models, or as part of system prompts sent to the LLM models."

## Overview

The butler service needs three Markdown workspace configuration files — `SOUL.md`, `AGENTS.md`, and `IDENTITY.md` — to define the AI agent's personality, operational procedures, and routing identity. These files are loaded at service startup and their content shapes how the agent interacts with users via LLM models.

- **SOUL.md** defines who the agent is: its personality, tone, and hard limits. This content is injected as a foundational system prompt at every LLM session.
- **AGENTS.md** defines how the agent works: startup checklists, task workflows, and decision rules. This content is used to build operational context in messages sent to the LLM.
- **IDENTITY.md** defines how the agent is labeled: display name, unique ID, and role. This metadata is used for routing and message signing in multi-agent setups.

## User Scenarios & Testing *(mandatory)*

### User Story 1 — Operator Customises Agent Personality via SOUL.md (Priority: P1)

An operator edits `workspace/SOUL.md` before starting the butler service, setting the agent's name, tone, and any hard limits (e.g., "never discuss competitor products"). On the next startup the agent behaves according to those definitions, and all user interactions reflect the configured personality.

**Why this priority**: Without SOUL.md loading correctly, the agent has no persistent character and system prompts are meaningless. It is the foundational layer all other stories depend on.

**Independent Test**: Start the butler with a SOUL.md defining a specific tone (e.g., "formal"). Send a greeting from an authorised user. Observe via structured logs that `soul_loaded=true` and verify the outbound LLM request contains SOUL.md content in the system prompt field.

**Acceptance Scenarios**:

1. **Given** a valid `workspace/SOUL.md` exists, **When** the butler service starts, **Then** the file is parsed, its sections are extracted, and the content is available as the agent's base system prompt for all subsequent LLM calls.
2. **Given** `workspace/SOUL.md` is missing at startup, **When** the butler service starts, **Then** it copies the bundled template to `workspace/SOUL.md`, logs a structured WARN, and continues startup using the template content.
3. **Given** `workspace/SOUL.md` exists but is empty or contains only whitespace, **When** the butler service starts, **Then** the service logs a structured WARN, falls back to the bundled template content in memory (without overwriting the file), and continues normally.

---

### User Story 2 — Operator Configures Agent Procedures via AGENTS.md (Priority: P2)

An operator edits `workspace/AGENTS.md` to define the agent's startup checklist, task workflows, and memory rules. At service startup the butler loads and parses this file so its procedural content can be injected into LLM context messages alongside user conversation history.

**Why this priority**: Operational procedures shape the agent's behaviour in tasks. Without them the agent acts without a defined workflow, but the service is still usable with default procedures, making this lower priority than SOUL.md.

**Independent Test**: Start the butler with an AGENTS.md containing a custom "Every Session" checklist item. Send a message triggering a task. Verify via structured logs that `agents_loaded=true` and that the LLM request context includes AGENTS.md procedural content.

**Acceptance Scenarios**:

1. **Given** a valid `workspace/AGENTS.md` exists, **When** the butler service starts, **Then** the file is parsed and its procedural content is available for injection into LLM context messages.
2. **Given** `workspace/AGENTS.md` is missing at startup, **When** the butler service starts, **Then** it copies the bundled template to `workspace/AGENTS.md`, logs a structured WARN, and continues startup using the template content.
3. **Given** `workspace/AGENTS.md` is present and valid, **When** an LLM call is made, **Then** the parsed AGENTS.md content is included in the context portion of the request (not as the system prompt).

---

### User Story 3 — Operator Sets Agent Routing Identity via IDENTITY.md (Priority: P3)

An operator edits `workspace/IDENTITY.md` to assign the agent a display name, unique agent ID, and functional role. This metadata is loaded at startup and used when the agent signs messages or is addressed in multi-agent routing scenarios.

**Why this priority**: Identity metadata is important for multi-agent setups but does not affect single-user butler operation, making it lower priority than personality or procedures.

**Independent Test**: Start the butler with an IDENTITY.md containing a display name and agent ID. Verify via structured logs that `identity_loaded=true` and that the resolved agent name matches the file.

**Acceptance Scenarios**:

1. **Given** a valid `workspace/IDENTITY.md` exists, **When** the butler service starts, **Then** the agent's display name, ID, and role are resolved from the file and available for use throughout the service.
2. **Given** `workspace/IDENTITY.md` is missing at startup, **When** the butler service starts, **Then** it copies the bundled template to `workspace/IDENTITY.md`, logs a structured WARN, and continues with defaults.
3. **Given** `workspace/IDENTITY.md` defines a display name, **When** the agent sends a response, **Then** the outbound LLM context may reference the configured agent name.

---

### User Story 4 — Operator Uses Template Files as Starting Points (Priority: P4)

When the butler service is deployed fresh, bundled template files exist so that an operator does not need to create `SOUL.md`, `AGENTS.md`, or `IDENTITY.md` from scratch. The templates include inline comments explaining each section and example values demonstrating correct structure.

**Why this priority**: Templates reduce operator friction but are not required for the service to function once custom files are present.

**Independent Test**: Delete all three workspace files, start the butler. Verify that all three files are auto-created from templates in `workspace/`, the service starts successfully, and the template content is used for the initial LLM configuration.

**Acceptance Scenarios**:

1. **Given** no workspace agent files exist, **When** the service starts, **Then** all three template files are copied to `workspace/` and structured INFO logs confirm each file was created.
2. **Given** the operator opens any of the three newly created files, **Then** each file contains inline comments explaining every section and realistic example values.

---

### User Story 5 — End-to-End Verification: Butler Greets and Introduces Itself via Messaging Channel (Priority: P5)

After the butler service starts with all three workspace files loaded, an authorised user sends any initial message to the butler through the configured messaging channel (e.g., Telegram). The butler replies with a personalised greeting using its configured name, introduces itself by describing what it can do (drawn from its loaded configuration), and offers the user at least one concrete suggestion for what to try next.

**Why this priority**: This is the end-to-end proof that workspace file loading translates into real, visible agent behaviour for a user. It depends on all four earlier stories being complete, making it a natural integration milestone rather than a prerequisite for the service to run.

**Independent Test**: Start the butler with all three workspace files fully configured. Send any text message from an authorised user via the messaging channel. Verify the reply: (1) addresses the user using the butler's configured name from IDENTITY.md, (2) contains a self-introduction reflecting the personality/tone from SOUL.md, and (3) includes at least one suggestion for what the user can do next based on the agent's configured capabilities.

**Acceptance Scenarios**:

1. **Given** all three workspace files are loaded and the service is running, **When** an authorised user sends any message via the messaging channel, **Then** the butler replies with a greeting that incorporates the agent name defined in IDENTITY.md.
2. **Given** SOUL.md defines the agent's personality and capabilities description, **When** the butler sends its greeting response, **Then** the response includes a self-introduction that reflects the configured tone and describes what the butler can do.
3. **Given** AGENTS.md defines available workflows or task types, **When** the butler sends its greeting response, **Then** the response includes at least one concrete suggestion for what the user can do next (e.g., "You can ask me to…").
4. **Given** none of the workspace files have been customised and template defaults are in use, **When** an authorised user sends any message, **Then** the butler still responds with a coherent greeting, self-introduction, and suggestions drawn from the template content.

---

### Edge Cases

- What happens when `workspace/SOUL.md` contains only whitespace with no meaningful content?
- What happens when any of the three files cannot be read due to filesystem permission errors?
- How does the system behave if SOUL.md sections are present but their body text is empty (heading only)?
- What happens when `IDENTITY.md` contains duplicate field definitions?
- How does the system handle an unusually large workspace file (e.g., SOUL.md exceeding 1 MB)?
- What happens if a user sends a message before all three workspace files have finished loading at startup?

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The service MUST load `workspace/SOUL.md` during startup and make its parsed content available as the base system prompt for all LLM calls.
- **FR-002**: The service MUST load `workspace/AGENTS.md` during startup and make its parsed content available for injection into LLM context messages.
- **FR-003**: The service MUST load `workspace/IDENTITY.md` during startup and make the agent's display name, ID, and role available for use throughout the service.
- **FR-004**: Each workspace file MUST be parsed by a dedicated loader that extracts named sections (delimited by `##` headings) into structured representations usable by downstream LLM call assembly.
- **FR-005**: If any of the three workspace files is missing at startup, the service MUST auto-create it by copying the corresponding bundled template file into `workspace/`, log a structured WARN, and continue using the template content.
- **FR-006**: If any of the three workspace files exists but is empty or contains only whitespace, the service MUST log a structured WARN and fall back to the bundled template content in memory without overwriting the file.
- **FR-007**: Bundled template files MUST exist for all three workspace files and MUST include inline comments explaining each section and example values for every field.
- **FR-008**: `SOUL.md` content MUST be placed in the system prompt field of LLM requests, not in the context/message body.
- **FR-009**: `AGENTS.md` content MUST be injected into the context/message body of LLM requests alongside conversation history, not in the system prompt.
- **FR-010**: `IDENTITY.md` MUST define at minimum: agent display name, unique agent ID, and functional role label.
- **FR-011**: All three loaders MUST emit structured log lines at startup confirming load status (`loaded_from_disk`, `created_from_template`, or `fallback_to_default`) with fields `component`, `file`, and `status`.
- **FR-012**: Loading and parsing of all three workspace files MUST complete before the service begins accepting inbound messages.
- **FR-013**: After initial load, the parsed workspace content MUST be safe for concurrent read access without additional locking in callers.
- **FR-014**: When an authorised user sends any message to the butler via the messaging channel, the agent MUST reply with a greeting that incorporates the agent name defined in IDENTITY.md.
- **FR-015**: The greeting response MUST include a self-introduction that reflects the personality and tone defined in SOUL.md and describes what the butler is capable of doing.
- **FR-016**: The greeting response MUST include at least one actionable suggestion for what the user can do next, derived from the agent's configured capabilities (as defined in AGENTS.md or SOUL.md).
- **FR-017**: If the workspace files have not been customised (template defaults are active), the greeting response MUST still be coherent and informative, using the template content as the basis for the reply.

### Key Entities

- **AgentSoul**: Parsed representation of SOUL.md — contains personality definition text, tone descriptor, hard-limit rules, and the assembled system prompt string for LLM injection.
- **AgentProcedures**: Parsed representation of AGENTS.md — contains startup checklist items, named task workflows, memory rules, and the assembled context string for LLM injection.
- **AgentIdentity**: Parsed representation of IDENTITY.md — contains display name, agent ID string, and functional role label.
- **WorkspaceAgentLoader**: The loading abstraction responsible for reading a workspace Markdown file, detecting absence/emptiness, falling back to bundled templates, and returning a parsed result.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: All three workspace files are loaded, parsed, and available for LLM use within the normal service startup sequence — operators observe `soul_loaded`, `agents_loaded`, and `identity_loaded` status entries in startup logs.
- **SC-002**: A fresh deployment with no pre-existing workspace files starts successfully with all three template files auto-created and the service fully operational with no manual intervention.
- **SC-003**: LLM requests demonstrably include SOUL.md content in the system prompt and AGENTS.md content in the context body — verifiable via structured request logs or unit tests asserting prompt assembly.
- **SC-004**: An operator can customise the agent's personality, procedures, or identity by editing a single Markdown file and restarting the service, with no code changes required.
- **SC-005**: All file-not-found and empty-file conditions at startup are handled gracefully — the service never fails to start due to missing or malformed workspace agent files.
- **SC-006**: Each template file is self-explanatory via inline comments such that a non-technical operator can fill it in correctly without consulting external documentation.
- **SC-007**: An authorised user messaging the butler for the first time receives a reply that includes the agent's configured name, a description of its capabilities, and at least one actionable next-step suggestion — confirming end-to-end that workspace file loading is reflected in real agent responses.

## Assumptions

- The workspace directory is `workspace/` relative to the service working directory, consistent with the existing `workspace/users/` layout for user profile files.
- Bundled template files ship with the repository under `workspace/` or an equivalent embedded resource path; the exact bundling mechanism is an implementation detail.
- The LLM integration layer (agent loop / dispatcher) already accepts a configurable system prompt string and a context body string; this feature populates those inputs but does not redesign the LLM call interface.
- All three workspace files are loaded once at startup and held in memory for the lifetime of the process; live-reload without restart is out of scope.
- File sizes are expected to be modest (well under 1 MB per file); no streaming or chunked parsing is required.
- Existing `workspace/users/USER_*.md` user profile files are out of scope and unaffected by this feature.
- The service runs as a single process on a single host; no distributed configuration sync is required.
