# Implementation Plan: Butler Skills via SKILL.md Files

**Branch**: `008-butler-skills` | **Date**: 2026-04-30 | **Spec**: [spec.md](spec.md)  
**Input**: Feature specification from `specs/008-butler-skills/spec.md`

## Summary

Introduce a `internal/skills` package that loads, validates, and semantically matches `SKILL.md` files stored in `workspace/skills/<SKILL_NAME>/` subdirectories. When a user message matches a skill at sufficient confidence (via Ollama embedding + cosine similarity), the skill's body is injected into the system prompt for that request only — following the Agent Skills progressive disclosure model. Owner commands trigger explicit registry reload and activation-log queries. Role-based access control is enforced per-skill via a `metadata.allowed-roles` frontmatter field.

## Technical Context

**Language/Version**: Go 1.26  
**Primary Dependencies**: `github.com/ollama/ollama/api` (existing — used for embeddings and chat); `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing — SKILL.md frontmatter parsing); Go stdlib `sync`, `os`, `bufio`, `path/filepath`, `strings`, `math`, `encoding/json`  
**Storage**: Filesystem — `workspace/skills/<name>/SKILL.md` (skill definitions); `workspace/skills/SKILL_ACTIVITY.log` (append-only JSONL activation log)  
**Testing**: `go test ./...` (Go standard toolchain; no third-party test frameworks per Article VII)  
**Target Platform**: linux/amd64, linux/arm64, darwin/arm64 (Article II)  
**Project Type**: Internal package within the existing Haebee Go binary (Article I)  
**Performance Goals**: Registry load/reload completes within 5 seconds for a reasonable skill set (SC-001, SC-005); per-request skill matching adds no Ollama round-trip (embeddings cached in registry)  
**Constraints**: No new third-party runtime dependencies; no new Docker services; skill body injected into system prompt only on confirmed match (SC-010)  
**Scale/Scope**: Home environment — tens of skills at most; single-file activation log is sufficient

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Article | Status | Notes |
|---|---|---|
| I — Go only | ✅ Pass | All new code is Go. YAML parsing uses existing `go.yaml.in/yaml/v4`. No new runtime language. |
| II — Portability | ✅ Pass | No hardcoded paths; workspace dir is configurable. No OS-specific syscalls. Compiles on all three target platforms. |
| III — Config via files | ⚠️ **Deviation** (justified) | Constitution lists `skills/<name>.md` (flat). This feature uses `workspace/skills/<name>/SKILL.md` (subdirectory). Justified: Agent Skills open standard requires directories for bundled assets. No existing flat skill files exist. **Required follow-up: amend Article III file table.** |
| IV — Docker-first | ✅ Pass | No new Docker services. `workspace/skills/` is mounted under the existing workspace volume. |
| V — Security | ✅ Pass | Owner-only reload and usage query enforced. Role-based invocation checked before skill activation. Skill bodies are not injected into system prompt until match is confirmed (no speculative prompt injection). |
| VI — Modularity | ✅ Pass | New `internal/skills/` package. Dependency flows: `agent → skills`. Skills package does not import `gateway`. |
| VII — Testing | ✅ Pass | Unit tests: parser, cosine similarity, access checker, log reader/writer. Integration tests: full load+match cycle against Ollama. |
| VIII — Observability | ✅ Pass | Structured JSON logs for every registry load, skill match, activation, reload command, and log query. |

## Project Structure

### Documentation (this feature)

```text
specs/008-butler-skills/
├── plan.md              ← this file
├── research.md          ← Phase 0 output
├── data-model.md        ← Phase 1 output
├── quickstart.md        ← Phase 1 output
├── contracts/
│   └── skills-interfaces.md   ← Phase 1 output
└── tasks.md             ← Phase 2 output (/speckit.tasks — NOT created here)
```

### Source Code (repository root)

```text
internal/
└── skills/
    ├── parser.go          ← SKILL.md frontmatter YAML parser + body extractor
    ├── parser_test.go
    ├── registry.go        ← in-memory SkillRegistry (sync.RWMutex); implements SkillLoader, SkillLister, SkillAccessChecker, SkillBodyLoader
    ├── registry_test.go
    ├── matcher.go         ← Ollama-embedding-based cosine similarity matcher; implements SkillMatcher
    ├── matcher_test.go
    ├── log.go             ← JSONL activation log writer + reader; implements SkillActivationLogger, SkillActivationReader
    ├── log_test.go
    ├── pending.go         ← in-memory pending borderline match store; implements PendingSkillStore
    ├── pending_test.go
    └── interfaces.go      ← all interface definitions (SkillLoader, SkillMatcher, SkillBodyLoader, SkillLister, SkillAccessChecker, SkillActivationLogger, SkillActivationReader, PendingSkillStore)

