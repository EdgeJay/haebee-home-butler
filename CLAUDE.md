# haebee-home-butler Development Guidelines

Auto-generated from all feature plans. Last updated: 2026-04-30

## Active Technologies
- None — allowlist and user profiles are read from YAML/Markdown files; no (001-gateway)
- N/A for new services (third-party Docker images); butler remains Go 1.26+ (002-openobserve-logging)
- Named Docker volume `openobserve_data` mounted at `/data` in OpenObserve container (002-openobserve-logging)
- Go 1.26+ + Go standard library (`log/slog`, `sync`, `os`, `strings`, `time`); `go.yaml.in/yaml/v4` for config parsing (existing) (003-user-auth-permissions)
- Filesystem (workspace Markdown files, `config/runtime.yml`) (003-user-auth-permissions)
- Go 1.26 + `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing; for config parsing); Go standard library (`log/slog`, `sync`, `os`, `strings`, `time`) — no new third-party libraries (003-user-auth-permissions)
- Filesystem — `workspace/users/USER_<platform>_<senderID>.md`, `config/channels.yml`, `config/runtime.yml` (003-user-auth-permissions)
- Go 1.26+ + `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing); `github.com/anthropics/anthropic-sdk-go` (new — Anthropic official Go SDK for LLM calls) (004-workspace-agent-files)
- Filesystem — `workspace/SOUL.md`, `workspace/AGENTS.md`, `workspace/IDENTITY.md` (loaded at startup, held in memory) (004-workspace-agent-files)
- Go 1.26+ + `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing); `github.com/ollama/ollama/api` (new — official Ollama Go client for local LLM inference) (004-workspace-agent-files)
- Go 1.26 + `github.com/ollama/ollama/api` (existing); Go stdlib `sync`, `strings` (existing) (005-ollama-chat-history)
- In-memory (`sync.RWMutex` + `map[string][]ChatTurn`); no new infrastructure (005-ollama-chat-history)
- Go 1.26+ + Go standard library (`os`, `bufio`, `path/filepath`, `sync`, `time`); `github.com/ollama/ollama/api` (existing); `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing for config) (006-agent-memory-files)
- Filesystem — `workspace/memory/MEMORY_<channelType>_<senderID>.md`, `workspace/memory/MEMORY_<channelType>_<senderID>_<YYYY-MM-DD>.md` (006-agent-memory-files)
- Go 1.26+ + `github.com/ollama/ollama/api` (existing); Go stdlib `os`, `bufio`, `path/filepath`, `strings`, `sync` (existing) (007-user-name-memory)
- Filesystem — `workspace/memory/MEMORY_<channelType>_<senderID>.md` (existing from feature 006); extended with a `## Preferred Name` section (007-user-name-memory)
- Go 1.26 + `github.com/ollama/ollama/api` (existing — used for embeddings and chat); `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing — SKILL.md frontmatter parsing); Go stdlib `sync`, `os`, `bufio`, `path/filepath`, `strings`, `math`, `encoding/json` (008-butler-skills)
- Filesystem — `workspace/skills/<name>/SKILL.md` (skill definitions); `workspace/skills/SKILL_ACTIVITY.log` (append-only JSONL activation log) (008-butler-skills)

- Go 1.26+ + Go standard library (`net/http`, `log/slog`, `encoding/json`, `sync`, `context`, `os`); `go.yaml.in/yaml/v4` for YAML parsing; no other third-party runtime dependencies (001-gateway)

## Project Structure

```text
src/
tests/
```

## Commands

# Add commands for Go 1.26+

## Code Style

Go 1.26+: Follow standard conventions

## Recent Changes
- 008-butler-skills: Added Go 1.26 + `github.com/ollama/ollama/api` (existing — used for embeddings and chat); `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing — SKILL.md frontmatter parsing); Go stdlib `sync`, `os`, `bufio`, `path/filepath`, `strings`, `math`, `encoding/json`
- 007-user-name-memory: Added Go 1.26+ + `github.com/ollama/ollama/api` (existing); Go stdlib `os`, `bufio`, `path/filepath`, `strings`, `sync` (existing)
- 006-agent-memory-files: Added Go 1.26+ + Go standard library (`os`, `bufio`, `path/filepath`, `sync`, `time`); `github.com/ollama/ollama/api` (existing); `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing for config)


<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->
