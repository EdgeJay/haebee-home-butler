# Alice Example

<!-- NAMING CONVENTION
Save this file as: USER_<platform>_<sender_id>.md

Platform prefix examples:
  Telegram → USER_telegram_123456789.md
  WhatsApp → USER_whatsapp_123456789.md

The sender_id must match the numeric or string ID the messaging platform
assigns to the sender. For Telegram this is the numeric user ID visible in
bot update payloads (the `from.id` field).
-->

## Platform

Telegram

## Identity

- **Display Name**: Alice
- **Role**: owner

<!-- Role must be one of:
  owner   – full wildcard access; the engine grants this only when the
            sender's ID matches owner_id in config/channels.yml regardless
            of what this file declares.
  invited – explicit permission list applies (see ## Permissions below).
-->

## Permissions

<!-- List one permission per line as a plain bullet (- permission_name).
Lines starting with "- **" or HTML comments are ignored by the parser.
Remove permissions the user should not have; add new ones as needed. -->

- manage_users
- run_automations
- view_status
- send_commands

## Notes

Alice is the primary owner. She prefers concise responses and uses UK English.
