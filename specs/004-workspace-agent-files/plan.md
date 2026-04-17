# Implementation Plan: Workspace Agent Configuration Files

**Branch**: `004-workspace-agent-files` | **Date**: 2026-04-18 | **Spec**: [spec.md](spec.md)  
**Input**: Feature specification from `/specs/004-workspace-agent-files/spec.md`

## Summary

Load three Markdown workspace files (`SOUL.md`, `AGENTS.md`, `IDENTITY.md`) at service startup, parse their named sections into typed Go structs, wire `SOUL.md` as the LLM system prompt and `AGENTS.md` as contextual instructions, and introduce a real `AgentLoop` implementation backed by a locally-running Ollama instance to replace the current `StubAgentLoop` — enabling end-to-end agent responses driven by workspace file content.

## Technical Context

**Language/Version**: Go 1.26+  
**Primary Dependencies**: `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing); `github.com/ollama/ollama/api` (new — official Ollama Go client for local LLM inference)  
**Storage**: Filesystem — `workspace/SOUL.md`, `workspace/AGENTS.md`, `workspace/IDENTITY.md` (loaded at startup, held in memory)  
**Testing**: Go standard `testing` package + `go test -race`  
**Target Platform**: Linux/amd64, Linux/arm64, Darwin/arm64  
**Project Type**: Long-running service (home-butler engine)  
**Performance Goals**: Workspace file load + parse completes within 1 second at startup (files are well under 1 MB)  
**Constraints**: No new third-party parsing libraries; section parsing reuses the line-by-line `##` heading approach already established in `internal/users/resolver.go`; Ollama endpoint URL injected via `OLLAMA_BASE_URL` environment variable (defaults to `http://localhost:11434`)  
**Scale/Scope**: Single process, single operator deployment

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-checked after Phase 1 design.*

| Article | Requirement | Status | Notes |
|---------|-------------|--------|-------|
| I — Go only | All new code in Go | ✅ PASS | `internal/memory/`, `internal/agent/`, `internal/providers/` all Go |
| II — Portability | Files outside binary; compiles on linux/amd64, arm64, darwin/arm64 | ✅ PASS | Workspace files mounted as named Docker volume; Go embed for templates |
| III — Config via files | SOUL.md, AGENTS.md, IDENTITY.md are explicitly listed in Article III | ✅ PASS | These are the canonical workspace files; loading them is required |
| IV — Docker-first | Workspace files in named volume; no host-path bind mounts | ✅ PASS | Existing `workspace/` directory maps to named Docker volume |
| V — Security | Ollama base URL via `OLLAMA_BASE_URL` env var; no API key required for local inference; no secrets in workspace files | ✅ PASS | URL resolved in `internal/providers/`; default `http://localhost:11434` used when var is unset |
| VI — Modularity | New packages follow the `internal/` layout from the constitution | ✅ PASS | `internal/memory/` (loader), `internal/agent/` (loop), `internal/providers/` (Ollama client) |
| VII — Testing | Unit tests for parsers + fallback logic; integration test for agent loop dispatch | ✅ PASS | Parsers are pure functions; agent loop integration test requires a running Ollama instance |
| VIII — Observability | Load status logged with `component`, `file`, `status` fields | ✅ PASS | Structured logs at startup and on each LLM call per Article VIII |

**No violations. Gate passes.**

## Project Structure

### Documentation (this feature)

```text
specs/004-workspace-agent-files/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── workspace-file-formats.md
└── tasks.md             # Phase 2 output (/speckit.tasks — not created here)
```

### Source Code (repository root)

```text
internal/
  config/
    loader.go            # (existing) — add OLLAMA_BASE_URL env var expansion
  gateway/
    agentloop.go         # (existing) — interface unchanged
    router.go            # (existing) — no changes needed
  memory/                # NEW — workspace agent file loading and parsing
    loader.go            # WorkspaceConfig type; Load() function; startup wiring
    soul.go              # AgentSoul parser
    agents.go            # AgentProcedures parser
    identity.go          # AgentIdentity parser
    loader_test.go       # Unit tests: parse, fallback, empty, missing
    soul_test.go
    agents_test.go
    identity_test.go
    templates/           # Embedded template files (go:embed)
      SOUL.md
      AGENTS.md
      IDENTITY.md
  agent/                 # NEW — real AgentLoop implementation
    loop.go              # OllamaAgentLoop struct implementing AgentLoop
    loop_test.go         # Integration test (requires running Ollama instance)
  providers/             # NEW — Ollama LLM client
    ollama.go            # Client struct; Chat() method; startup health check
    ollama_test.go       # Unit tests with mock HTTP server

workspace/
  SOUL.md                # Updated: operator-facing template (replaces empty placeholder)
  AGENTS.md              # Updated: operator-facing template (replaces empty placeholder)
  IDENTITY.md            # Updated: operator-facing template (replaces empty placeholder)

cmd/
  haebee/
    main.go              # Updated: load workspace files + wire OllamaAgentLoop
```

**Structure Decision**: Extends the existing `internal/` package layout. Three new packages align with the constitution's declared package list (`memory`, `agent`, `providers`). The `internal/memory/` package is co-located with embedded template files via `go:embed`. The `internal/workspace/` package (existing `ReadFile` wrapper) is reused by `internal/memory/` for filesystem reads. `internal/providers/` wraps the official Ollama Go client and issues a health-check on startup per Article II.

## Complexity Tracking

No constitution violations. No complexity justification required.
