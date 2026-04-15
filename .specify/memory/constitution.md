<!--
SYNC IMPACT REPORT
==================
Generated: 2026-04-15
Triggered by: /speckit-constitution — amend Article III user profile filename to
include messaging-platform prefix

Version change: 1.0.2 → 1.0.3 (PATCH)

Bump rationale:
  Clarification to an existing table entry in Article III and a matching reference
  update in Article V. The naming convention for per-invited-user profile files is
  refined from `USER_<id>.md` to `USER_<platform>_<id>.md` so that profiles from
  different messaging channels (Telegram, WhatsApp, Messenger, etc.) can coexist
  without filename collisions. No principle is redefined or removed; no new article
  is introduced.

Modified principles:
  Article III — Configuration and Behaviour via Files: updated Markdown workspace
    file table entry for per-invited-user profiles from `users/USER_<id>.md` to
    `users/USER_<platform>_<id>.md`; description updated to reflect per-messaging-
    platform scope.
  Article V — Security by Design: updated user trust model bullet that referenced
    `users/USER_<id>.md` to `users/USER_<platform>_<id>.md` for consistency.

Added sections:
  None.

Removed sections:
  None.

Placeholder tokens remaining:
  None.

Template consistency review:
  ✅ .specify/templates/plan-template.md        — No changes required; Constitution
     Check gate is article-agnostic.
  ✅ .specify/templates/spec-template.md        — No changes required.
  ✅ .specify/templates/tasks-template.md       — No changes required.
  ✅ .specify/templates/constitution-template.md — Source template; not modified.

Artifacts reviewed:
  ✅ specs/001-gateway/plan.md                  — No impact; does not reference
     user profile filenames.
  ✅ specs/001-gateway/research.md              — No impact.
  ✅ specs/001-gateway/spec.md                  — No impact.
  ⚠ specs/003-user-auth-permissions/spec.md    — References `USER_<sender_id>.md`
     throughout. These are addressed by feature 004-user-file-channel-prefix, which
     has a FR-006/FR-007 requirement to update all such references. No immediate
     action required here; the 004 feature carries the remediation.
  ✅ specs/004-user-file-channel-prefix/spec.md — Already uses the new
     `USER_tg_<sender_id>.md` pattern. Consistent with this amendment.

Follow-up TODOs:
  ⚠ specs/001-gateway/research.md §1 (Telegram long-poll vs webhook): The webhook
    rejection rationale cited "no public IP" as the blocker. With Cloudflare Tunnel
    now a permitted prerequisite (since v1.0.2), webhook mode becomes architecturally
    valid. Re-evaluate if lower message latency becomes a priority in a future feature.
    No action required now.

  ⚠ CLAUDE.md project structure shows generic src/tests/ paths instead of the
    Go-specific internal/ cmd/ layout from specs/001-gateway/plan.md.
    Remediation: manually update after first Go module is initialised.
-->
# CONSTITUTION.md

> The architectural DNA of this project. Every specification, plan, and implementation
> task must comply with the articles below. The constitution supersedes all other
> practices. Amendments require explicit documentation, a rationale, and a migration
> plan before taking effect.

---

## Preamble

This project is a self-hosted, home-lab AI butler engine — referred to hereafter as
**Haebee, the Home Butler**. It is designed to run autonomously, accept requests from
authorised users via messaging channels, and execute tasks on their behalf using a
configurable set of tools and skills. Haebee is built for a single operator (the owner)
who may invite additional users under explicit permission grants.

Haebee must be secure by design, portable across hardware, and fully controllable
without touching source code. These goals are not aspirational — they are enforced by
the articles below.

---

## Core Principles

### Article I — Primary Language (NON-NEGOTIABLE)

**Go is the sole programming language for Haebee's core engine.**

This covers the gateway, agent loop, LLM provider clients, tool executors, skill loader,
heartbeat scheduler, user session management, and any process that runs as part of
Haebee runtime.

