# Data Model: User Auth, Authorisation and Permissions Controls

**Feature**: 003-user-auth-permissions  
**Date**: 2026-04-15

---

## Entities

### UserProfile (`internal/users`)

Represents a fully resolved user identity, role, and permission set.

| Field         | Type       | Source                                           | Notes                                                  |
|---------------|------------|--------------------------------------------------|--------------------------------------------------------|
| `SenderID`    | `string`   | Passed in by caller (from inbound message)       | Channel-native ID; used as part of filename key                |
| `Platform`    | `string`   | Passed in by caller (from inbound message)       | Messaging platform: telegram, whatsapp, messenger, etc |
| `DisplayName` | `string`   | Parsed from `## Identity` → `**Display Name**`  | Empty string if missing from file or file absent       |
| `Role`        | `UserRole` | Parsed from `## Identity` → `**Role**`; or override | `owner` if `isOwner=true`; `invited` otherwise    |
| `Permissions` | `[]string` | Parsed from `## Permissions` list items          | `["*"]` for owner with missing profile; `nil` if absent or file missing |
| `RawMarkdown` | `string`   | Full file content verbatim                       | Injected into agent context; empty if file absent      |

**UserRole values**: `"owner"` | `"invited"`

**State transitions**:

```
Inbound message from sender
        │
        ├─ isOwner=true + profile file exists  → Role=owner,   Permissions from file
        ├─ isOwner=true + profile file missing → Role=owner,   Permissions=["*"], log WARN
        ├─ isOwner=false + profile file exists → Role=invited, Permissions from file
        └─ isOwner=false + profile file missing→ Role=invited, Permissions=nil, log WARN, alert owner (once)
```

---

### PendingRequest (`internal/gateway`) — extended

Tracks unauthorised senders that have contacted the system.

| Field           | Type          | Change in this feature          | Notes                                           |
|-----------------|---------------|---------------------------------|-------------------------------------------------|
| `SenderID`      | `string`      | Unchanged                       | Channel-native ID                               |
| `Platform`      | `string`      | **NEW  **                       | String representing messaging platform that inbound message originates from |
| `ChannelType`   | `string`      | Unchanged                       |                                                 |
| `SenderName`    | `string`      | Unchanged                       | Display name from channel, untrusted            |
| `FirstSeenAt`   | `time.Time`   | Unchanged                       |                                                 |
| `MessageCount`  | `int`         | Unchanged                       | Incremented on each message                     |
| `State`         | `PendingState`| Unchanged                       | `pending` \| `approved` \| `rejected`           |
| `LastAlertedAt` | `*time.Time`  | **NEW**                         | Nil until first alert; reset on standoff expiry |

**Standoff logic**:
- On each message from an unauthorised sender:
  - Upsert the `PendingRequest`
  - If `LastAlertedAt == nil` OR `time.Since(*LastAlertedAt) > standoffDuration` → alert owner and set `LastAlertedAt = now`
  - Otherwise → silent drop (no alert, no reply to sender)
- **Removed**: `holdingReply` sent to unauthorised senders (now silently dropped per FR-010)

---

### MissingProfileStore (`internal/gateway`) — new

Tracks allowed senders whose profile file is missing, to deduplicate owner alerts (FR-016).

| Field    | Type                    | Notes                                      |
|----------|-------------------------|--------------------------------------------|
| `mu`     | `sync.RWMutex`          | Guards concurrent read/write               |
| `alerted`| `map[string]struct{}`   | Key: `"<channelType>:<senderID>"`          |

**Operations**:
- `HasAlerted(channelType, senderID string) bool` — returns true if owner has been alerted
- `MarkAlerted(channelType, senderID string)` — records that owner was alerted
- `Clear(channelType, senderID string)` — removes entry (called when profile is found on subsequent request)

---

### RuntimeConfig (`internal/config`) — extended

| Field              | YAML key             | Type     | Change            | Notes                                    |
|--------------------|----------------------|----------|-------------------|------------------------------------------|
| `GatewayPort`      | `gateway_port`       | `int`    | Unchanged         |                                          |
| `LogLevel`         | `log_level`          | `string` | Unchanged         |                                          |
| `ConfigReloadInterval` | `config_reload_interval` | `int` | Unchanged    |                                          |
| `StandoffDuration` | `standoff_duration`  | `string` | **NEW**           | Go duration string, e.g. `"30m"`. Parsed with `time.ParseDuration`. Default: `"1h"` if absent or empty. |

---

### Resolver (`internal/users`) — interface change

**Current signature**: `func (r *Resolver) Resolve(senderID string) UserProfile`

**New signature**: `func (r *Resolver) Resolve(senderID, channelType string, isOwner bool) UserProfile`

The `isOwner` flag is set by the router before calling Resolve by comparing `msg.SenderID == cfg.Telegram.OwnerID`. The `Allowlist.Owner()` method is removed; owner detection is config-driven, not allowlist-driven.

---

## Profile File Parsing Rules

File path: `<workspaceDir>/USER_<platform>_<senderID>.md`

**Section detection**: Parser scans lines for headings of the form `## <SectionName>` to determine the active section.

**Identity section** (`## Identity`):
- Lines matching `- **Display Name**: <value>` → `DisplayName = strings.TrimSpace(value)`
- Lines matching `- **Role**: <value>` → `Role = UserRole(strings.TrimSpace(value))`
  - Valid values: `owner`, `invited`. Any other value → treated as `invited` and logged as WARN.
  - If `isOwner=true`, the parsed role is overridden to `UserRoleOwner` regardless.

**Permissions section** (`## Permissions`):
- Lines matching `- <value>` (where value does not start with `**`) → appended to `Permissions`
- Comment lines (HTML comments `<!-- ... -->`) are skipped.

**Notes section** (`## Notes`) and any other sections: skipped (content included in `RawMarkdown` only).

**Empty file**: `DisplayName=""`, `Role=UserRoleInvited` (or `owner` if `isOwner=true`), `Permissions=nil`, `RawMarkdown=""`.
