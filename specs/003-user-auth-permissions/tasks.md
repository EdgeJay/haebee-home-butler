---
description: "Task list for 003-user-auth-permissions"
---

# Tasks: Improve User Authentication, Authorisation and Permissions Controls

**Input**: Design documents from `/specs/003-user-auth-permissions/`  
**Prerequisites**: plan.md ✅ | spec.md ✅ | research.md ✅ | data-model.md ✅ | contracts/ ✅

## Format: `[ID] [P?] [Story?] Description`

- **[P]**: Can run in parallel (different files, no dependencies)
- **[Story]**: US1–US4 maps to user stories in spec.md

---

## Phase 1: Foundational (Blocking Prerequisites)

**Purpose**: Config type changes that all user story phases depend on. No story
implementation can begin until these compile cleanly.

**⚠️ CRITICAL**: No user story work can begin until this phase is complete.

- [x] T001 Add `OwnerID string \`yaml:"owner_id"\`` to `TelegramConfig` and `StandoffDuration string \`yaml:"standoff_duration"\`` to `RuntimeConfig` in `internal/config/loader.go`
- [x] T002 [P] Update `ValidateChannelsConfig` to return an error when `owner_id` is empty, and update `ValidateRuntimeConfig` to call `time.ParseDuration(cfg.StandoffDuration)` and return an error on failure (treat empty string as valid — default to `"1h"` at startup) in `internal/config/validator.go`
- [x] T003 [P] Add `owner_id: "111222333"` (replace 111222333 with actual Telegram profile ID) field under the `telegram:` section in `config/channels.yml` and add `standoff_duration: "1h"` field in `config/runtime.yml`
- [x] T004 [P] Remove the `Owner() (AllowlistEntry, bool)` method from `internal/gateway/allowlist.go` and delete all corresponding test cases in `internal/gateway/allowlist_test.go`

**Checkpoint**: `go build ./...` passes. Config loader and allowlist compile with the new fields and without `Owner()`.

---

## Phase 2: User Story 1 — Owner Is Correctly Identified and Granted Permissions (Priority: P1) 🎯 MVP

**Goal**: When a message arrives from the configured owner's sender ID, the system resolves `UserRoleOwner` with permissions from their profile file — or full wildcard access if the file is missing.

**Independent Test**: Set `owner_id` in `config/channels.yml` to the test sender's ID. Send a message from that sender. Observe via structured logs that `role=owner` is resolved and the profile file's permissions are applied. Confirm that an owner without a profile file gets `permissions=["*"]` and a WARN log.

- [x] T005 [US1] Refactor `internal/users/resolver.go`: add `Platform string` to `UserProfile`; change `Resolve` signature to `Resolve(senderID, channelType string, isOwner bool) UserProfile`; build filename as `filepath.Join(r.workspaceDir, "USER_"+channelType+"_"+senderID+".md")`; implement line-by-line section parser for `## Identity` (extracts `DisplayName`, `Role`) and `## Permissions` (extracts plain bullet items, skips `- **` bold lines and HTML comments); implement owner path: `isOwner=true` + file exists → parse and override role to `UserRoleOwner`; `isOwner=true` + file missing → `Role=UserRoleOwner`, `Permissions=[]string{"*"}`, log structured WARN with missing path
- [x] T006 [US1] Update `internal/gateway/router.go`: add `ownerID string`, `standoffDuration time.Duration`, and `missingProfiles *MissingProfileStore` fields to `Router` struct; update `NewRouter` constructor to accept these; replace the `r.allowlist.Owner()` owner-detection call with `isOwner := msg.SenderID == r.ownerID`; update `r.resolver.Resolve` call to pass `msg.SenderID, msg.ChannelType, isOwner`; use `r.ownerID` directly when sending owner alert messages (replacing the old `owner.SenderID` variable)
- [x] T007 [P] [US1] Update `internal/users/resolver_test.go`: rename all `writeProfileFile` helper calls to write `USER_telegram_<senderID>.md` (add `channelType` param); update all existing `r.Resolve("alice123")` calls to `r.Resolve("alice123", "telegram", false)`; confirm all existing tests still pass
- [x] T008 [P] [US1] Add new unit tests to `internal/users/resolver_test.go` for the owner path: `isOwner=true` with profile file containing explicit permissions returns `UserRoleOwner` with those permissions; `isOwner=true` with missing profile file returns `UserRoleOwner`, `Permissions=["*"]`, and logs a WARN; `isOwner=true` with profile file declaring `Role: invited` still returns `UserRoleOwner` (config overrides file)

**Checkpoint**: `go test ./internal/users/... ./internal/gateway/...` passes. Sending from the owner's ID resolves correctly in unit tests.

---

## Phase 3: User Story 2 — Allowed Sender Resolved with Profile Permissions (Priority: P2)

