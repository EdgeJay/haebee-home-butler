# Tasks: Butler Skills via SKILL.md Files

**Input**: Design documents from `specs/008-butler-skills/`  
**Prerequisites**: plan.md ✓ spec.md ✓ research.md ✓ data-model.md ✓ contracts/skills-interfaces.md ✓ quickstart.md ✓

**Organization**: Tasks are grouped by user story to enable independent implementation and testing of each story.

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks in the current batch)
- **[Story]**: Which user story this task belongs to (US1–US5)

---

## Phase 1: Setup

**Purpose**: Workspace directory, config struct extensions, and skill interfaces skeleton — no story work starts until these are complete.

- [ ] T001 Create `workspace/skills/` directory with `.gitkeep` so Docker workspace volume includes the skills path at startup
- [ ] T002 Add `SkillsConfig` struct to `internal/config/loader.go` (fields: `WorkspaceDir string`, `HighConfidenceThreshold float32`, `BorderlineConfidenceThreshold float32`) and unmarshal from a `skills:` block in `config/runtime.yml`
- [ ] T003 [P] Add `skills:` block with defaults to `config/runtime.yml` (`workspace_dir: workspace/skills`, `high_confidence_threshold: 0.80`, `borderline_confidence_threshold: 0.60`)

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Core types, parser, activation log, and Ollama embed method that ALL user stories depend on. No user story can begin until this phase is complete.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [ ] T004 Define all interface and value types in `internal/skills/interfaces.go`: `SkillLoader`, `SkillMatcher`, `SkillBodyLoader`, `SkillLister`, `SkillAccessChecker`, `SkillActivationLogger`, `SkillActivationReader`, `PendingSkillStore`, `ConfidenceTier` constants (`high`, `borderline`, `none`), `MatchResult`, `SkillSummary`, `ActivationEntry`, `PendingMatch`
- [ ] T005 [P] Implement SKILL.md frontmatter YAML parser and body extractor in `internal/skills/parser.go`: extract YAML block between `---` delimiters using `go.yaml.in/yaml/v4`, populate `SkillFrontmatter` struct, validate `name` format (`^[a-z0-9][a-z0-9-]*[a-z0-9]$` or single char), validate `name` matches folder basename, validate `description` non-empty, split `metadata.allowed-roles` on commas
- [ ] T006 [P] Unit tests for parser in `internal/skills/parser_test.go`: valid SKILL.md, missing `name`, empty `description`, name/folder mismatch, invalid name characters, missing frontmatter delimiters, empty file, `allowed-roles` parsing (single, multiple, absent)
- [ ] T007 [P] Add `Embed(ctx context.Context, inputs []string) ([][]float32, error)` method to `internal/providers/ollama.go` wrapping `ollamaapi.Client.Embed()` with structured slog logging (latency, model, input count)
- [ ] T008 [P] Unit tests for `OllamaClient.Embed` in `internal/providers/ollama_test.go` using the existing test-double pattern
- [ ] T009 Implement `ActivationLog` struct in `internal/skills/log.go`: `Append(ActivationEntry) error` writes one JSONL line under `sync.Mutex`; creates the log file if absent; `Query(from, to time.Time, skillName string) ([]ActivationEntry, error)` forward-scans lines, unmarshals JSON, filters by timestamp range and optional skill name
- [ ] T010 Unit tests for activation log in `internal/skills/log_test.go`: append writes correct JSONL, query filters by time window, query filters by skill name, missing log returns empty slice, concurrent appends produce valid file

**Checkpoint**: Foundation complete — all user stories can now begin.

---

## Phase 3: User Story 1 — Butler Discovers and Applies a Skill (Priority: P1) 🎯 MVP

**Goal**: When a user's message semantically matches an installed skill, the butler loads that skill's body and injects it into the system prompt for that request only. Borderline matches prompt a clarifying question.

**Independent Test**: Install a single skill in `workspace/skills/reminder/SKILL.md`, send the butler a request matching the description at high confidence, and verify the response follows the skill's instructions and differs from the default response.

