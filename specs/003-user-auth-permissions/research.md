# Research: User Auth, Authorisation and Permissions Controls

**Feature**: 003-user-auth-permissions  
**Date**: 2026-04-15

---

## Decision 1: How to determine owner identity inside the Resolver

**Decision**: Pass `isOwner bool` as a second argument to `Resolver.Resolve()`. The call site in `gateway/router.go` determines owner status by comparing `msg.SenderID == cfg.Telegram.OwnerID`, where `OwnerID` is a dedicated field in `TelegramConfig` loaded from `config/channels.yml`. The `Allowlist.Owner()` method (which used `label: "owner"`) is removed.

**Rationale**: The `internal/users` package must not import `internal/gateway` (constitutional dependency direction: `gateway → users`, not the reverse). Passing a bool keeps the resolver stateless about the allowlist and testable in isolation. A dedicated `owner_id` config field (clarified 2026-04-15) is the canonical source of truth — it is separate from allowlist membership and cannot be accidentally changed by editing the allowlist.

**Config change**: `TelegramConfig` gains `OwnerID string \`yaml:"owner_id"\``. `ValidateChannelsConfig` will reject an empty `owner_id`. The `channels.yml` example is updated with the `owner_id` field.

**Alternatives considered**:
- Inject allowlist into `NewResolver` → rejected; circular import, users importing gateway.
- Add ownerSenderID string field to `Resolver` → workable, but couples resolver construction to channel config, making unit tests more verbose. Passing at call site is simpler.
- Keep `label: "owner"` on allowlist entry → rejected per clarification 2026-04-15; a dedicated field is safer and cannot be accidentally cleared when the allowlist is edited.

---

## Decision 2: How to parse `USER_<id>.md` profile files

**Decision**: Use a lightweight custom parser that reads the file line-by-line and extracts values from two recognised sections (`## Identity` and `## Permissions`). No third-party parsing library is introduced.

**Rationale**: The profile format is a fixed, operator-controlled markdown schema with a small, well-defined field set. A bespoke parser adds no dependencies, compiles to the binary, and is trivially testable. The format uses `- **Field**: value` for scalar fields and `- permission_name` for list items — both patterns are parseable with simple string operations.

**Alternatives considered**:
- YAML frontmatter (e.g. `---\nrole: owner\n---`) → cleaner for machines, but breaks the "readable by a non-developer operator" principle; also would require a new parser or `go.yaml.in/yaml/v4` call on the frontmatter slice.
- Inject the full `RawMarkdown` and let the agent parse it → not machine-enforceable; permissions must be enforced by the engine, not the agent.
- Structured JSON alongside the markdown → two files per user, fragile; markdown is the source of truth per Article III.

**Parsed fields and their markdown representations**:

| UserProfile field | Markdown source                                             |
|-------------------|-------------------------------------------------------------|
| `DisplayName`     | `- **Display Name**: Alice` in `## Identity`               |
| `Role`            | `- **Role**: owner` or `- **Role**: invited` in `## Identity` |
| `Permissions`     | Unformatted list items (`- perm_name`) in `## Permissions` |
| `RawMarkdown`     | Full file content verbatim                                  |

---

## Decision 3: Standoff mechanism for unauthorised senders (FR-012 / FR-013 / FR-014)

**Decision**: Add `LastAlertedAt *time.Time` to `PendingRequest`. The router checks `time.Since(*LastAlertedAt) > standoffDuration` before sending the owner alert. On expiry the timestamp is reset and the owner is alerted once more.

**Rationale**: `PendingStore` already tracks per-sender state in-memory. Extending `PendingRequest` with a timestamp field is the minimal change that supports configurable, resettable standoff windows without introducing a new type.

**Current behaviour change**: The existing implementation sends `holdingReply` to unauthorised senders on every message. The spec (FR-010) requires **silent rejection** — no reply to the sender. The `holdingReply` call will be removed. Only the owner alert is sent (once per standoff window).

**Standoff duration configuration**: Added to `config/runtime.yml` as `standoff_duration` (string, e.g. `"30m"`). The `RuntimeConfig` struct gains a `StandoffDuration string` field, parsed with `time.ParseDuration` at startup.

**Alternatives considered**:
- New `StandoffStore` type → unnecessary; `PendingStore` already handles the keying and concurrency.
- Redis TTL-based expiry → constitutional violation (Article IV prohibits adding Redis speculatively).
- Fixed standoff of 1 hour → does not satisfy FR-013 (must be configurable).

---

## Decision 4: Deduplication for allowed-sender missing-profile alerts (FR-016)

**Decision**: Add a new `MissingProfileStore` (mutex-protected `map[string]struct{}`) in `gateway/router.go`. When an allowed sender's profile is missing, the router checks the store before alerting. If the sender's profile is found on a later request, the router removes them from the store to allow a future alert if the file is later deleted again.

**Rationale**: This is simpler than extending `PendingStore` (which mixes semantics: unauthorised pending vs. authorised-but-misconfigured). A dedicated, minimal struct keeps the two concerns separate. No persistence is needed — the store resets on restart, which is acceptable per spec Assumptions.

**Alternatives considered**:
- Extend `PendingStore` → mixes two unrelated concerns; makes `PendingStore` logic harder to reason about.
- Persist alert state to disk → over-engineered; spec explicitly accepts in-memory-only store.

---

## Decision 5: Owner default permissions when profile file is missing (FR-006)

**Decision**: When the owner's profile file is missing, the resolver returns a `UserProfile` with `Role: UserRoleOwner` and `Permissions: []string{"*"}` (wildcard — all permissions granted). A structured warning is logged.

**Rationale**: Locking the owner out entirely (empty permissions) if their profile is missing would be operationally dangerous — the owner couldn't interact with Haebee at all. The wildcard is the safest non-blocking default. It matches the principle that the owner has unrestricted access.

**Alternatives considered**:
- Return a hardcoded list of named permissions → requires the code to know which permissions exist, which is fragile as skills grow.
- Return empty permissions → owner locked out, unacceptable.
- Return invited role → misclassifies the owner, violating SC-001.
