# Data Model: Haebee Gateway

**Phase**: 1 — Design & Contracts
**Date**: 2026-04-05 (revised 2026-04-05 — webhook replaces long-poll)
**Branch**: `001-gateway`

---

## Entities

### InboundMessage

Represents a raw message as received from a channel adapter before any authentication has occurred.

| Field | Type | Description |
|-------|------|-------------|
| `ID` | string | Channel-native message identifier (e.g., Telegram `update_id`). Used for deduplication. |
| `ChannelType` | string | Channel origin identifier (e.g., `"telegram"`). |
| `SenderID` | string | Stable, channel-native identifier for the sender (e.g., Telegram numeric user ID as string). |
| `SenderName` | string | Display name as reported by the channel. Not trusted for auth. |
| `Text` | string | Message body text. Empty for unsupported message types. |
| `MessageType` | MessageType | Enum: `text`, `unsupported`. |
| `ReceivedAt` | time.Time | Wall-clock time of receipt at the gateway. |
| `RawPayload` | []byte | Full channel payload for logging and debugging. Never forwarded to agent loop. |

**Validation rules**:
- `SenderID` must be non-empty; reject at adapter boundary otherwise.
- `MessageType` is set by the adapter; unknown types map to `unsupported`.

---

### AuthenticatedMessage

An `InboundMessage` whose sender has been verified against the allowlist. Carries enriched context for the agent loop.

| Field | Type | Description |
|-------|------|-------------|
| `InboundMessage` | InboundMessage | Embedded raw message (by value). |
| `SessionID` | string | Unique session identifier assigned by the router. Format: `<channelType>-<senderID>-<epoch>`. |
| `UserProfile` | UserProfile | Resolved user profile for the sender. |
| `AuthenticatedAt` | time.Time | Wall-clock time auth check passed. |

**State transitions**:
```
InboundMessage → [allowlist check] → AuthenticatedMessage  (if sender in allowlist)
InboundMessage → [allowlist check] → PendingRequest        (if sender not in allowlist)
```

---

### PendingRequest

Tracks an unauthenticated sender who has been placed in the onboarding hold state.

| Field | Type | Description |
|-------|------|-------------|
| `SenderID` | string | Channel-native sender ID. |
| `ChannelType` | string | Channel of origin. |
| `SenderName` | string | Display name as reported by channel. |
| `FirstSeenAt` | time.Time | Timestamp of first contact attempt. |
| `MessageCount` | int | Total messages received from this sender while pending. |
| `State` | PendingState | Enum: `pending`, `approved`, `rejected`. |

**Rules**:
- A pending sender's messages are never forwarded to the agent loop.
- `MessageCount` is incremented on every subsequent message; no messages are queued.
- When `State` transitions to `approved`, future `InboundMessage` from this sender goes through normal auth (requires allowlist to be updated and hot-reloaded).

---

### Session

A stateful association between a sender and an ongoing agent loop interaction.

| Field | Type | Description |
|-------|------|-------------|
| `ID` | string | Unique session ID (`<channelType>-<senderID>-<epoch>`). |
| `ChannelType` | string | Channel of origin. |
| `SenderID` | string | Authenticated sender ID. |
| `CreatedAt` | time.Time | Session creation time. |
| `LastActivityAt` | time.Time | Updated on each authenticated message. |

**Storage**: In-memory map keyed by `(ChannelType, SenderID)` → `Session`. Protected by `sync.RWMutex`.

**Lifecycle**:
- Created on first authenticated message from a sender (if no existing session).
- Reused on subsequent messages from the same sender.
- No expiry in this feature (deferred to a future session management feature).

---

### UserProfile

Resolved from the workspace `users/USER_<id>.md` file. Represents the identity and permission set of an authenticated user.

| Field | Type | Description |
|-------|------|-------------|
| `SenderID` | string | Channel-native sender ID (must match filename). |
| `DisplayName` | string | Human name for the user. |
| `Role` | UserRole | Enum: `owner`, `invited`. |
| `Permissions` | []string | Explicit permission list declared in the profile file. |
| `RawMarkdown` | string | Full file contents, injected into agent context. |

**Rules**:
- If no `USER_<id>.md` file exists for an allowlisted sender, the gateway logs a warning and uses a default `invited` profile with no permissions.
- The `owner` role is the only role that may approve pending senders (enforced at the agent loop layer, not the gateway layer).

---

### AllowlistEntry

A single entry in the channel allowlist, loaded from `config/channels.yml`.

| Field | Type | Description |
|-------|------|-------------|
| `SenderID` | string | Exact sender ID to permit. |
| `ChannelType` | string | Channel this entry applies to. |
| `Label` | string | Human-readable label (e.g., username). For logging only; not trusted for auth. |

---

### Response

The value returned by the agent loop to the gateway after processing an `AuthenticatedMessage`.

| Field | Type | Description |
|-------|------|-------------|
| `Text` | string | Message text to send back to the user. |
| `SessionID` | string | Echo of the originating session ID for correlation. |

---

## Enumerations

```
MessageType:    text | unsupported
PendingState:   pending | approved | rejected
UserRole:       owner | invited
```

---

## Config Structures

### WebhookRequest

An inbound HTTP POST from Telegram to `/webhook/telegram`. Parsed by the webhook
handler before being converted into an `InboundMessage`.

| Field | Type | Description |
|-------|------|-------------|
| `UpdateID` | int64 | Telegram's globally unique update identifier. Used to detect duplicate deliveries. |
| `SecretToken` | string | Value of the `X-Telegram-Bot-Api-Secret-Token` header. Must match `${TELEGRAM_WEBHOOK_SECRET}` or the request is rejected with HTTP 401. |
| `RawBody` | []byte | Full JSON body as received. Preserved for logging before parsing. |
| `ParsedUpdate` | TelegramUpdate | Typed representation of the Telegram Update object (message, sender, text). |

**Validation rules**:
- Reject immediately (HTTP 401, log warning) if `SecretToken` is absent or does not
  match the configured value.
- Respond HTTP 200 before dispatching to the router (prevents Telegram retry storms).
- If `UpdateID` has been seen before (in-memory dedup set), acknowledge (HTTP 200) and
  discard without dispatching.

---

### ChannelsConfig (from `config/channels.yml`)

```
ChannelsConfig
├── Telegram
│   ├── Token           string   (env-var ref: "${TELEGRAM_BOT_TOKEN}")
│   ├── WebhookBaseURL  string   (env-var ref: "${TELEGRAM_WEBHOOK_BASE_URL}")
│   │                            Full base URL of the Cloudflare Tunnel endpoint,
│   │                            e.g. "https://haebee.example.com"
│   ├── WebhookSecret   string   (env-var ref: "${TELEGRAM_WEBHOOK_SECRET}")
│   │                            Random token verified on every inbound POST
│   └── Allowlist       []AllowlistEntry
└── (future channel types)
```

### RuntimeConfig (from `config/runtime.yml`)

```
RuntimeConfig
├── GatewayPort     int     (default 8080)
├── LogLevel        string  (debug | info | warn | error; default info)
└── ConfigReloadInterval  int  (seconds; default 10)
```