- [ ] T011 [P] [US1] Implement `SkillRegistry` in `internal/skills/registry.go`: scan workspace skills dir, parse each `SKILL.md` via parser, compute description embedding via Ollama Embed, store `SkillEntry` (metadata + `[]float32` embedding) in `sync.RWMutex`-protected `map[string]SkillEntry`; implement `Load(ctx) error`, `Reload(ctx) error` (atomic swap), `CanInvoke(skillName, role string) bool`, `LoadBody(skillName string) (string, error)`, `List(role string) []SkillSummary`
- [ ] T012 [P] [US1] Unit tests for `SkillRegistry` in `internal/skills/registry_test.go`: load from temp dir with valid skills, invalid folder skipped with warning, reload replaces registry atomically, `CanInvoke` returns true for open skills, true for matching role, false for non-matching role
- [ ] T013 [P] [US1] Implement `PendingSkillStore` in `internal/skills/pending.go` using `sync.Map`: `Set(sessionID string, match PendingMatch)`, `Get(sessionID string) (PendingMatch, bool)`, `Clear(sessionID string)`
- [ ] T014 [P] [US1] Unit tests for `PendingSkillStore` in `internal/skills/pending_test.go`: set/get/clear lifecycle, concurrent access from multiple goroutines
- [ ] T015 [US1] Implement `EmbeddingMatcher` in `internal/skills/matcher.go`: accept `SkillRegistry` and Ollama embed provider; `Match(ctx, request string) (MatchResult, error)` calls `Embed` for the request text, computes cosine similarity against each cached `SkillEntry.DescriptionEmbedding`, returns the best result tiered against configured thresholds
- [ ] T016 [P] [US1] Unit tests for `EmbeddingMatcher` in `internal/skills/matcher_test.go`: cosine similarity correctness for known vectors, high-confidence tier, borderline tier, no-match tier (score below borderline), single skill, empty registry
- [ ] T017 [US1] Extend `OllamaAgentLoop` in `internal/agent/loop.go`: add `skillMatcher SkillMatcher`, `bodyLoader SkillBodyLoader`, `accessChecker SkillAccessChecker`, `pendingStore PendingSkillStore`, `activationLogger SkillActivationLogger` fields; add Step 2 (pending confirmation check — look up `pendingStore.Get(sessionID)`, detect affirmative/negative keywords, load and inject body on confirm, clear on confirm or decline) and Step 3 (new skill match — call `matcher.Match`, tier-switch: high confidence activates and logs, borderline sets pending and returns clarifying question without calling Ollama, none falls through) to `Dispatch()`
- [ ] T018 [P] [US1] Unit tests for skill dispatch in `internal/agent/loop_test.go`: high-confidence match injects skill body into system prompt, borderline match returns clarifying question without Ollama call, user confirms borderline match and skill is activated, user declines borderline match and Ollama is called without skill body, no-match falls through to default Ollama call, role-denied skill returns permission message
- [ ] T019 [US1] Wire `SkillRegistry`, `EmbeddingMatcher`, `PendingSkillStore`, `ActivationLog` into `cmd/haebee/main.go`: read `OLLAMA_EMBED_MODEL` env var (default `OLLAMA_MODEL`), construct each component, pass to `NewOllamaAgentLoop`
- [ ] T020 [US1] Integration test for end-to-end skill activation in `internal/skills/integration_test.go` (requires Ollama; build-tag `//go:build integration`): load a real SKILL.md, send a clearly matching request, assert skill body appears in system prompt and activation is logged

**Checkpoint**: User Story 1 fully functional and independently testable.

---

## Phase 4: User Story 2 — Owner Installs and Activates a New Skill (Priority: P2)

**Goal**: The owner issues "reload skills" and the registry is refreshed from disk. Non-owners are denied. New skill placed without a reload is NOT active yet.

**Independent Test**: With butler running, drop a new skill folder into `workspace/skills/`, confirm it is not matched, issue "reload skills" as owner, then confirm the skill is now matched.

- [ ] T021 [US2] Add owner command pre-dispatch step (Step 1) to `internal/agent/loop.go`: detect "reload skills" keyword pattern; if `msg.UserProfile.Role == UserRoleOwner` call `skillRegistry.Reload(ctx)` and return a success/summary response; if non-owner return permission-denied response without reloading
- [ ] T022 [P] [US2] Unit tests for reload command in `internal/agent/loop_test.go`: owner triggers reload and receives confirmation, non-owner denied with no registry change, reload response lists count of loaded skills
- [ ] T023 [US2] Integration test for reload flow in `internal/skills/integration_test.go`: initial load without new skill, drop skill folder, confirm no match, owner sends reload, confirm skill is now matched, confirm non-owner reload is denied