**Goal**: When an allowlisted non-owner sender messages, the system reads their `USER_telegram_<id>.md` profile and applies those permissions. If the profile is absent, they get conversational-only access and the owner receives a one-time alert.

**Independent Test**: Add a non-owner sender to `channels.yml` allowlist with a profile file granting `view_status`. Send a message. Verify via logs that `role=invited` and `permissions=["view_status"]` are resolved. Then rename/delete the profile file and send again — verify `permissions=nil` and exactly one owner alert is sent regardless of how many subsequent messages arrive.

- [x] T009 [US2] Complete the non-owner path in `internal/users/resolver.go` `Resolve`: `isOwner=false` + file exists → parse `DisplayName`, `Role` (enforce max `UserRoleInvited` — a profile declaring `role: owner` is treated as `invited` per FR-004a), and `Permissions` from file; `isOwner=false` + file missing → `UserRoleInvited`, `Permissions=nil`, log structured WARN with `sender_id` and missing path
- [x] T010 [US2] Create `internal/gateway/missingprofile.go` implementing `MissingProfileStore` with a `sync.RWMutex`-protected `map[string]struct{}` (key: `"<channelType>:<senderID>"`); implement `HasAlerted(channelType config.ChannelType, senderID string) bool`, `MarkAlerted(channelType config.ChannelType, senderID string)`, and `Clear(channelType config.ChannelType, senderID string)` methods
- [x] T011 [US2] Wire `MissingProfileStore` into the allowed-sender path in `internal/gateway/router.go`: after `r.resolver.Resolve` returns a profile with `Permissions == nil` and `!isOwner`, check `r.missingProfiles.HasAlerted`; if not alerted, send owner a message identifying the sender and missing file path, then call `r.missingProfiles.MarkAlerted`; if the profile IS found (`len(profile.Permissions) > 0` or file previously missing), call `r.missingProfiles.Clear` to allow future alerts if the file is later deleted
- [x] T012 [P] [US2] Add unit tests to `internal/users/resolver_test.go` for non-owner allowed paths: file with `role: owner` declared → returned as `UserRoleInvited`; file with explicit permissions → permissions parsed correctly; file missing → `nil` permissions and WARN logged
- [x] T013 [P] [US2] Create `internal/gateway/missingprofile_test.go`: test `HasAlerted` returns false on fresh store; `MarkAlerted` + `HasAlerted` returns true; `Clear` resets to false; concurrent `MarkAlerted` and `HasAlerted` calls are race-free (run with `-race`)

**Checkpoint**: `go test -race ./internal/users/... ./internal/gateway/...` passes. Non-owner allowed senders resolve with their profile permissions; missing-profile owner alert fires exactly once.

---

## Phase 4: User Story 3 — Unauthorised Sender Is Rejected and Owner Is Alerted (Priority: P3)

**Goal**: Messages from senders not on the allowlist are silently dropped. The owner receives one alert per standoff window. No reply is ever sent to the unauthorised sender.

**Independent Test**: Send a message from a sender ID not in the allowlist. Verify: no message is sent back to the sender; exactly one alert is sent to the owner's ID. Send 5 more messages within the standoff window — verify no further owner alerts. Wait for the standoff to expire (or reduce `standoff_duration` in config to `"1s"` for testing), send one more message, and verify the owner is alerted again.

- [x] T014 [US3] Add `Platform config.ChannelType` and `LastAlertedAt *time.Time` fields to `PendingRequest` in `internal/gateway/pending.go`; update `Upsert` to accept and store `platform config.ChannelType` alongside existing parameters; ensure `LastAlertedAt` starts as `nil`
- [x] T015 [US3] Rework the unauthorised-sender branch in `internal/gateway/router.go`: remove the `holdingReply` response to the sender entirely; call `r.pendingStore.Upsert(msg.ChannelType, msg.SenderID, msg.SenderName, msg.ChannelType)` (platform = channelType); evaluate standoff: if `entry.LastAlertedAt == nil` OR `time.Since(*entry.LastAlertedAt) > r.standoffDuration` → send alert to `r.ownerID` identifying sender ID and time of attempt, set `entry.LastAlertedAt = &now`; otherwise → structured WARN log only, no alert, no reply; log all rejection events with `sender_id`, `timestamp`, `component` fields per FR-015
- [ ] T016 [P] [US3] Update `internal/gateway/pending_test.go` to compile with the new `Platform` field and updated `Upsert` signature; add test for `LastAlertedAt` starting nil
- [ ] T017 [P] [US3] Add tests for the standoff logic to `internal/gateway/router_test.go` (or a new `internal/gateway/standoff_test.go`): first unauthorised message triggers owner alert; second message within standoff window does NOT trigger alert; simulate standoff expiry by manipulating `LastAlertedAt` and confirm alert fires again