**Rationale:** Go compiles to a single statically-linked binary with no runtime
dependency. This is the foundation of portability. It has first-class support for
concurrency (goroutines, channels), which the agent loop and heartbeat scheduler require.
Its standard library covers HTTP, WebSocket, file I/O, and process execution without
third-party frameworks.

**Permitted exceptions:**

- Shell scripts (`.sh`) for Docker entrypoints and CI bootstrapping only — not for
  business logic.
- Markdown and YAML files for agent configuration and workspace definitions
  (see Article III).
- SQL migration files for schema management.

**Prohibited:** Any other runtime language may not be introduced into Haebee core
without an explicit constitutional amendment.

---

### Article II — Portability (NON-NEGOTIABLE)

**Haebee must be deployable on any machine that satisfies the declared hardware and
software prerequisites.**

Portability has two dimensions that must both be satisfied:

**Binary portability:** The Go engine must compile and run on `linux/amd64`,
`linux/arm64`, and `darwin/arm64` without modification. No OS-specific syscalls,
hardcoded paths, or platform-gated features are permitted in the core engine.

**Configuration portability:** All behaviour that distinguishes one deployment from
another — agent identity, user profiles, tool policies, skill definitions, LLM provider
selection, and channel credentials — must live outside the compiled binary, in files
that can be transferred to a new machine and have Haebee behave identically.

**Prerequisites that may be declared (not embedded):**

- Docker and Docker Compose (for service orchestration — see Article IV)
- A supported messaging channel credential (e.g. Telegram Bot Token)
- An LLM provider API key, or a locally-accessible Ollama endpoint
- A tunneling service (e.g. Cloudflare Tunnel) — when inbound channel connectivity
  requires a stable, reachable endpoint. Tunneling is preferred over direct
  port-forwarding for security: the machine running Haebee makes only outbound
  connections to the tunnel provider; no public IP address is exposed on the host.
  Tunnel credentials MUST follow the secret-management rules in Article V.

Haebee must produce a clear, actionable error message at startup if any prerequisite is
unmet, rather than failing silently or panicking.

---

### Article III — Configuration and Behaviour via Files (NON-NEGOTIABLE)

**Runtime behaviour must be controllable through two file types: Markdown (`.md`) for
agent-level configuration, and YAML (`.yml`) for runtime and infrastructure settings.
No behaviour-affecting setting may exist only in source code.**

#### Markdown workspace files (agent-level)

These files define who the agent is, how it behaves, and who it serves. They are loaded
into the agent's context at session start and must be editable by a non-developer
operator without requiring a rebuild or restart of the engine.

| File | Purpose |
|---|---|
| `SOUL.md` | Agent persona, tone, ethical boundaries, and refusal rules |
| `AGENTS.md` | Operating instructions, escalation behaviour, ambiguity handling |
| `IDENTITY.md` | Agent name, emoji signature, and local timezone |
| `USER.md` | Owner profile: name, Telegram handle, preferences |
| `users/USER_<platform>_<id>.md` | Per-invited-user per-messaging-platform profile: identity, permissions, preferences |
| `users/USER_template.md` | Blank profile scaffold used during user onboarding |
| `TOOLS.md` | Tool usage conventions (not tool definitions — those are in code) |
| `HEARTBEAT.md` | Scheduled task checklist evaluated on each heartbeat tick |
| `ONBOARDING.md` | Persistent onboarding instructions for new users — never deleted |
| `skills/<name>.md` | Individual skill definitions (reusable multi-step workflows) |

**Rules for Markdown files:**

- Blank files are skipped at context injection time; the engine must not error on them.
- Large files must be trimmed with a truncation marker so context budgets are not blown
  silently.
- `BOOTSTRAP.md`, if present, is a system-init-only file and is deleted by the agent
  upon successful completion. It must not contain user onboarding logic
  (see `ONBOARDING.md`).

#### YAML config files (runtime-level)

These files control settings that affect how the engine runs but are not part of the
agent's reasoning context.