**Checkpoint**: User Stories 1 and 2 independently functional.

---

## Phase 5: User Story 3 — Butler Reports Available Skills (Priority: P3)

**Goal**: Any user can ask what skills are available. The response is filtered to only show skills the requesting user is permitted to invoke.

**Independent Test**: Load three skills (one owner-only), ask as an invited user, verify only two are listed; ask as owner, verify all three are listed.

- [ ] T024 [US3] Add skill listing command handler to `internal/agent/loop.go` Step 1: detect "what skills", "list skills", "what can you do" patterns; call `skillRegistry.List(msg.UserProfile.Role)` and format names + descriptions; if list is empty return "no skills available to you" message
- [ ] T025 [P] [US3] Unit tests for skill listing in `internal/agent/loop_test.go`: invited user sees open skills only, owner sees all skills, empty list message returned when no permitted skills, response includes name and description for each skill

**Checkpoint**: User Stories 1, 2, and 3 independently functional.

---

## Phase 6: User Story 4 — Invalid or Malformed Skill is Ignored (Priority: P4)

**Goal**: Any invalid skill folder encountered during load or reload is silently skipped with a warning log; the butler never crashes or degrades due to a bad skill file.

**Independent Test**: Place a skill folder with a missing `name` field, one with no `SKILL.md`, and one valid skill — trigger a reload, verify only the valid skill is active and warnings were logged for the invalid ones.

- [ ] T026 [P] [US4] Add comprehensive unit tests for invalid-skill resilience in `internal/skills/registry_test.go`: folder with missing `SKILL.md` (ignored, no warning), folder with `SKILL.md` missing `name` (skipped, warning logged), folder with name/folder mismatch (skipped, warning logged), folder with empty `description` (skipped, warning logged), mix of valid and invalid folders (only valid in registry), unrecognised `allowed-roles` value (skill loaded but access checker logs warning)
- [ ] T027 [US4] Integration test for mixed valid/invalid skill directories in `internal/skills/integration_test.go`: create temp dir with valid + invalid skills, load registry, assert only valid skills are present and warning logs were emitted

**Checkpoint**: All four user stories independently functional; system is resilient to malformed input.

---

## Phase 7: User Story 5 — Owner Queries Skill Usage History (Priority: P3)

**Goal**: The owner can ask the butler for activation counts per skill, broken down by user role and optionally filtered by time window. Non-owners are denied.

**Independent Test**: Activate two different skills multiple times (varying roles and days), then ask the owner for a usage summary and a per-skill count for a specific week — verify the numbers match the activation log.

- [ ] T028 [US5] Add skill usage query command handler to `internal/agent/loop.go` Step 1: detect "skill usage", "skill stats", "how many times was [skill] used" patterns; if owner, call `activationLog.Query(from, to, skillName)` and format a summary by skill and role; if non-owner return permission-denied response
- [ ] T029 [P] [US5] Unit tests for usage query command in `internal/agent/loop_test.go`: owner receives correct counts for named skill within time window, owner receives full summary across all skills, non-owner is denied, query for skill with no history returns zero count, query when log is missing returns graceful error message
- [ ] T030 [US5] Integration test for end-to-end usage query in `internal/skills/integration_test.go`: activate skills as different roles, query as owner for specific skill and time window, assert counts match logged entries, assert non-owner query is denied

**Checkpoint**: All five user stories independently functional.

---

## Phase 8: Polish & Cross-Cutting Concerns

**Purpose**: Observability review, constitutional amendment, and final validation.

- [ ] T031 [P] Amend Article III workspace file table in `.specify/memory/constitution.md`: replace `skills/<name>.md` row with `workspace/skills/<SKILL_NAME>/SKILL.md` describing the subdirectory structure; document the amendment rationale inline
- [ ] T032 [P] Review all new `slog` log lines in `internal/skills/` and `internal/agent/loop.go` against Article VIII requirements: every line must include `component`, `session_id` (where applicable), `user_id` (where applicable), and `message` fields
- [ ] T033 [P] Run quickstart.md end-to-end validation: create a sample skill, reload, invoke via matching message, list skills, query usage — verify all steps produce expected responses
- [ ] T034 Run `go test ./...` against Docker-based test environment and confirm all unit and integration tests pass with no failures

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: No dependencies — start immediately
- **Foundational (Phase 2)**: Depends on Phase 1 completion — **BLOCKS all user stories**
- **US1 (Phase 3)**: Depends on Phase 2 — no dependency on other stories
- **US2 (Phase 4)**: Depends on Phase 2; integrates with US1 (registry reload uses same SkillRegistry)
- **US3 (Phase 5)**: Depends on Phase 2; uses `SkillRegistry.List()` added in US1 (T011)
- **US4 (Phase 6)**: Depends on Phase 2; validates parser + registry behaviour established in US1
- **US5 (Phase 7)**: Depends on Phase 2 (activation log); activation log entries created in US1 (T017/T019)
- **Polish (Phase 8)**: Depends on all user story phases complete

