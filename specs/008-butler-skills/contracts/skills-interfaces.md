# Internal Contracts: Skills Package

**Feature**: 008-butler-skills  
**Date**: 2026-04-30

This document defines the Go interface contracts for `internal/skills`. These interfaces are the boundary between the skills subsystem and its callers (primarily `internal/agent`). Callers depend only on these interfaces, never on concrete implementations, enabling unit-testable agent loop code.

---

## SkillLoader

Manages the lifecycle of the skill registry — initial load at startup and explicit reloads.

```go
// SkillLoader manages loading and reloading the in-memory skill registry
// from the workspace/skills/ directory.
type SkillLoader interface {
    // Load performs an initial scan of the workspace skills directory,
    // validates all SKILL.md files, computes embeddings, and populates the registry.
    // Replaces any previously loaded registry atomically.
    // Returns an error only on unrecoverable failures (e.g., Ollama unreachable).
    // Individual invalid skill folders are skipped with a warning; they do not
    // cause Load to return an error.
    Load(ctx context.Context) error

    // Reload rescans the workspace skills directory and replaces the in-memory
    // registry atomically. Semantics are identical to Load.
    // Called only when the owner issues the reload command.
    Reload(ctx context.Context) error
}
```

**Guarantees**:
- `Load` and `Reload` are safe to call from any goroutine.
- Between the time `Reload` is called and the time it returns, concurrent `Match` and `List` calls continue to see the old registry.
- After `Reload` returns, all subsequent calls see the new registry.

---

## SkillMatcher

Performs semantic search against the in-memory registry and returns a confidence-tiered result.

```go
// ConfidenceTier classifies the quality of a skill match.
type ConfidenceTier string

const (
    ConfidenceHigh       ConfidenceTier = "high"
    ConfidenceBorderline ConfidenceTier = "borderline"
    ConfidenceNone       ConfidenceTier = "none"
)

// MatchResult holds the outcome of a skill match attempt.
type MatchResult struct {
    // SkillName is the name of the best-matching skill.
    // Empty when Tier is ConfidenceNone.
    SkillName string

    // Tier classifies the match quality.
    Tier ConfidenceTier

    // Score is the raw cosine similarity score (0.0–1.0).
    Score float32
}

// SkillMatcher performs semantic search against loaded skill descriptions.
type SkillMatcher interface {
    // Match computes the best skill match for the given user request text.
    // Returns MatchResult with Tier=ConfidenceNone if no skill meets the
    // borderline threshold.
    // Match is safe for concurrent use.
    Match(ctx context.Context, request string) (MatchResult, error)
}
```

---

## SkillBodyLoader

Reads the full SKILL.md body content from disk on demand (progressive disclosure Stage 2).

```go
// SkillBodyLoader reads the full skill body from disk on demand.
type SkillBodyLoader interface {
    // LoadBody returns the Markdown body (content after the frontmatter block)
    // of the named skill's SKILL.md file.
    // Returns an error if the skill is not in the registry or the file cannot be read.
    LoadBody(skillName string) (string, error)
}
```

**Usage**: Called by the agent loop only after `SkillMatcher.Match` returns a confirmed result (high confidence or borderline-confirmed). The body is injected into the system prompt for that single request.

---

## SkillLister

Returns the subset of loaded skills visible to a given user role (FR-015).

```go
// SkillSummary is a user-visible description of a loaded skill.
type SkillSummary struct {
    Name        string
    Description string
}

// SkillLister returns the skills a user is permitted to see and invoke.
type SkillLister interface {
    // List returns all loaded skills that the given role is permitted to invoke.
    // Skills with no allowed-roles restriction are included for all roles.
    // Skills with a role restriction are included only when role matches.
    // List is safe for concurrent use.
    List(role string) []SkillSummary
}
```

---

## SkillAccessChecker

Enforces per-skill role-based invocation control (FR-012, FR-013, FR-014).

```go
// SkillAccessChecker checks whether a user role may invoke a named skill.
type SkillAccessChecker interface {
    // CanInvoke returns true if userRole is permitted to invoke skillName.
    // Returns true when the skill has no allowed-roles restriction.
    // Returns false when skillName is not in the registry (treat as restricted).
    CanInvoke(skillName string, userRole string) bool
}
```

---

## SkillActivationLogger

Appends entries to the persistent activation log (FR-016).

```go
// ActivationEntry represents one confirmed skill activation event.
type ActivationEntry struct {
    Timestamp      time.Time
    SkillName      string
    ConfidenceTier string // "high" or "borderline-confirmed"
    UserRole       string
    SessionID      string
}

// SkillActivationLogger writes activation events to the persistent log.
type SkillActivationLogger interface {
    // Append writes one activation entry to the log.
    // Safe for concurrent use (serialised internally).
    Append(entry ActivationEntry) error
}
```

---

## SkillActivationReader

Reads and filters the activation log for owner usage queries (FR-017).

```go
// SkillActivationReader queries the persistent activation log.
type SkillActivationReader interface {
    // Query returns all activation entries within [from, to] (inclusive).
    // If skillName is non-empty, only entries for that skill are returned.
    // Entries are returned in ascending timestamp order.
    Query(from, to time.Time, skillName string) ([]ActivationEntry, error)
}
```

---

## PendingSkillStore

Manages ephemeral borderline-confirmation state per session (research Decision 5).

```go
// PendingSkillStore holds borderline-match state awaiting user confirmation.
type PendingSkillStore interface {
    // Set records a pending skill match for the given session.
    Set(sessionID string, match PendingMatch)

    // Get returns the pending match for the session, if any.
    Get(sessionID string) (PendingMatch, bool)

    // Clear removes any pending match for the session.
    Clear(sessionID string)
}

// PendingMatch is the borderline candidate awaiting confirmation.
type PendingMatch struct {
    SkillName string
    Score     float32
}
```

---

## SKILL.md Frontmatter Schema

The YAML frontmatter block (between `---` delimiters) in every `SKILL.md` file:

```yaml
# Required fields
name: string          # 1-64 chars; [a-z0-9-] only; must match folder name
description: string   # 1-1024 chars; used for semantic matching

# Optional fields
license: string                         # e.g. "MIT", "Apache-2.0"
compatibility: string                   # ≤500 chars; environment notes
allowed-tools: string                   # space-separated; experimental
metadata:
  allowed-roles: string                 # comma-separated role names; absent = open to all
  # any other key-value pairs are preserved and ignored by the butler
```

**Parsing contract**:
- The parser MUST treat a missing `metadata.allowed-roles` as an empty list (open to all).
- The parser MUST split `metadata.allowed-roles` on commas and trim whitespace from each token.
- The parser MUST reject the skill (log warning, exclude from registry) if `name` or `description` is absent or empty after trimming.
- The parser MUST reject the skill if the `name` value does not exactly match the containing folder name.
