# Implementation Plan: Agent Memory Files

**Branch**: `006-agent-memory-files` | **Date**: 2026-04-23 | **Spec**: [spec.md](spec.md)  
**Input**: Feature specification from `/specs/006-agent-memory-files/spec.md`

## Summary

This feature implements persistent per-user memory for the Haebee agent. After each exchange, a background goroutine makes a secondary LLM call to extract Durable Facts (user preferences, name, habits) and appends them to a per-user Markdown file in `workspace/memory/`. Future sessions read this file and inject it into the system prompt so the agent can greet users by name and recall their preferences without being told again. When a session's turn count exceeds a configurable threshold, a dated daily summary log is also written. All file I/O is implemented in Go; no new third-party libraries or Docker services are introduced.

## Technical Context

**Language/Version**: Go 1.26+  
**Primary Dependencies**: Go standard library (`os`, `bufio`, `path/filepath`, `sync`, `time`); `github.com/ollama/ollama/api` (existing); `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing for config)  
**Storage**: Filesystem — `workspace/memory/MEMORY_<channelType>_<senderID>.md`, `workspace/memory/MEMORY_<channelType>_<senderID>_<YYYY-MM-DD>.md`  
**Testing**: `go test` (standard library only, per Article VII)  
**Target Platform**: linux/amd64, linux/arm64, darwin/arm64  
**Project Type**: Background service / internal library extension  
**Performance Goals**: Fact extraction is asynchronous — user-visible reply latency is unchanged. File writes are append-only and complete in < 10ms on local disk.  
**Constraints**: Write failures must not surface to users (FR-010). Memory directory created at runtime; not assumed to pre-exist.  
**Scale/Scope**: Home-lab scale — 1–10 users, 1–20 messages per session.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Article | Requirement | Status | Notes |
|---------|-------------|--------|-------|
| I — Go only | All new code in Go; no shell scripts for business logic | ✓ PASS | File I/O is Go stdlib. "shell scripts" in user request was colloquial. |
| II — Portability | No hardcoded paths; workspaceDir is configurable | ✓ PASS | All paths constructed from `workspaceDir` runtime config value. |
| III — Config via files | New `memory_summary_threshold` in `config/runtime.yml`; memory files are Markdown | ✓ PASS | Consistent with `max_history_turns` pattern from feature 005. |
| IV — Docker | No new Docker services; `workspace/memory/` inside existing workspace named volume | ✓ PASS | Volume not modified; directory created at runtime inside existing mount. |
| V — Security | Writes scoped to `workspace/memory/`; write failures logged, never surfaced to user | ✓ PASS | `MemoryFilePath` always returns path under workspaceDir. |
| VI — Modularity | New code in `internal/memory/` and `internal/agent/`; gateway ← agent ← memory flow preserved | ✓ PASS | No new cross-package edges introduced. |
| VII — Testing | Unit tests for `UserMemoryStore` file I/O; unit tests for `MemoryExtractor` using stub client | ✓ PASS | No third-party test frameworks. |
| VIII — Observability | Extraction logged with component, session_id, user_id, action, fact_count | ✓ PASS | See contracts/memory-extractor.md logging requirements. |

**Post-design re-check**: All articles still pass. No violations requiring justification.

## Project Structure

### Documentation (this feature)

```text
specs/006-agent-memory-files/
├── plan.md              ← This file
├── spec.md              ← Feature specification
├── research.md          ← Phase 0: 9 architectural decisions
├── data-model.md        ← Phase 1: entities, file formats, relationships
├── quickstart.md        ← Phase 1: 6 integration scenarios
├── contracts/
│   ├── user-memory-store.md   ← UserMemoryStore API contract
│   └── memory-extractor.md    ← MemoryExtractor API contract and test requirements
└── tasks.md             ← Phase 2 output (NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
internal/memory/
├── user_memory.go          ← NEW: UserMemoryStore, DurableFact, SessionSummary
└── user_memory_test.go     ← NEW: unit tests for file I/O functions

internal/agent/
├── loop.go                 ← MODIFIED: inject ReadFacts into system prompt; launch MemoryExtractor goroutine
├── loop_test.go            ← MODIFIED: update TestDispatch_* stubs for new UserMemoryStore field
├── memory_extractor.go     ← NEW: MemoryExtractor with fact and summary extraction
└── memory_extractor_test.go← NEW: unit tests using stub ollamaChatClient and stub UserMemoryStore

internal/config/
├── loader.go               ← MODIFIED: MemorySummaryThreshold int field in RuntimeConfig
└── validator.go            ← MODIFIED: validate MemorySummaryThreshold >= 0

config/
└── runtime.yml             ← MODIFIED: add memory_summary_threshold: 20

cmd/haebee/
└── main.go                 ← MODIFIED: construct UserMemoryStore; pass to NewOllamaAgentLoop

workspace/memory/           ← RUNTIME: created by UserMemoryStore.AppendFacts on first write
  MEMORY_<channelType>_<senderID>.md              ← permanent per-user memory
  MEMORY_<channelType>_<senderID>_<YYYY-MM-DD>.md ← daily session log
```

**Structure Decision**: Follows the established Go internal/ package layout. New `UserMemoryStore` lives in `internal/memory/` (per Article VI: memory package handles "Workspace file loader, context trimmer, session store"). New `MemoryExtractor` lives in `internal/agent/` (it uses the LLM client and is part of the dispatch pipeline). No new packages introduced.
