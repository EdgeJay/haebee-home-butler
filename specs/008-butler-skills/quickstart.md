# Quickstart: Adding Skills to Haebee

**Feature**: 008-butler-skills  
**Audience**: Butler owner / home administrator

---

## What is a Skill?

A skill is a folder you place in the butler's workspace that teaches it a specialised capability. The butler reads the skill's instructions only when a user's request closely matches what the skill does — keeping the AI's context window lean.

---

## Creating Your First Skill

### 1. Create the skill folder

All skills live under `workspace/skills/`. The folder name is the skill's canonical identifier:

```
workspace/skills/
└── reminder/           ← your skill name (lowercase, hyphens only)
    └── SKILL.md        ← required
```

Folder name rules: lowercase letters, digits, and hyphens only. No spaces, no uppercase, no leading or trailing hyphens.

### 2. Write SKILL.md

Every skill needs a `SKILL.md` file with a YAML frontmatter block (between `---` lines) followed by the skill instructions in plain Markdown:

```markdown
---
name: reminder
description: >
  Set reminders and timed alerts. Use when the user wants to be notified
  at a specific time, schedule a recurring alert, or track a deadline.
metadata:
  allowed-roles: owner,invited
---

## Reminder Skill

When a user asks for a reminder:

1. Confirm the time and what they want to be reminded about.
2. Format the reminder as: "Got it — I'll remind you to [task] at [time]."
3. If no timezone is given, use the butler's configured local timezone.

### Examples

- "Remind me to take my medication at 8pm" → confirm time, acknowledge
- "Set an alarm for 7am tomorrow" → confirm time, acknowledge
```

### 3. Reload the registry

After placing the folder, tell the butler to reload:

> **You**: reload skills  
> **Butler**: ✅ Skill registry reloaded. 1 skill loaded: `reminder`.

The butler will scan `workspace/skills/`, validate your new skill, and make it available immediately.

---

## Restricting a Skill to Certain Users

Use `metadata.allowed-roles` to limit who can trigger a skill. Available roles: `owner`, `invited`.

```yaml
metadata:
  allowed-roles: owner        # only the owner can use this skill
```

Leave `metadata.allowed-roles` out entirely (or remove the metadata block) to make the skill available to everyone.

---

## Optional Supporting Files

Skills can include additional files the butler can reference when executing the skill:

```
workspace/skills/house-alarm/
├── SKILL.md
├── scripts/
│   └── arm.sh          # executable scripts (referenced in SKILL.md body)
├── references/
│   └── CODES.md        # lookup tables, reference data
└── assets/
    └── zones.yml       # configuration data
```

Reference these files in your `SKILL.md` body using relative paths:
```markdown
See [zone reference](references/CODES.md) for area codes.
```

---

## Checking Available Skills

Any user can ask the butler what skills are currently available to them:

> **You**: what skills do you have?  
> **Butler**: Here are my current skills:
> - **reminder** — Set reminders and timed alerts.
> - **shopping-list** — Manage your household shopping list.

Role-restricted skills are only listed for users who are permitted to use them.

---

## Viewing Skill Usage (Owner Only)

The owner can query how skills have been used:

> **You**: how many times was the reminder skill used this week?  
> **Butler**: The reminder skill was activated 5 times this week — 3 times by invited users and 2 times by you.

> **You**: show me skill usage summary  
> **Butler**: Skill usage this week:
> - reminder: 5 activations (invited: 3, owner: 2)
> - shopping-list: 2 activations (invited: 2, owner: 0)

---

## Removing a Skill

1. Delete or move the skill folder out of `workspace/skills/`.
2. Tell the butler: `reload skills`.

The skill is removed from the registry immediately. Usage history for the removed skill is preserved in `SKILL_ACTIVITY.log`.

---

## Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| Butler doesn't use the skill after reload | `name` field doesn't match folder name | Ensure `name: reminder` matches `workspace/skills/reminder/` |
| Skill is listed as invalid in logs | Missing required field or invalid characters in `name` | Check `SKILL.md` frontmatter |
| Butler asks "Did you mean…?" instead of just doing it | Request matches the skill at borderline confidence | Rephrase the skill `description` to be more specific |
| Non-owner can't access a skill | `metadata.allowed-roles` only includes `owner` | Add `invited` to the role list if intended |
