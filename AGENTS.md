# AGENTS.md

## Project Overview

gotify2pushplus is a Gotify plugin that forwards messages to pushplus platform for WeChat Official Accounts delivery.

## Code Style

- Use 2 spaces for indentation
- Follow Go standard conventions
- Use camelCase for YAML configuration keys (e.g., `timeoutSeconds`, `gotifyBaseURL`)

## Architecture

- `main.go`: Single-file plugin implementation
  - `Plugin` struct: Main plugin instance with thread-safe access via `sync.RWMutex`
  - `Config` struct: User configuration with yaml tags
  - WebSocket streaming (primary) with ping/pong heartbeat and HTTP polling (fallback) for message retrieval
  - Webhook endpoint for external integrations
  - Context-based request cancellation support

## Concurrency Model

- `sync.RWMutex` protects `config` and `httpClient` access
- `sync.Once` ensures safe channel closure in `Disable()`
- `running` flag tracks goroutine lifecycle
- WebSocket uses read deadlines for graceful shutdown

## Key Interfaces

Implements Gotify plugin interfaces:
- `plugin.Plugin`: Enable/Disable lifecycle
- `plugin.Configurer`: Configuration management with URL validation
- `plugin.Displayer`: UI instructions
- `plugin.Webhooker`: Custom HTTP endpoints
- `plugin.Storager`: Persistent state (last message ID)

## Build

Plugin must be built with `-buildmode=plugin`. Use gotify/build Docker image to ensure Go version compatibility:

```bash
docker run --rm -v "$PWD:/proj" -w /proj gotify/build:go1.24-linux-amd64 \
  go build -a -installsuffix cgo -ldflags "-w -s" -buildmode=plugin -o gotify2pushplus-linux-amd64.so
```

## References

- [Gotify Plugin Documentation](https://gotify.net/docs/plugin)
- [pushplus API](https://www.pushplus.plus/)