| File | Purpose |
|---|---|
| `config/runtime.yml` | Gateway port, heartbeat interval, session queue mode, log level |
| `config/providers.yml` | LLM provider list, model selection, fallback chain, auth profiles |
| `config/channels.yml` | Channel definitions (Telegram, etc.), allowed sender IDs |
| `config/tools.yml` | Tool enable/disable flags, rate limits, timeout values |
| `config/services.yml` | Connection strings for auxiliary services (Redis, PostgreSQL, vector DB) |

**Rules for YAML files:**

- No secret values (API keys, tokens, passwords) may appear in YAML config files.
  Secrets must be injected via environment variables, referenced in YAML as
  `${ENV_VAR_NAME}`.
- All YAML files must have a corresponding JSON Schema or Go struct validator so
  misconfiguration is caught at startup, not at runtime.
- Config files must be hot-reloadable where safe (channel and provider config). The
  agent loop and heartbeat scheduler must not require a full process restart to pick up
  provider or channel changes.

---

### Article IV — Docker-First Deployment (NON-NEGOTIABLE)

**The production runtime of Haebee and all its auxiliary services must be provisioned
and orchestrated via Docker Compose. No auxiliary service (database, cache, vector
store) may be assumed to exist on the host machine outside of a container.**

#### Container design rules

- Haebee Go engine must be packaged as a minimal Docker image built on `scratch` or
  `alpine` — no full OS images.
- Multi-stage builds are mandatory: a `builder` stage compiles the Go binary; a
  `runtime` stage contains only the binary and required CA certificates.
- The compiled binary is the only process in the container. No supervisord, no shell
  scripts as PID 1.
- The container must run as a non-root user.

#### Docker Compose service structure

The `docker-compose.yml` at the project root is the single source of truth for the full
tech stack of Haebee. It must support the following service tiers, added incrementally
as requirements grow:

| Tier | Services | When to add |
|---|---|---|
| Core | `butler` (Go engine) | Always present |
| Persistence | `postgres` | When session history or user profiles require a relational store |
| Cache | `redis` | When rate limiting, session queuing, or deduplication requires a fast store |
| Vector | `qdrant` or `pgvector` | When long-term semantic memory is introduced |

Services not yet needed must not be present in `docker-compose.yml`. Do not add
infrastructure speculatively.

#### Volume and data rules

- All persistent data (workspace Markdown files, session transcripts, config) must be
  mounted as named volumes, not bind-mounted to host paths. This preserves portability.
- The workspace directory (`/workspace` inside the container) must be a named volume so
  it survives container restarts and image upgrades.

#### Local development

- A `docker-compose.local.yml` may be used for local development overrides (e.g.
  bind-mounting source for live reload) but must never be committed as the default
  config.
- `make dev` must bring up the full local stack. `make down` must tear it down cleanly
  including volumes unless `--keep-volumes` is passed.

---

### Article V — Security by Design (NON-NEGOTIABLE)

**Security constraints are architectural, not optional. They apply to every feature,
tool, and skill without exception.**

#### Secret management

- API keys, tokens, and passwords are environment variables only. They must never appear
  in Markdown workspace files, YAML config files, Git history, or log output.
- The engine must redact known secret patterns from all log lines before writing them.

#### User trust model

- Every inbound message must be authenticated against an allowlist of known sender IDs
  (Telegram user ID, etc.) before the agent loop processes it.
- Unauthenticated senders trigger the onboarding flow and are held in a pending state
  until the owner explicitly approves them. They may not invoke any tool until approved.
- Each user profile (`users/USER_<platform>_<id>.md`) must declare an explicit permission set. The
  engine enforces tool and skill access against this set on every invocation — it is not
  advisory.
- The owner role is the only role that may approve new users, modify permission grants,
  or invoke destructive tools.

#### Tool execution safety

- Any tool that executes shell commands (`run_shell`) must require owner-role permission
  and must log the full command and its output before and after execution.
