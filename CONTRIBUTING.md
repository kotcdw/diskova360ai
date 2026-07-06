# Contributing to DiskovaAI

## Getting Started

1. Fork and clone the repo
2. Install Go 1.26+
3. Run `go mod tidy`
4. Run `go build ./cmd/diskovaai/` to verify compilation

## Development

### Structure

```
cmd/diskovaai/       - CLI entry point
cmd/diskovaai-server/ - Server binary
internal/
  agent/             - Agent execution loop & manager
  config/            - Configuration loading
  diff/              - LCS diff engine
  git/               - Git snapshot & undo/redo
  llm/               - LLM provider adapters (OpenAI, Anthropic, etc.)
  plugin/            - MCP & marketplace plugins
  server/            - HTTP API server
  session/           - SQLite session store
  skills/            - Slash command skills system
  token/             - Token counting & cost estimation
  tools/             - Tool registry & implementations
  tui/               - Bubble Tea TUI
  ws/                - WebSocket transport
web/                 - Web UI handler
pkg/types/           - Shared types
editors/vscode/      - VS Code extension
```

### Testing

```bash
# Run all tests
go test ./...

# Run with race detector
go test -race ./...

# Run benchmarks
go test -bench=. ./internal/diff/ ./internal/token/

# Run integration tests
go test ./internal/test/integration/
```

### Submitting a PR

- Run `go test ./...` before submitting
- Keep changes focused — one feature per PR
- Update tests for new functionality
- Update README if relevant

### Code Style

- Follow `gofmt` formatting
- Use `json.RawMessage` for dynamic JSON fields
- Bubble Tea models use the standard Init/Update/View pattern
- LLM providers implement `types.LLMProvider` interface
- Tools implement `types.Tool` interface