**Checkpoint**: `go test -race ./internal/gateway/...` passes. Unauthorised senders receive no response; owner alerts fire at the correct rate per the standoff window.

---

## Phase 5: User Story 4 — USER_template.md Complete Example (Priority: P4)

**Goal**: Operators can create a working `USER_telegram_<id>.md` profile file by following `USER_template.md` alone, without reading source code.

**Independent Test**: Copy `USER_template.md` to a temp file, fill in the example values as shown, pass it to the resolver in a unit test, and confirm all `UserProfile` fields (`SenderID`, `DisplayName`, `Role`, `Permissions`, `RawMarkdown`) are populated correctly.

- [ ] T018 [US4] Rewrite `workspace/users/USER_template.md`: add a comment block at the top explaining the channel-prefix naming convention (`USER_telegram_<sender_id>.md` for Telegram); include a `## Platform` section with an example value (`Telegram`); add the `## Identity` section with filled-in `Display Name` and `Role` examples covering both `owner` and `invited`; add the `## Permissions` section with at least four example permissions (`manage_users`, `run_automations`, `view_status`, `send_commands`) and a comment explaining how to add/remove entries; add the `## Notes` section with example free-text context; ensure the template satisfies FR-001, FR-002, and FR-003

**Checkpoint**: A fresh profile file created from the template parses without errors in the resolver unit tests.

---

## Phase 6: Polish & Cross-Cutting Concerns

- [ ] T019 [P] Run `go test -race ./...` from the repo root and fix any remaining compilation errors, test failures, or data-race warnings introduced by this feature
- [ ] T020 [P] Audit all new structured log calls added in this feature (`internal/users/resolver.go`, `internal/gateway/router.go`, `internal/gateway/missingprofile.go`, `internal/gateway/pending.go`) and confirm each log line includes `slog.String("component", ...)`, `slog.String("sender_id", ...)`, and `slog.String("session_id", ...)` where applicable, per Article VIII

---

## Dependencies & Execution Order

### Phase Dependencies

- **Foundational (Phase 1)**: No dependencies — start immediately
- **US1 (Phase 2)**: Depends on Phase 1 completion (needs `OwnerID` in config, `Owner()` removed)
- **US2 (Phase 3)**: Depends on US1 completion (uses updated `Resolve` signature from T005)
- **US3 (Phase 4)**: Depends on Phase 1 completion (needs `StandoffDuration` in config); can start in parallel with US1 after Phase 1
- **US4 (Phase 5)**: Independent of all other stories — can start any time after Phase 1
- **Polish (Phase 6)**: Depends on all user stories being complete

### Within Each Phase

| Task | Depends on |
|------|-----------|
| T002, T003, T004 | T001 |
| T005 | T001, T004 (Owner() removed) |
| T006 | T005 (new Resolve signature) |
| T007, T008 | T005 |
| T009 | T005 (same function, completes the non-owner branch) |
| T010 | T001 |
| T011 | T009, T010 |
| T012 | T009 |
| T013 | T010 |
| T014 | T001 |
| T015 | T006, T014 |
| T016 | T014 |
| T017 | T015 |
| T019, T020 | T018, T017, T013 (all stories complete) |

### Parallel Opportunities

```bash
# Phase 1 — after T001:
T002 & T003 & T004   # validator + config YAMLs + remove Owner()

# Phase 2 (US1) — after T005:
T007 & T008          # update existing tests + add owner tests

# Phase 3 (US2) — after T010:
T012 & T013          # resolver non-owner tests + MissingProfileStore tests

# Phase 4 (US3) — after T014:
T016 & T017          # pending tests + router standoff tests (T017 after T015)

# Phase 5 (US4) — independent:
T018                 # can start after Phase 1

# Phase 6:
T019 & T020          # full test run + log audit
```

---

## Implementation Strategy

### MVP (User Story 1 only)

1. Complete Phase 1 (T001–T004)
2. Complete Phase 2 / US1 (T005–T008)
3. **STOP AND VALIDATE**: `go test ./internal/users/... ./internal/gateway/...` passes; owner resolution confirmed via unit tests
4. Demo: owner sender ID resolves to `UserRoleOwner` with correct permissions

### Incremental Delivery

1. Phase 1 complete → all stories can begin
2. US1 → owner resolution correct → MVP
3. US2 → allowed users get profile permissions + missing-profile alerting
4. US3 → unauthorized senders silently blocked with standoff
5. US4 → operators can self-serve profile creation from template

### Parallel Team Strategy

After Phase 1:
- Developer A: US1 (T005→T006→T007/T008)
- Developer B: US3 (T014→T015→T016/T017) ← independent of US1 resolver changes
- Developer C: US4 (T018) ← fully independent
