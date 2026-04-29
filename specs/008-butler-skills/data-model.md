# Data Model: Butler Skills via SKILL.md Files

**Feature**: 008-butler-skills  
**Date**: 2026-04-30

---

## Entities

### SkillMetadata

Holds the discovery-time information parsed from a skill's `SKILL.md` frontmatter. Stored in the Skill Registry and kept in memory at all times.

| Field | Type | Source | Constraints |
|---|---|---|---|
| `Name` | `string` | frontmatter `name` | 1–64 chars; `[a-z0-9]` and `-` only; no leading/trailing/consecutive hyphens; must equal folder name |
| `Description` | `string` | frontmatter `description` | 1–1024 chars |
| `AllowedRoles` | `[]string` | frontmatter `metadata.allowed-roles` | comma-split string; empty slice means open to all |
| `FolderPath` | `string` | filesystem path | absolute path to skill directory |
| `License` | `string` | frontmatter `license` | optional; informational only |
| `Compatibility` | `string` | frontmatter `compatibility` | optional; ≤ 500 chars; informational only |
| `RawMetadata` | `map[string]any` | frontmatter `metadata` | full metadata block preserved for extensibility |

**Validation rules**:
- `Name` must exactly match the base name of `FolderPath`.
- `Description` must not be empty after trimming whitespace.
- A skill with any validation failure is excluded from the registry and a warning is logged.

---

### SkillEntry

Extends `SkillMetadata` with a cached embedding vector, computed once at load/reload time.

| Field | Type | Notes |
|---|---|---|
| `SkillMetadata` | `SkillMetadata` | embedded |
| `DescriptionEmbedding` | `[]float32` | cosine-similarity vector from Ollama `Embed()` API; length depends on model |

**Lifecycle**:
- Created when the Skill Registry loads or reloads.
- Discarded when the skill is removed from the registry or a reload replaces it.
- Never persisted to disk; always recomputed on reload.

---

### SkillActivationLogEntry

One record in the append-only activation log (`workspace/skills/SKILL_ACTIVITY.log`). Written as a single JSON object on one line (JSONL format).

| Field | JSON key | Type | Notes |
|---|---|---|---|
| `Timestamp` | `timestamp` | `string` (ISO 8601 UTC) | Written first in each line to support forward-scan time filtering |
| `SkillName` | `skill_name` | `string` | Canonical skill name from registry |
| `ConfidenceTier` | `confidence_tier` | `"high"` \| `"borderline-confirmed"` | Only confirmed activations are logged |
| `UserRole` | `user_role` | `string` | e.g. `"owner"`, `"invited"` |
| `SessionID` | `session_id` | `string` | For correlation with gateway/agent logs |

**Example line**:
```json
{"timestamp":"2026-04-30T10:15:00Z","skill_name":"reminder","confidence_tier":"high","user_role":"invited","session_id":"telegram-12345-1746000000"}
```

**Persistence rules**:
- Append-only; entries are never modified or deleted.
- Written under a `sync.Mutex` to prevent interleaved lines under concurrent activation.
- Log file path: `workspace/skills/SKILL_ACTIVITY.log`.
- If the file does not exist it is created on first write.
- Log archiving / rotation is out of scope for this feature.

---

### PendingSkillMatch

Ephemeral, held only in memory. Represents a borderline-confidence match awaiting user confirmation for a given session.

| Field | Type | Notes |
|---|---|---|
| `SkillName` | `string` | Name of the candidate skill |
| `Score` | `float32` | Raw cosine similarity score that triggered the borderline tier |

**Lifecycle**:
- Created when the skill matcher returns a borderline-confidence result and the butler sends a clarifying question.
- Consumed (and cleared) when the user's next message confirms or declines.
- Also cleared if the session ends or a new unrelated message is received that doesn't map to a confirmation.
- Stored in an in-memory `sync.Map[sessionID → PendingSkillMatch]` within the `internal/skills` package.

---

## Filesystem Layout

```text
workspace/
└── skills/
    ├── SKILL_ACTIVITY.log          ← append-only JSONL activation log
    └── <skill-name>/               ← one directory per skill (name must be valid)
        ├── SKILL.md                ← required: frontmatter + body
        ├── scripts/                ← optional: executable scripts
        ├── references/             ← optional: reference documents
        └── assets/                 ← optional: templates, data files
```

**Scan rules**:
- Only immediate subdirectories of `workspace/skills/` are scanned.
- Directories without a `SKILL.md` file are silently skipped (no warning needed — they may be asset-only folders placed by the owner by mistake).
- Directories whose `SKILL.md` fails validation are skipped with a warning log.

---

## Skill Registry State Machine

```
              startup / reload command issued
                         │
                         ▼
              ┌─────────────────────┐
              │  Scan workspace/    │
              │  skills/ directory  │
              └─────────┬───────────┘
                        │ for each subdirectory
                        ▼
              ┌─────────────────────┐    validation
              │  Parse SKILL.md     │─────failure───► Skip + warn log
              │  frontmatter        │
              └─────────┬───────────┘
                        │ valid
                        ▼
              ┌─────────────────────┐
              │  Compute description│
              │  embedding (Ollama) │
              └─────────┬───────────┘
                        │
                        ▼
              ┌─────────────────────┐
              │  Add SkillEntry to  │
              │  registry (replace  │
              │  any previous entry │
              │  with same name)    │
              └─────────────────────┘
```

After reload completes, the new registry atomically replaces the old one (swap under `sync.RWMutex` write lock).

---

## Configuration Extensions

### `config/providers.yml` — new field

```yaml
ollama:
  base_url: http://ollama:11434
  model: llama3.2
  embedding_model: nomic-embed-text   # optional; falls back to model if absent
```

### `config/runtime.yml` — new `skills` block

```yaml
skills:
  workspace_dir: workspace/skills        # relative to repo root
  high_confidence_threshold: 0.80        # float [0,1]; skill activated immediately
  borderline_confidence_threshold: 0.60  # float [0,1]; clarifying question sent
```
