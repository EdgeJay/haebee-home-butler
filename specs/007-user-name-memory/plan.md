# Implementation Plan: Agent User Name Memory

**Branch**: `007-user-name-memory` | **Date**: 2026-04-24 | **Spec**: [spec.md](./spec.md)
**Input**: Feature specification from `/specs/007-user-name-memory/spec.md`

## Summary

When the butler agent responds to a user message it checks the user's permanent memory file for a stored preferred name. If a name is found it is injected explicitly into the system prompt so the agent addresses the user by name throughout the session. If no name is found the system prompt instructs the agent to ask for it. After each exchange the background memory extractor already saves durable facts (including name facts) via an LLM extraction call; this feature extends that pipeline to detect name facts and write them to a dedicated `## Preferred Name` section in the memory file so they can be read back reliably on the next session.

## Technical Context

**Language/Version**: Go 1.26+  
**Primary Dependencies**: `github.com/ollama/ollama/api` (existing); Go stdlib `os`, `bufio`, `path/filepath`, `strings`, `sync` (existing)  
**Storage**: Filesystem — `workspace/memory/MEMORY_<channelType>_<senderID>.md` (existing from feature 006); extended with a `## Preferred Name` section  
**Testing**: `go test ./...` — Go standard toolchain only  
**Target Platform**: linux/amd64, linux/arm64, darwin/arm64  
**Project Type**: Service (butler engine, `internal/` package layout)  
**Performance Goals**: Name lookup adds no perceptible latency — pure file read + string scan, no network call  
**Constraints**: No new third-party dependencies; no changes to the `gateway.AgentLoop` interface  
**Scale/Scope**: Per-user memory file; single writer at a time (per-user mutex already in place)

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Article | Check | Status |
|---------|-------|--------|
| I — Go only | All changes in Go; no new language runtime | ✅ PASS |
| II — Portability | Pure file I/O, no OS-specific syscalls or hardcoded paths | ✅ PASS |
| III — Config via files | Preferred name stored in workspace Markdown memory file, not in source code | ✅ PASS |
| IV — Docker-first | No new services; workspace volume already declared | ✅ PASS |
| V — Security | Name read from user's own memory file; no cross-user access; no secrets involved | ✅ PASS |
| VI — Modularity | Changes in `internal/memory` and `internal/agent` only; no logic in main.go | ✅ PASS |
| VII — Testing | Unit tests for new memory methods and name-pattern parser; integration test for full dispatch flow | ✅ PASS |
| VIII — Observability | Debug logs on name lookup result; Info log when name is saved | ✅ PASS |

**Post-Phase 1 re-check**: No changes to constitution compliance status. No new infrastructure or cross-package import direction violations introduced.

## Project Structure

### Documentation (this feature)

```text
specs/007-user-name-memory/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
└── tasks.md             # Phase 2 output (/speckit.tasks — NOT created here)
```

### Source Code (repository root)

```text
internal/
  memory/
    user_memory.go         # + ReadPreferredName, WritePreferredName methods
    user_memory_test.go    # + tests for new methods and upsertPreferredName
    parser.go              # no changes (parseSections already handles ## sections)
  agent/
    loop.go                # + name lookup + system-prompt injection
    loop_test.go           # + tests for name-present and name-absent dispatch paths
    memory_extractor.go    # + name-fact detection → WritePreferredName call
    memory_extractor_test.go # + tests for name-fact detection
```

**Structure Decision**: Single project layout (`internal/` packages). No new packages required — all changes land in the existing `memory` and `agent` packages.

## Complexity Tracking

No constitution violations. No complexity justification needed.
