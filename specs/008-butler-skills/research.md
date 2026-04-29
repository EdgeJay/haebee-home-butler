# Research: Butler Skills via SKILL.md Files

**Feature**: 008-butler-skills  
**Date**: 2026-04-30  
**Branch**: `008-butler-skills`

---

## Decision 1: Semantic Matching Mechanism

**Decision**: Ollama `Embed()` API + cosine similarity computed in Go stdlib.

**Rationale**: The Ollama Go client (`github.com/ollama/ollama/api`) already exposes a `Client.Embed()` method returning `[][]float32` embeddings (via `/api/embed`). Cosine similarity over float32 vectors is a trivial pure-Go computation with no dependency. This keeps the implementation entirely within the existing dependency set, produces deterministic scores for the same input pair, and avoids burning chat-model token quota on every incoming request.

**Alternatives considered**:
- *LLM classification prompt*: Ask the chat model "does this message match this skill?" for each skill. Non-deterministic, consumes chat tokens on every request, and scales O(n) with the skill count even for requests with no good match. Rejected.
- *BM25 / TF-IDF keyword matching*: Does not capture semantic similarity (e.g., "alert me" vs. a skill described as "Reminder"). Rejected for a home butler where natural-language variation is high.

---

## Decision 2: Embedding Model Configuration

**Decision**: A new optional `embedding_model` field is added to `config/providers.yml`. If absent, the skill matcher falls back to the configured chat model.

**Rationale**: Dedicated embedding models (e.g., `nomic-embed-text`, `mxbai-embed-large`) are purpose-built for vector similarity and produce significantly better quality embeddings than chat models. Making this configurable (without requiring it) keeps the quickstart path simple — users with only a chat model installed can still use the feature at lower accuracy — while allowing tuning without code changes.

**Alternatives considered**:
- *Hard-code embedding model name*: Inflexible, breaks on deployments without that specific model. Rejected.
- *Always reuse chat model*: Works out of the box but produces lower-quality embeddings. Acceptable as a fallback only.

---

## Decision 3: Confidence Thresholds

**Decision**: Two configurable thresholds in `config/runtime.yml` under a `skills` block:
- `high_confidence_threshold` (default: `0.80`) — skill activated immediately.
- `borderline_confidence_threshold` (default: `0.60`) — butler asks a clarifying question.
- Scores below `borderline_confidence_threshold` → default behaviour, no mention of skills.

**Rationale**: Cosine similarity for short natural-language descriptions against short user messages typically falls in the 0.5–0.95 range. 0.80 produces low false-positive activation; 0.60 captures plausible intent without surfacing unrelated skills. Both thresholds are configurable so the owner can tune without code changes (Article III: all behaviour controllable via files).

**Alternatives considered**:
- *Fixed thresholds in code*: Simpler to implement but violates Article III (behaviour locked in binary). Rejected.
- *Single threshold (activate or not)*: Loses the clarification flow required by the spec (FR-003). Rejected.

---

## Decision 4: Skill Activation Log Format

**Decision**: JSON Lines (JSONL) appended to `workspace/skills/SKILL_ACTIVITY.log`. Each line is a self-contained JSON object:
```json
{"timestamp":"2026-04-30T10:00:00Z","skill_name":"reminder","confidence_tier":"high","user_role":"invited","session_id":"telegram-123-1746000000"}
```

**Rationale**: Append-only writes are safe under concurrent access with a `sync.Mutex`. ISO 8601 timestamps at the start of each object allow forward-scan time-bounded reads without an index. Human-readable for debugging. Zero new dependencies. Consistent with the project's existing structured JSON log style (Article VIII).

**Alternatives considered**:
- *SQLite*: Better query performance but adds a CGO dependency, violating the spirit of Article I (static binary) and Article II (portability). Rejected.
- *CSV*: Harder to extend with new fields without breaking readers. Rejected.
- *Per-day log files*: Simpler time-based routing, but complicates cross-day queries and adds file-management overhead. Deferred — the single-file approach is sufficient until log size becomes a concern.

---

## Decision 5: Pending Skill State (Borderline Confirmations)

**Decision**: An in-memory `sync.Map` keyed on `sessionID`, holding the candidate `SkillName` string. Cleared on confirmation, decline, or a new non-confirmation message for the same session.

**Rationale**: Borderline pending state is ephemeral — it lives for exactly one conversational exchange (butler asks, user responds). No persistence is needed. `sync.Map` handles concurrent session access without a mutex. Tying state to the `sessionID` (which is already used for chat history) keeps the model consistent with the rest of the agent loop.

**Alternatives considered**:
- *Embed pending state into ChatHistoryStore metadata*: Would couple skill state to the memory package. Rejected — skills package should not depend on memory internals.
- *Redis or external store*: Speculative infrastructure (Article IV forbids adding services not yet needed). Rejected.

---

## Decision 6: Owner Command Detection

**Decision**: A pre-dispatch command parser added to `OllamaAgentLoop.Dispatch()` that checks for canonical owner command patterns before forwarding to Ollama. Two command families:
1. `reload skills` → triggers `SkillRegistry.Reload()`; only accepted from `UserRoleOwner`.
2. `skill usage [<name>] [<time-window>]` / `skill stats` → queries the activation log; only accepted from `UserRoleOwner`.

Pattern matching is exact-prefix/keyword-based (not LLM-driven) for determinism and zero token cost.

**Rationale**: Owner admin commands must be handled deterministically (not subject to LLM hallucination), must not consume Ollama chat tokens, and must be rejected for non-owners before reaching the LLM. A pre-dispatch check in the agent loop is the cleanest intercept point without touching the gateway layer.

**Alternatives considered**:
- *Route via Ollama with tool calls*: Non-deterministic, adds latency, and would require implementing a tool-call system not yet present. Rejected.
- *Gateway-level routing*: Couples transport-layer concerns to skill management. Violates Article VI separation. Rejected.

---

## Decision 7: Article III Deviation — Flat vs Directory Skill Structure

**Current constitution (Article III)**: Workspace skill files listed as `skills/<name>.md` (flat single files).

**This feature**: `workspace/skills/<SKILL_NAME>/SKILL.md` (one subdirectory per skill, per the Agent Skills open standard).

**Justification**: The Agent Skills open standard explicitly requires a directory structure to support bundled assets (`scripts/`, `references/`, `assets/`). A flat `.md` file cannot accommodate these. The directory structure is strictly a superset of the flat-file capability. There are no existing skill files to migrate (this is the first feature to introduce skills).

**Required follow-up**: The `skills/<name>.md` row in the Article III file table must be amended to `skills/<SKILL_NAME>/SKILL.md` as part of this feature's delivery. This is documented in `plan.md` Complexity Tracking.

---

## Decision 8: Embedding Computation Timing

**Decision**: Compute and cache description embeddings for all skills at registry load time (startup and every reload). Store cached `[]float32` alongside metadata in the in-memory registry entry.

**Rationale**: Embedding computation involves a network call to Ollama. Computing at load time means per-request matching is a pure in-memory cosine similarity — O(n) float32 dot products, no I/O. The registry is only reloaded on explicit owner command, so stale embeddings are never a concern.

**Alternatives considered**:
- *Compute embedding per request*: Adds Ollama round-trip latency to every user message even when no skill matches. Rejected.
- *Persist embeddings to disk*: Adds cache invalidation complexity. Registry is small (home butler context), in-memory is sufficient. Rejected.
