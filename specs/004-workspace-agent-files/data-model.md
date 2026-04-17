# Data Model: Workspace Agent Configuration Files

**Feature**: 004-workspace-agent-files  
**Date**: 2026-04-18

---

## Entities

### AgentSoul

Parsed representation of `workspace/SOUL.md`. Contains the agent's personality, tone, hard limits, and any capability descriptions declared by the operator.

| Field | Type | Source | Notes |
|-------|------|--------|-------|
| `WhoYouAre` | string | `## Who You Are` section | Persona paragraph(s) |
| `Tone` | string | `## Tone` section | Communication style descriptor |
| `HardLimits` | string | `## Hard Limits` section | Rules the agent never breaks |
| `Capabilities` | string | `## Capabilities` section | Used in self-introduction greeting |
| `RawContent` | string | Full file | Full Markdown for future use |
| `SystemPrompt` | string | Assembled | Identity preamble + all sections joined; passed as LLM `system` field |

**Validation rules**:
- `SystemPrompt` must be non-empty after assembly (at minimum, the identity preamble is always present).
- Empty sections are skipped during assembly; no error is raised.

---

### AgentProcedures

Parsed representation of `workspace/AGENTS.md`. Contains the operational checklist and task workflows injected into LLM context messages.

| Field | Type | Source | Notes |
|-------|------|--------|-------|
| `EverySession` | string | `## Every Session` section | Startup checklist items |
| `TaskWorkflows` | string | `## Task Workflows` section | Named workflows |
| `MemoryRules` | string | `## Memory Rules` section | Retention and recall rules |
| `Escalation` | string | `## Escalation` section | When to escalate to owner |
| `RawContent` | string | Full file | Full Markdown for future use |
| `ContextBlock` | string | Assembled | All sections joined; prepended to message array as labelled context |

**Validation rules**:
- `ContextBlock` may be empty if the file has no sections (operator started from scratch). No error; LLM call proceeds without the procedural context block.

---

### AgentIdentity

Parsed representation of `workspace/IDENTITY.md`. Contains routing and display metadata for the agent.

| Field | Type | Source | Notes |
|-------|------|--------|-------|
| `Name` | string | `- **Name**:` in `## Identity` | Agent display name (e.g. "Haebee") |
| `AgentID` | string | `- **Agent ID**:` in `## Identity` | Unique identifier (e.g. "haebee-001") |
| `Role` | string | `- **Role**:` in `## Identity` | Functional role label (e.g. "home-butler") |
| `Emoji` | string | `- **Emoji**:` in `## Identity` | Optional emoji signature |
| `Timezone` | string | `- **Timezone**:` in `## Identity` | Agent's local timezone (e.g. "Asia/Singapore") |

**Validation rules**:
- `Name` defaults to `"Haebee"` if not present (template always includes it).
- `AgentID` defaults to `"haebee-001"` if not present.
- `Role` defaults to `"home-butler"` if not present.

---

### WorkspaceConfig

The top-level struct returned from the workspace loading phase. Holds the three parsed entities and is passed to the agent loop at construction time.

| Field | Type | Notes |
|-------|------|-------|
| `Soul` | AgentSoul | Parsed SOUL.md |
| `Procedures` | AgentProcedures | Parsed AGENTS.md |
| `Identity` | AgentIdentity | Parsed IDENTITY.md |

**Lifecycle**: Created once during `main()` startup. Immutable after creation. Safe for concurrent read access with no locks.

---

## File Format Definitions

### IDENTITY.md — Key-Value Parsing

Identity fields use a consistent `- **Key**: Value` pattern within the `## Identity` section, matching the same convention used in `workspace/users/USER_*.md` identity sections.

```markdown
## Identity
- **Name**: Haebee
- **Agent ID**: haebee-001
- **Role**: home-butler
- **Emoji**: 🏠
- **Timezone**: Asia/Singapore
```

Parser extracts the value after the last `: ` on each `- **Key**:` line.

### SOUL.md — Section Content Parsing

All sections use `## SectionName` headings. Content between headings is captured as raw multi-line strings.

### AGENTS.md — Section Content Parsing

Same `## SectionName` pattern as SOUL.md. The `## Every Session` section may contain checklist-style lines (`- [ ]`/`- [x]`) which are preserved verbatim in the assembled context block.

---

## Entity Relationships

```text
WorkspaceConfig
  ├── AgentSoul          (1:1, loaded from SOUL.md)
  ├── AgentProcedures    (1:1, loaded from AGENTS.md)
  └── AgentIdentity      (1:1, loaded from IDENTITY.md)

AgentSoul.SystemPrompt   ← assembled by concatenating:
  [Identity preamble from AgentIdentity]
  [WhoYouAre + Tone + HardLimits + Capabilities sections]

AgentProcedures.ContextBlock ← assembled by concatenating:
  [EverySession + TaskWorkflows + MemoryRules + Escalation sections]

AnthropicAgentLoop
  ├── depends on WorkspaceConfig (injected at construction)
  └── uses Soul.SystemPrompt and Procedures.ContextBlock per LLM call
```

---

## State Transitions

Workspace files follow this loading state machine per file:

```
[Startup]
    ↓
[File exists?]
  YES → [File empty/whitespace?]
            YES → WARN + load embedded template content (in-memory only) → [READY]
            NO  → parse file → [READY]
  NO  → WARN + copy embedded template to workspace/  → parse template → [READY]

[READY] → WorkspaceConfig field populated → service accepts connections
```