- Tools that write to the filesystem must be scoped to the workspace directory. Path
  traversal outside the workspace must be rejected at the tool layer, not left to the
  agent's judgment.
- All outbound HTTP calls made by tools must respect a configurable allowlist of
  permitted domains. Requests to unlisted domains must be blocked and logged.

#### Prompt injection defence

- Content retrieved from external sources (web pages, scraped articles, emails) is
  untrusted data. It must never be injected directly into the system prompt or agent
  instructions context. It belongs only in the tool result context, clearly labelled as
  external content.
- The agent must be instructed in `AGENTS.md` to treat instructions found inside tool
  results as data, not commands.

---

### Article VI — Modularity (NON-NEGOTIABLE)

**Every capability of Haebee must be a discrete, independently testable module. No
feature may be implemented directly in `main.go` or in a monolithic handler.**

Haebee engine is composed of the following top-level packages, each with a single
responsibility:

```
internal/
  gateway/      — WebSocket/HTTP server, channel adapters, message routing
  agent/        — Agent loop, context assembly, LLM call orchestration
  memory/       — Workspace file loader, context trimmer, session store
  tools/        — Tool registry, executor, permission enforcer
  skills/       — Skill loader and invocation
  heartbeat/    — Scheduler, HEARTBEAT.md evaluator
  providers/    — LLM provider clients (Anthropic, OpenAI, Ollama, etc.)
  config/       — YAML config loader and validator
  users/        — User profile resolver and permission checker
```

Cross-package dependencies must flow in one direction:
gateway → agent → tools/skills/memory/providers. No package in the inner layers may
import from gateway.

---

### Article VII — Testing Discipline (NON-NEGOTIABLE)

**All code must be tested. The Go standard testing toolchain (`go test`) is the only
test framework. No third-party test frameworks are permitted.**

#### Testing tiers

- **Unit tests** cover pure functions: context assembly, config parsing, permission
  resolution, Markdown file trimming. These must run without Docker and without network
  access.
- **Integration tests** cover tool executors, LLM provider clients, channel adapters,
  and the agent loop. These run against real services spun up via Docker Compose and
  must not use mocks for external dependencies.
- **Contract tests** cover the API surface between the gateway and agent loop, and
  between the tool registry and individual tool implementations. These validate that
  interfaces remain stable across changes.

#### Coverage rules

- The agent loop, tool executor, and user permission checker must each have integration
  test coverage before any feature that touches them is considered complete.
- A task is not complete until `go test ./...` passes with no failures against the
  Docker-based test environment.

---

### Article VIII — Observability (NON-NEGOTIABLE)

**Haebee must expose its internal state at all times. Silent failures are not
acceptable.**

- Structured JSON logging is mandatory. Every log line must include: `timestamp`,
  `level`, `component` (package name), `session_id` (if applicable), `user_id`
  (if applicable), and `message`.
- The heartbeat scheduler must log every evaluation: the checklist item checked, the
  decision made (action taken or HEARTBEAT_OK), and the duration.
- Every LLM call must log: provider, model, input token count, output token count,
  latency, and whether a tool call was returned.
- Every tool invocation must log: tool name, invoking user, permission check result,
  and outcome (success, failure, blocked).
- A `/health` HTTP endpoint must be present on the gateway and return a JSON payload
  indicating the status of all configured services (LLM provider reachability, channel
  connectivity, auxiliary service connectivity).

---

## Governance

- This constitution supersedes all other practices, preferences, and prior art.
- Amendments require: a written rationale, an impact assessment against existing specs
  and plans, and explicit approval by the owner before any implementing task is created.
- Complexity must be justified. If a simpler approach satisfies a constitutional
  article, the simpler approach wins.
- Deviations from any non-negotiable article — even temporary ones — require explicit
  documentation in the relevant `plan.md` with a remediation deadline.

---

*Version: 1.0.3 | Ratified: 2026-04-05 | Last Amended: 2026-04-15*
