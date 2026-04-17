# Research: Workspace Agent Configuration Files

**Feature**: 004-workspace-agent-files  
**Date**: 2026-04-18  
**Status**: Complete — all decisions resolved

---

## 1. Section Parsing Strategy

**Decision**: Reuse the line-by-line `## ` heading scanner already established in `internal/users/resolver.go`.

**Rationale**: The project already has a working, tested section parser for Markdown files. Introducing a third-party Markdown library (goldmark, blackfriday) would add a dependency with no benefit for the structured, predictable templates this feature uses. The existing pattern extracts named sections into string buffers, which is all that is needed to assemble system prompts and context strings.

**Pattern**:
```
for each line:
  if line starts with "## ":
    currentSection = trimPrefix(line, "## ")
  else:
    append line to buffer[currentSection]
```

**Alternatives considered**:
- `github.com/yuin/goldmark` (full Markdown AST parser): over-engineered for key-value and freeform section extraction; adds a dependency.
- `regexp`-based heading detection: fragile against multi-level headings (`###`), no benefit over the existing approach.

---

## 2. Template Embedding Strategy

**Decision**: Use Go's `//go:embed` directive to embed the three template files into the binary from `internal/memory/templates/`.

**Rationale**: Embedding guarantees the fallback templates are always available regardless of the working directory or Docker image layout. The files are small (well under 100 KB each). `go:embed` is part of the standard library since Go 1.16 and requires no additional dependencies. The embedded content is the fallback of last resort — it is used only when the operator-facing `workspace/*.md` files are missing or empty.

**Embedding pattern**:
```go
//go:embed templates/SOUL.md
var defaultSoulTemplate string

//go:embed templates/AGENTS.md
var defaultAgentsTemplate string

//go:embed templates/IDENTITY.md
var defaultIdentityTemplate string
```

**Alternatives considered**:
- Hardcoded string constants in Go source: makes template content invisible to non-developer operators; harder to maintain.
- Separate `templates/` directory at project root (not embedded): requires Docker image to include the directory; breaks the guarantee that the binary is self-sufficient.

---

## 3. LLM Provider — Ollama (Local Inference)

**Decision**: Use `github.com/ollama/ollama/api` (official Ollama Go client) as the primary LLM provider for User Story 5.

**Rationale**: Haebee is a self-hosted, home-lab butler. The constitution (Article II) explicitly lists "a locally-accessible Ollama endpoint" as a valid declared prerequisite, alongside an LLM provider API key. Local inference via Ollama is the more natural primary choice for this deployment model: it requires no recurring API cost, no outbound API key management, and no dependency on third-party cloud availability. Privacy-sensitive home-lab data stays on the local machine. The constitution does not mandate any specific cloud provider; Ollama is architecturally the better fit for the self-hosted philosophy.

**Ollama API details**:
- Ollama exposes an OpenAI-compatible REST API at `http://localhost:11434` by default.
- The official Go client (`github.com/ollama/ollama/api`) provides typed request/response structs, streaming support, and context cancellation — no manual JSON marshalling needed.
- System prompts and multi-turn messages use the same structure as the Anthropic/OpenAI API: a `system` field + a `messages` array.

**Model**: `qwen3.5:4b` by default (efficient 4B parameter model, runs well on consumer hardware with 4 GB VRAM or less). Configurable via `config/providers.yml` (stub already exists in the repo). The operator may swap to any Ollama-supported model (e.g. `llama3.2`, `mistral`, `gemma3`) by editing the config without restarting.

**Environment variable**: `OLLAMA_BASE_URL` — defaults to `http://localhost:11434` if not set. May be overridden in Docker Compose for remote Ollama instances. Never written to any workspace file.

**Startup validation**: On startup, `internal/providers/` MUST issue a `GET /api/tags` health check against the Ollama endpoint. If the check fails, the service logs a structured ERROR and exits with a clear actionable message ("Ollama not reachable at {url} — start Ollama or set OLLAMA_BASE_URL"), satisfying Article II's requirement for actionable startup errors.

