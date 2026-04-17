# Contract: Workspace Agent File Formats

**Feature**: 004-workspace-agent-files  
**Date**: 2026-04-18  
**Type**: Internal file format contract  
**Consumers**: `internal/memory/` loaders, operator-authored workspace files

---

## Overview

This contract defines the canonical Markdown format for the three agent workspace configuration files. Any loader implementation must be able to parse files conforming to this contract. Any operator-authored file must conform to produce correct parsing.

---

## SOUL.md Format Contract

### Canonical Structure

```markdown
<!-- 
  SOUL.md — Agent Persona
  Edit this file to define who your butler is.
  Sections are loaded as the base system prompt for every LLM session.
-->

## Who You Are

[Freeform paragraph(s) describing the agent's identity, values, and purpose.]

## Tone

[Description of the communication style — e.g., "warm and helpful", "professional and concise".]

## Hard Limits

[Freeform list of absolute constraints — things the agent will never do.]

## Capabilities

[Description of what the butler can help with. Used in self-introductions on first contact.]
```

### Parser Contract

| Rule | Behaviour |
|------|-----------|
| Section detected by `## SectionName` | Everything until next `##` heading belongs to that section |
| Comments (`<!-- ... -->`) | Preserved in `RawContent`; included in section content |
| Unknown sections | Parsed and stored in `RawContent`; ignored by typed fields |
| Missing sections | Corresponding field is empty string; no error raised |
| Empty file | Loader falls back to embedded template (does not overwrite on disk) |
| Missing file | Loader copies embedded template to `workspace/SOUL.md`, uses it |

### System Prompt Assembly

```
[Identity preamble]
You are {AgentIdentity.Name} ({AgentIdentity.Role}).
Your Agent ID is {AgentIdentity.AgentID}. Your local timezone is {AgentIdentity.Timezone}.

[SOUL.md sections joined with double newline]
{WhoYouAre}

{Tone}

{HardLimits}

{Capabilities}
```

---

## AGENTS.md Format Contract

### Canonical Structure

```markdown
<!--
  AGENTS.md — Operating Instructions
  Edit this file to define how your butler behaves during tasks.
  Content is injected into LLM context (not system prompt) on every call.
-->

## Every Session

[Checklist or instructions evaluated at the start of every session.]
- [ ] Greet the user by name if this is their first message in the session.
- [ ] Review any pending tasks from the last session.

## Task Workflows

[Named, numbered procedures for common task types.]

## Memory Rules

[What information to retain and how to reference prior context.]

## Escalation

[When and how to escalate to the owner. What requires owner approval.]
```

### Parser Contract

| Rule | Behaviour |
|------|-----------|
| Section detection | Same `## SectionName` pattern as SOUL.md |
| Checklist lines (`- [ ]`, `- [x]`) | Preserved verbatim in section content |
| Empty sections | Corresponding field is empty string; skipped during assembly |
| Empty/missing file | Same fallback rules as SOUL.md |

### Context Block Assembly

```
# Agent Operating Instructions

## Every Session
{EverySession}

## Task Workflows
{TaskWorkflows}

## Memory Rules
{MemoryRules}

## Escalation
{Escalation}
```

Empty sections are omitted from the assembled block. The header `# Agent Operating Instructions` is always present when the block is non-empty.

---

## IDENTITY.md Format Contract

### Canonical Structure

```markdown
<!--
  IDENTITY.md — Agent Identity
  Edit this file to set your butler's name, ID, and role.
  These values appear in log lines and in the agent's self-introduction.
-->

## Identity

- **Name**: Haebee
- **Agent ID**: haebee-001
- **Role**: home-butler
- **Emoji**: 🏠
- **Timezone**: Asia/Singapore
```

### Parser Contract

| Rule | Behaviour |
|------|-----------|
| Field detected by `- **Key**:` pattern within `## Identity` section | Value is the string after the last `: ` on that line |
| Unknown `- **Key**:` entries | Silently ignored |
| Duplicate keys | Last occurrence wins |
| Missing `Name` | Defaults to `"Haebee"` |
| Missing `Agent ID` | Defaults to `"haebee-001"` |
| Missing `Role` | Defaults to `"home-butler"` |
| Missing `Emoji` | Defaults to `""` (empty, not used in system prompt) |
| Missing `Timezone` | Defaults to `"UTC"` |
| Empty/missing file | Same fallback rules as SOUL.md |

---

## Loader Log Contract

Every workspace file load operation MUST emit a structured log line with the following fields:

| Field | Type | Values |
|-------|------|--------|
| `component` | string | `"memory.Loader"` |
| `file` | string | Absolute path of the workspace file (or template path if used) |
| `status` | string | `"loaded_from_disk"` \| `"created_from_template"` \| `"fallback_to_default"` |
| `level` | slog level | `INFO` for `loaded_from_disk`; `WARN` for the other two |

Example (WARN — file was missing):
```json
{"time":"…","level":"WARN","msg":"workspace file missing; template copied","component":"memory.Loader","file":"/workspace/SOUL.md","status":"created_from_template"}
```

---

## Versioning

This contract applies to template version `1.0`. The embedded templates in `internal/memory/templates/` are the normative reference for all three formats. Operators may omit optional sections; they must not change the `## SectionName` headings of required sections (renaming a section causes its content to be parsed into `RawContent` only and ignored by the relevant typed field).