### User Story Dependencies

- **US1 (P1)**: Start after Phase 2 — no story dependencies; delivers standalone MVP
- **US2 (P2)**: Start after Phase 2 — depends on US1's `SkillRegistry` (T011) for reload
- **US3 (P3)**: Start after US1 completes (needs `SkillRegistry.List()` from T011)
- **US4 (P4)**: Start after Phase 2 — validation-focused, no dependency on US1–US3
- **US5 (P3)**: Start after US1 completes (needs activation logger wired in T019)

### Within Each User Story

- Data structures and interfaces before services
- Services before agent loop integration
- Unit tests before or alongside implementation (Article VII)
- Integration tests after unit implementation is complete
- Story complete before moving to next priority

### Parallel Opportunities

| Batch | Tasks | Notes |
|---|---|---|
| Phase 1 | T001, T002; T003 [P] with T002 | T001 and T002 sequential (T002 reads workspace dir); T003 parallel with T002 |
| Phase 2 batch A | T005 [P], T007 [P] | Both after T004; different packages |
| Phase 2 batch B | T006 [P], T008 [P], T009 | After batch A; T006 after T005, T008 after T007, T009 after T004 |
| Phase 2 batch C | T010 | After T009 |
| US1 batch A | T011 [P], T013 [P] | Registry and PendingStore; different files |
| US1 batch B | T012 [P], T014 [P], T015 | Tests parallel; T015 (matcher) after T011 registry |
| US1 batch C | T016 [P] | After T015 |
| US1 batch D | T017 | After T011, T013, T015; agent loop integration |
| US1 batch E | T018 [P], T019 | T018 parallel with T019; T020 after T019 |

---

## Parallel Example: User Story 1

```
# After Phase 2 completes, launch US1 batch A in parallel:
Task T011: Implement SkillRegistry in internal/skills/registry.go
Task T013: Implement PendingSkillStore in internal/skills/pending.go

# After T011 completes, launch US1 batch B in parallel:
Task T012: Unit tests for SkillRegistry in internal/skills/registry_test.go
Task T014: Unit tests for PendingSkillStore in internal/skills/pending_test.go
Task T015: Implement EmbeddingMatcher in internal/skills/matcher.go

# After T015 completes:
Task T016: Unit tests for EmbeddingMatcher in internal/skills/matcher_test.go

# After T011, T013, T015 complete:
Task T017: Extend OllamaAgentLoop in internal/agent/loop.go

# After T017 completes, parallel:
Task T018: Unit tests for skill dispatch in internal/agent/loop_test.go
Task T019: Wire skills into cmd/haebee/main.go
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1: Setup
2. Complete Phase 2: Foundational (**critical — blocks everything**)
3. Complete Phase 3: User Story 1
4. **STOP and VALIDATE**: Send a matching request and verify skill activation
5. Deploy and demo the core skill capability

### Incremental Delivery

1. Phase 1 + 2 → Foundation ready
2. Phase 3 (US1) → Core skill matching and activation (**MVP**)
3. Phase 4 (US2) → Owner can update skill set at runtime
4. Phase 5 (US3) → Users can discover available skills
5. Phase 6 (US4) → System is resilient to malformed skills
6. Phase 7 (US5) → Owner can audit skill usage
7. Phase 8 → Polish and constitution update

---

## Notes

- `[P]` tasks involve different files and have no unresolved dependencies within their batch
- `[USN]` label maps each task to its user story for traceability
- Article VII mandates full test coverage for the agent loop — all loop changes require unit tests
- Integration tests require Ollama running via Docker Compose (`make dev`)
- Commit after each checkpoint (end of each user story phase) for clean rollback points
- Constitution amendment (T031) must be merged as part of this feature — do not leave it as a follow-up