**Alternatives considered**:
- `github.com/anthropics/anthropic-sdk-go` (Anthropic Claude API): valid cloud fallback when local inference is unavailable or insufficient. Introduce via `config/providers.yml` provider switching in a future feature; not the primary path for a self-hosted home-lab deployment.
- Raw `net/http` calls to the Ollama API: avoids the client dependency but requires manual JSON marshalling and response parsing. The official client adds no transitive dependencies beyond the Ollama binary itself.
- `github.com/sashabaranov/go-openai` (OpenAI-compatible client): works against Ollama's OpenAI-compatible endpoint but is an unofficial third-party wrapper with no Ollama-specific typing. Prefer the official client.
- OpenAI GPT API: cloud-only, incurs cost, misaligns with the self-hosted philosophy.

---

## 4. System Prompt vs Context Assembly

**Decision**: SOUL.md assembled content → `system` field of Anthropic API request. AGENTS.md assembled content → prepended as the first `user`-role message with a clear label ("# Agent Operating Instructions") before conversation history.

**Rationale**: The Anthropic Messages API has a dedicated `system` parameter that is not part of the conversation turns array. SOUL.md (persona, tone, hard limits) is exactly this kind of permanent instruction that belongs in the system prompt. AGENTS.md (task workflows, startup checklist, memory rules) is procedural context that benefits from being visible in the messages array so the model can reference it when following task workflows. Prepending it as the first user message before conversation history is the standard "stuffed context" pattern for procedural instructions.

**Message structure per LLM call**:
```
System: [SOUL.md assembled content]
Messages:
  [0] user: "# Agent Operating Instructions\n[AGENTS.md assembled content]"
  [1] user: "[actual user message]"
  ... conversation history
```

**Alternatives considered**:
- AGENTS.md in system prompt alongside SOUL.md: possible, but conflates identity/values with procedures. Keeping them separate preserves future flexibility to swap procedures without touching the persona.
- AGENTS.md as an assistant message: semantically incorrect; the model should treat it as context it received, not as something it said.

---

## 5. AgentIdentity Usage

**Decision**: IDENTITY.md fields (name, agent ID, role, emoji, timezone) are parsed into an `AgentIdentity` struct and injected into the SOUL.md system prompt assembly as a preamble — not sent as a separate message.

**Rationale**: The identity context (who the agent is, what its name is) is most naturally part of the system prompt preamble: "You are [Name], a [Role]…". Injecting it as a preamble to the assembled SOUL.md ensures every LLM call knows the agent's name without the operator needing to repeat it in SOUL.md itself.

**Assembly pattern**:
```
[Identity preamble: "You are {Name} ({Role}). Your agent ID is {AgentID}."]
[blank line]
[SOUL.md assembled content]
```

---

## 6. Startup Sequencing

**Decision**: Workspace file loading is synchronous during `main()` startup, before the gateway accepts connections. No goroutine-based lazy loading.

**Rationale**: File I/O at startup is fast (local filesystem, small files). Synchronous loading guarantees FR-012: "loading must complete before the service begins accepting inbound messages." It also simplifies error handling — if loading fails in a way that cannot be recovered (e.g., template embedded content is corrupted, which cannot happen), the process exits cleanly with a log.

**Error handling**:
- File missing → copy template to disk, log WARN, use template content
- File empty/whitespace → log WARN, use template in-memory (do not overwrite)
- File read error (permissions, IO) → log ERROR, exit process (fail-fast; operators must fix the environment)

---

## 7. Concurrency Safety

**Decision**: `WorkspaceConfig` (the struct returned from loading all three files) is immutable after startup. It is safe to share across goroutines without locks.

**Rationale**: Files are loaded once, parsed into value types (strings, struct fields), and never mutated post-load. Live-reload is explicitly out of scope. Immutability is enforced by returning a value type or a pointer to a struct with no setter methods.

---

## 8. Greeting Behaviour (US5)

**Decision**: No special greeting code path. The greeting emerges from the LLM's interpretation of SOUL.md, which will include a section instructing the agent to greet and introduce itself on first contact. The AGENTS.md template will include a "Every Session" startup item to check if this is a new user and offer suggestions.

**Rationale**: Hard-coding a greeting response in Go code would duplicate logic that belongs in the workspace files. The entire point of this feature is that operator-editable files drive agent behaviour. A greeting instruction in SOUL.md is simpler, fully operator-controllable, and doesn't require special-casing in the dispatch path.
