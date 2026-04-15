# Quickstart: User Auth, Authorisation and Permissions Controls

**Feature**: 003-user-auth-permissions  
**Date**: 2026-04-15

---

## Setting up a new user profile

1. Copy the template:
   ```bash
   cp workspace/users/USER_template.md workspace/users/USER_<platform>_<sender_id>.md
   ```

   For example if you are setting up file for Telegram user with ID 12345, the command will look like:
   ```bash
   cp workspace/users/USER_template.md workspace/users/USER_telegram_12345.md
   ```

2. Fill in the fields:
   ```markdown
   ## Platform

   Telegram

   ## Identity
   
   - **Display Name**: Alice
   - **Role**: invited
   
   ## Permissions
   
   - view_status
   - send_commands
   ```

3. Save the file. The engine reads the profile on the next inbound message from that sender — no restart required.

---

## Setting up the owner profile

The owner is identified by the `owner_id` field in `config/channels.yml`:

```yaml
telegram:
  owner_id: "123456789"
  allowlist:
    - sender_id: "123456789"
      channel_type: telegram
      label: "owner"
```

The `owner_id` field is the authoritative source for owner detection — it is separate from the allowlist. Create the owner's profile file:

```bash
cp workspace/users/USER_template.md workspace/users/USER_telegram_123456789.md
```

Set `Role: owner` and list all desired permissions. If the file is missing, the engine grants the owner a wildcard (`*`) permission set and logs a warning.

---

## Configuring the standoff window for unauthorised senders

In `config/runtime.yml`:

```yaml
standoff_duration: "30m"
```

Accepted format: any Go duration string (`"15m"`, `"1h"`, `"2h30m"`). Default is `"1h"` if absent.

When an unauthorised sender contacts Haebee:
- Their message is silently dropped (no reply).
- The owner is alerted once.
- Further messages within the standoff window are silently dropped with no additional alerts.
- After the window expires, the next message from that sender triggers a fresh owner alert.

---

## Verifying permission resolution

Run the unit tests for the users package:

```bash
go test ./internal/users/...
```

To confirm a specific profile file parses correctly, check the structured logs after sending a test message from the sender. Look for:

```json
{"level":"INFO","component":"gateway.Router","msg":"user profile resolved","user_id":"...","role":"owner","permissions":["manage_users","run_automations"]}
```

---

## What happens when a profile file is missing for an allowed sender

1. The sender can still message Haebee but is treated as `invited` with no permissions.
2. The owner receives a one-time alert: *"Allowed sender <name> (<id>) has no profile file. Please create workspace/users/USER_telegram_<id>.md to grant permissions."*
3. Once the profile file is created, the next message from that sender resolves correctly and the alert is cleared.
