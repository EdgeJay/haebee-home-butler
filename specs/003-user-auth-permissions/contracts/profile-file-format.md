# Contract: User Profile File Format

**Version**: 1.0  
**Feature**: 003-user-auth-permissions  
**Date**: 2026-04-15

---

## Overview

Each user who interacts with Haebee must have a profile file at:

```
workspace/users/USER_<platform>_<sender_id>.md
```

The file is a Markdown document with two required sections: `## Identity` and `## Permissions`. A third optional section `## Notes` may be added for agent context.

The engine parses this file on every authenticated inbound message. Fields not present are left at their zero values. The full file content is injected into the agent context as `RawMarkdown`.

---

## File Structure

```markdown
# <Display Name>

<!-- Copy this file to USER_<platform>_<sender_id>.md and fill in the details. -->

## Platform

<!-- One of the following values: Telegram, Whatsapp, Signal, Messenger, Slack -->

## Identity

- **Display Name**: Alice
- **Role**: owner

## Permissions

- manage_users
- run_automations
- view_status
- send_commands

## Notes

Alice is the owner. She prefers concise responses and uses UK English.
```

---

## Field Definitions

### `## Identity` section

| Markdown line              | UserProfile field | Valid values          | Required |
|----------------------------|-------------------|-----------------------|----------|
| `- **Display Name**: <v>`  | `DisplayName`     | Any non-empty string  | No       |
| `- **Role**: <v>`          | `Role`            | `owner` \| `invited`  | Yes      |

**Notes**:
- If `Role` is absent or has an unrecognised value, the engine treats it as `invited` and logs a warning.
- The engine overrides `Role` to `owner` if the sender's ID matches the `owner_id` field in `config/channels.yml`, regardless of what the file says (FR-004a). The file's `Role` field is informational only and cannot escalate privilege.

### `## Permissions` section

Each line of the form `- <permission_name>` declares one permission. Lines that begin with `- **` (bold formatting) are ignored. HTML comment lines are ignored.

**Example permissions** (not a fixed list — permissions are defined by skills and tools):

| Permission          | Grants access to                             |
|---------------------|----------------------------------------------|
| `manage_users`      | Approve, reject, or modify other user profiles |
| `run_automations`   | Trigger scheduled or manual automation tasks |
| `view_status`       | Query system health and status               |
| `send_commands`     | Send arbitrary commands to the agent         |
| `*`                 | Wildcard — all permissions (owner default)   |

---

## Parsing Behaviour

| Condition                                | Engine behaviour                                               |
|------------------------------------------|----------------------------------------------------------------|
| File exists, all fields present          | Normal resolution; role and permissions applied                |
| File exists, `Role` absent or invalid   | Role defaults to `invited`; WARN logged                       |
| File exists, `## Permissions` empty     | `Permissions = nil`; user has no explicit permissions          |
| File missing, sender is owner            | `Role = owner`, `Permissions = ["*"]`; WARN logged            |
| File missing, sender is allowed non-owner | `Role = invited`, `Permissions = nil`; WARN logged; owner alerted once |

---

## Versioning

This format is version 1.0. Changes to required fields or parsing rules constitute a breaking change and require an update to `USER_template.md` and this contract document.
