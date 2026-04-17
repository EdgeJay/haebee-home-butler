# Contract: Resolver Interface

**Version**: 1.0  
**Feature**: 003-user-auth-permissions  
**Date**: 2026-04-15

---

## Overview

`internal/users.Resolver` is the single point of user profile resolution in the engine. The gateway router calls `Resolve` after a sender passes the allowlist check.

---

## Interface

```go
// Resolve returns the UserProfile for senderID on channelType.
//
// isOwner must be true when the caller has determined that senderID matches the
// owner_id field in the channel configuration. When true, the returned profile
// always carries UserRoleOwner regardless of what the profile file declares.
//
// channelType is used to construct the platform prefix in the filename
// (e.g. "telegram" → prefix "telegram", producing USER_telegram_<senderID>.md).
//
// Resolve is safe for concurrent use.
func (r *Resolver) Resolve(senderID, channelType string, isOwner bool) UserProfile
```

---

## Behaviour Contract

| isOwner | Profile file state  | Returned Role    | Returned Permissions | Side effects                         |
|---------|---------------------|------------------|----------------------|--------------------------------------|
| `true`  | File exists         | `UserRoleOwner`  | Parsed from file     | None                                 |
| `true`  | File missing        | `UserRoleOwner`  | `["*"]`              | WARN log (missing owner profile)     |
| `false` | File exists         | `UserRoleInvited`| Parsed from file     | None                                 |
| `false` | File missing        | `UserRoleInvited`| `nil`                | WARN log (missing invited profile)   |

---

## Caller Responsibilities

The **router** (`gateway.Router`) is responsible for:

1. Comparing `msg.SenderID == cfg.Telegram.OwnerID` to determine if the current sender is the owner. The `Allowlist.Owner()` method is not used for this purpose.
2. Passing the result as `isOwner` to `Resolve`, along with `msg.ChannelType`.
3. After receiving a profile with `Permissions == nil` and `isOwner == false`, checking `MissingProfileStore` and alerting the owner if not already alerted (FR-016).

`Resolver.Resolve` does **not** send alerts or interact with the gateway. It only reads files and returns a struct.

---

## Constraints

- `Resolver` must not import any `internal/gateway` package.
- `Resolver` is safe for concurrent use without external locking.
- `Resolver` does not cache results; every call reads from disk. Caching, if needed, is the caller's responsibility.
