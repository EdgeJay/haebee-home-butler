# haebee-home-butler Development Guidelines

Auto-generated from all feature plans. Last updated: 2026-04-15

## Active Technologies
- None — allowlist and user profiles are read from YAML/Markdown files; no (001-gateway)
- N/A for new services (third-party Docker images); butler remains Go 1.26+ (002-openobserve-logging)
- Named Docker volume `openobserve_data` mounted at `/data` in OpenObserve container (002-openobserve-logging)
- Go 1.26+ + Go standard library (`log/slog`, `sync`, `os`, `strings`, `time`); `go.yaml.in/yaml/v4` for config parsing (existing) (003-user-auth-permissions)
- Filesystem (workspace Markdown files, `config/runtime.yml`) (003-user-auth-permissions)
- Go 1.26 + `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing; for config parsing); Go standard library (`log/slog`, `sync`, `os`, `strings`, `time`) — no new third-party libraries (003-user-auth-permissions)
- Filesystem — `workspace/users/USER_<platform>_<senderID>.md`, `config/channels.yml`, `config/runtime.yml` (003-user-auth-permissions)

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
- 003-user-auth-permissions: Added Go 1.26 + `go.yaml.in/yaml/v4 v4.0.0-rc.4` (existing; for config parsing); Go standard library (`log/slog`, `sync`, `os`, `strings`, `time`) — no new third-party libraries
- 003-user-auth-permissions: Added Go 1.26+ + Go standard library (`log/slog`, `sync`, `os`, `strings`, `time`); `go.yaml.in/yaml/v4` for config parsing (existing)
- 002-openobserve-logging: Added N/A for new services (third-party Docker images); butler remains Go 1.26+


<!-- MANUAL ADDITIONS START -->
<!-- MANUAL ADDITIONS END -->