internal/agent/
├── loop.go                ← extended with skill pre-dispatch logic (reload command, usage query, skill match + inject)
└── loop_test.go           ← extended with skill integration scenarios

internal/config/
├── loader.go              ← extended to parse new `skills` block in runtime.yml and `embedding_model` in providers.yml
└── loader_test.go

workspace/skills/
├── SKILL_ACTIVITY.log     ← auto-created on first activation
└── <example-skill>/       ← owner-managed; not committed
    └── SKILL.md
```

**Structure Decision**: Single-project layout (existing). New `internal/skills` package follows the existing package-per-concern pattern. No new top-level directories. The `workspace/skills/` directory is owned by the operator and mounted via the existing workspace Docker volume.

## Complexity Tracking

| Deviation | Why Needed | Simpler Alternative Rejected Because |
|---|---|---|
| Subdirectory skill structure (`workspace/skills/<name>/SKILL.md`) vs. constitution's flat `skills/<name>.md` | Agent Skills open standard requires directory structure for bundled assets (`scripts/`, `references/`, `assets/`). Progressive disclosure Stage 3 depends on co-located supporting files. | Flat `.md` files cannot accommodate bundled assets without breaking standard compliance. No existing flat files to migrate. |

**Remediation requirement**: Amend Article III's workspace file table to replace `skills/<name>.md` with `workspace/skills/<SKILL_NAME>/SKILL.md` before this feature is merged.

## Phase 0: Research

**Status**: Complete — see [research.md](research.md)

Key decisions resolved:
1. Semantic matching via Ollama `Embed()` + cosine similarity (no new dependencies)
2. Separate configurable `embedding_model` in `config/providers.yml`
3. Two configurable thresholds in `config/runtime.yml` (`high_confidence_threshold: 0.80`, `borderline_confidence_threshold: 0.60`)
4. Activation log as JSONL in `workspace/skills/SKILL_ACTIVITY.log`
5. Pending borderline state in `sync.Map[sessionID → PendingMatch]`
6. Owner command detection via pre-dispatch keyword check in agent loop
7. Article III deviation documented and justified
8. Description embeddings computed once at load time, cached in registry entries

## Phase 1: Design & Contracts

**Status**: Complete — see [data-model.md](data-model.md), [contracts/skills-interfaces.md](contracts/skills-interfaces.md), [quickstart.md](quickstart.md)

### Implementation Approach

#### `internal/skills/parser.go`

Parse a `SKILL.md` file in two passes:
1. Extract YAML frontmatter between the opening and closing `---` delimiters.
2. Parse the YAML block using `go.yaml.in/yaml/v4` into a `SkillFrontmatter` struct.
3. Return the Markdown body (everything after the closing `---`) separately.

Validation enforced at parse time: name format regex `^[a-z0-9][a-z0-9-]*[a-z0-9]$` (or single char `[a-z0-9]`), name length 1–64, description length 1–1024, folder name match.

#### `internal/skills/registry.go`

`SkillRegistry` struct with a `sync.RWMutex`-protected `map[string]SkillEntry`. Implements all read-only interfaces under the read lock and `Load`/`Reload` under the write lock. `Reload` builds a new map entirely before swapping, so read operations never see a partial state.

#### `internal/skills/matcher.go`

`EmbeddingMatcher` struct holding a reference to the Ollama client and the `SkillRegistry`. On `Match()`:
1. Acquire read lock on registry, copy skill entries (name + embedding).
2. Call `ollamaClient.Embed()` for the user request string.
3. For each skill, compute cosine similarity between request embedding and cached description embedding.
4. Return the highest-scoring entry tiered against the two configured thresholds.

Cosine similarity formula (pure Go, no dependency):
```
sim(A,B) = dot(A,B) / (|A| * |B|)
```

#### `internal/skills/log.go`

`ActivationLog` wraps a file path and a `sync.Mutex`. `Append()` opens the file in append mode, marshals the entry to JSON, writes one line, closes the file. `Query()` reads the file line by line, unmarshalling each JSON object and filtering by time window and optional skill name.

#### `internal/skills/pending.go`

`PendingSkillStore` wraps `sync.Map`. Three methods: `Set`, `Get`, `Clear`.

#### Agent loop changes (`internal/agent/loop.go`)

The `Dispatch()` method gains three new pre-Ollama steps:

**Step 1 — Owner command intercept** (before any skill or Ollama logic):
- If `msg.UserProfile.Role == UserRoleOwner`:
  - Check if message matches `reload skills` pattern → call `skillRegistry.Reload()`, return summary response.
  - Check if message matches `skill usage` / `skill stats` pattern → call `activationReader.Query()`, format and return summary.
- If message matches these patterns but user is not owner → return permission-denied response.

**Step 2 — Pending skill confirmation check**:
- If `pendingStore.Get(msg.SessionID)` returns a pending match:
  - Interpret message as confirmation or decline (check for affirmative/negative keywords).
  - If confirmed: clear pending, load skill body, inject into system prompt, proceed to Ollama.
  - If declined or ambiguous: clear pending, proceed to Ollama without skill injection.

**Step 3 — New skill match**:
- Call `matcher.Match(ctx, msg.Text)`.
- `ConfidenceHigh`: check `accessChecker.CanInvoke(result.SkillName, userRole)` → if permitted, load body, inject into system prompt, log activation, proceed to Ollama.
- `ConfidenceBorderline`: check access → if permitted, set pending in `pendingStore`, return clarifying question without calling Ollama.
- `ConfidenceNone`: proceed to Ollama without skill injection (no mention of skills in response).

**System prompt injection** (when skill body is confirmed):
```go
systemPrompt = systemPrompt + "\n\n## Active Skill: " + skillName + "\n\n" + skillBody
```

#### Config extensions

`RuntimeConfig` struct gains a `Skills` sub-struct:
```go
type SkillsConfig struct {
    WorkspaceDir                 string  `yaml:"workspace_dir"`
    HighConfidenceThreshold      float32 `yaml:"high_confidence_threshold"`
    BorderlineConfidenceThreshold float32 `yaml:"borderline_confidence_threshold"`
}
```

`ProvidersConfig` (or `OllamaConfig`) gains `EmbeddingModel string`.

### Testing Strategy

**Unit tests** (no Docker, no network):
- `parser_test.go`: valid SKILL.md, missing `name`, missing `description`, name/folder mismatch, missing frontmatter, empty file, large file.
- `registry_test.go`: load from temp directory, reload replaces entries, concurrent reads during reload, invalid skill skipped, empty directory.
- `matcher_test.go`: cosine similarity correctness (known vectors), tier boundary values, single skill, no skills.
- `log_test.go`: append writes correct JSONL, query filters by time range, query filters by skill name, missing log file returns empty result, concurrent appends.
- `pending_test.go`: set/get/clear lifecycle, concurrent access.

**Integration tests** (requires Ollama via Docker Compose):
- Full load + match cycle: load a real SKILL.md, send a matching request, verify high-confidence activation and system prompt injection.
- Reload: add a skill after initial load, reload, verify it is matched.
- Borderline flow: send a partially matching request, verify clarifying response, confirm, verify activation.
- Role enforcement: invited user attempts owner-only skill, verify denial.
- Reload command enforcement: invited user sends "reload skills", verify denial.

### Observability

Every operation logs with `slog` in JSON format per Article VIII:

| Event | Level | Fields |
|---|---|---|
| Registry load/reload start | `Info` | `component`, `skills_dir` |
| Skill loaded successfully | `Info` | `component`, `skill_name`, `folder_path` |
| Skill skipped (invalid) | `Warn` | `component`, `skill_name`, `folder_path`, `reason` |
| Registry load/reload complete | `Info` | `component`, `skill_count`, `duration_ms` |
| Skill match result | `Info` | `component`, `session_id`, `user_id`, `skill_name`, `tier`, `score` |
| Skill activated | `Info` | `component`, `session_id`, `user_id`, `skill_name`, `confidence_tier` |
| Skill denied (role) | `Warn` | `component`, `session_id`, `user_id`, `skill_name`, `user_role` |
| Reload command received | `Info` | `component`, `session_id`, `user_id` |
| Reload command denied | `Warn` | `component`, `session_id`, `user_id` |
| Activation log append | `Debug` | `component`, `skill_name`, `session_id` |
| Activation log query | `Info` | `component`, `user_id`, `from`, `to`, `skill_name` |
