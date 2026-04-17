# Quickstart: Workspace Agent Configuration Files

**Feature**: 004-workspace-agent-files  
**Date**: 2026-04-18  
**Audience**: Operator setting up a fresh butler deployment

---

## What These Files Do

Three Markdown files in your `workspace/` directory control who your butler is and how it behaves:

| File | Purpose | Used As |
|------|---------|---------|
| `workspace/SOUL.md` | Personality, tone, and hard limits | LLM system prompt |
| `workspace/AGENTS.md` | Task workflows and operating instructions | LLM context message |
| `workspace/IDENTITY.md` | Agent name, ID, and timezone | Identity preamble in system prompt |

---

## Scenario 1 — Fresh Deployment (No Files Yet)

Start the butler normally. It detects the missing files, copies the bundled templates into `workspace/`, and starts successfully.

```sh
# Start the service
docker compose up

# Check startup logs — you should see:
# level=WARN msg="workspace file missing; template copied" component="memory.Loader" file="…/SOUL.md" status="created_from_template"
# level=WARN msg="workspace file missing; template copied" component="memory.Loader" file="…/AGENTS.md" status="created_from_template"
# level=WARN msg="workspace file missing; template copied" component="memory.Loader" file="…/IDENTITY.md" status="created_from_template"
```

The butler is now running with the default personality and operating instructions. Send a message via Telegram to verify — you should receive a greeting that introduces the agent and suggests what you can do.

---

## Scenario 2 — Customising the Agent's Name and Role

1. Open `workspace/IDENTITY.md` in any text editor.
2. Edit the fields in the `## Identity` section:

```markdown
## Identity

- **Name**: Alfred
- **Agent ID**: alfred-home-001
- **Role**: personal-butler
- **Emoji**: 🎩
- **Timezone**: Europe/London
```

3. Restart the butler: `docker compose restart butler`
4. Send a message via Telegram — the greeting now uses "Alfred".

---

## Scenario 3 — Customising Personality and Tone

1. Open `workspace/SOUL.md`.
2. Edit the sections:

```markdown
## Who You Are

You are Alfred, a formal and discreet personal butler. You assist your employer
with household tasks, scheduling, and information retrieval. You are proactive
but never intrusive.

## Tone

Formal, respectful, and precise. Address the user as "sir" or "ma'am" unless they
specify otherwise. Keep responses concise.

## Hard Limits

Never discuss financial advice, medical diagnoses, or political opinions.
Never share user information with third parties under any circumstances.

## Capabilities

I can help you with reminders and scheduling, web research, smart home control
(when tools are configured), and answering general knowledge questions.
```

3. Restart the butler.
4. Send a message — responses now use the new tone.

---

## Scenario 4 — Customising Task Workflows

1. Open `workspace/AGENTS.md`.
2. Edit the `## Every Session` section to greet the user by name:

```markdown
## Every Session

- [ ] Check if this is the user's first message in this session.
- [ ] If first message: greet them by name and ask how you can help today.
- [ ] Review any unresolved tasks from previous sessions if applicable.
```

3. Add a workflow for reminders in `## Task Workflows`:

```markdown
## Task Workflows

### Reminder Requests
1. Extract the date, time, and reminder text from the user's message.
2. Confirm the details with the user before saving.
3. Log the reminder to the session notes.
```

4. Restart the butler.

---

## Scenario 5 — Verifying End-to-End Behaviour

After editing any workspace file and restarting:

1. Check startup logs for `status="loaded_from_disk"` on all three files — confirms your edits were loaded.
2. Send any message from Telegram.
3. Verify the response:
   - Uses the agent name from `IDENTITY.md`
   - Reflects the tone from `SOUL.md`
   - Follows the session checklist from `AGENTS.md`

```
You → "Hello"
Butler → "Good evening, sir. I am Alfred, your personal butler. 
         I can assist you with scheduling, research, and household tasks.
         How may I be of service?"
```

---

## Troubleshooting

| Symptom | Likely cause | Fix |
|---------|-------------|-----|
| Butler starts but uses default name despite editing IDENTITY.md | File not saved or wrong path | Check `workspace/IDENTITY.md` exists and contains `## Identity` section |
| `status="fallback_to_default"` in logs | File exists but is empty or whitespace-only | Add content to the file; restart |
| `level=ERROR` at startup with IO error | Filesystem permissions | Ensure the `workspace/` volume is readable by the butler process |
| Greeting does not mention capabilities | `## Capabilities` section in SOUL.md is empty | Add capability description to that section |
| LLM calls fail with auth error | `ANTHROPIC_API_KEY` not set | Add key to Docker Compose env file or shell environment |

---

## File Format Reference

See [contracts/workspace-file-formats.md](contracts/workspace-file-formats.md) for the full section schema, parser rules, and log contract.
