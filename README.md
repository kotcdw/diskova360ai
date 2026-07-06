# DiskovaAI

An open-source AI coding agent for the terminal, inspired by OpenCode. Written in Go.

## Quick Start

```bash
# Build
go build -o bin/diskovaai.exe ./cmd/diskovaai/
go build -o bin/diskovaai-server.exe ./cmd/diskovaai-server/

# Run TUI
set DISKOVA_OPENAI_KEY=sk-...
.\bin\diskovaai.exe

# Or run headless server
.\bin\diskovaai-server.exe
```

## Features

- **Multi-agent system** — Build (full access), Plan (read-only), Explore (search)
- **9 LLM providers** — OpenAI, Anthropic, Google Gemini, Ollama, Groq, Azure OpenAI, AWS Bedrock, LM Studio, Dynamic (OpenAI-compatible)
- **Tool registry** — File read/write/edit, bash execution, glob/grep search, LSP integration
- **MCP protocol** — Connect external tool servers via stdio
- **Bubble Tea TUI** — Chat interface with agent switching, multi-session management, colored diff view, token/cost tracking
- **Server mode** — HTTP/WS server on :4096 with REST API, SSE streaming, WebSocket transport
- **Web UI** — Dashboard on :4100 with streaming chat
- **VS Code extension** — Chat panel, session/agent management, status bar integration
- **Git integration** — Auto-snapshot before/after edits, /undo, /redo
- **Slash commands** — /model, /provider, /clear, /tokens, /sessions, /session, /diff, /undo, /redo, /help
- **Session persistence** — SQLite-backed conversation history per user
- **Server auth** — API key authentication, multi-user isolation
- **OAuth** — GitHub Copilot + ChatGPT Plus device flow login
- **Plugin marketplace** — Remote plugin registry, search, install/uninstall
- **Skills system** — Project-level `.diskovaai/skills/` plugins with slash command handlers
- **Diff engine** — LCS-based unified and side-by-side diff rendering
- **Token counter** — Per-session cost tracking with model-specific pricing
- **Docker** — Multi-stage alpine Dockerfile
- **CI/CD** — GitHub Actions with caching, matrix testing, race detection, coverage, benchmarks, multi-platform builds

## Installation

### From source (Go 1.26+)

```bash
git clone <repo-url> diskovaai
cd diskovaai
go build -o bin/diskovaai.exe ./cmd/diskovaai/
go build -o bin/diskovaai-server.exe ./cmd/diskovaai-server/
```

### Windows (install.ps1)

```powershell
powershell -ExecutionPolicy Bypass -File install.ps1
```

### Docker

```bash
docker build -t diskovaai/diskovaai .
docker run -e DISKOVA_OPENAI_KEY=sk-... -p 4096:4096 diskovaai/diskovaai
```

## Configuration

Set API keys via environment variables:

```
DISKOVA_OPENAI_KEY=sk-...
DISKOVA_ANTHROPIC_KEY=sk-ant-...
DISKOVA_GOOGLE_KEY=...
DISKOVA_OLLAMA_URL=http://localhost:11434
DISKOVA_GROQ_KEY=gsk-...
DISKOVA_AZURE_KEY=...
DISKOVA_AZURE_URL=https://<name>.openai.azure.com
DISKOVA_AZURE_DEPLOYMENT=gpt-4
DISKOVA_BEDROCK_ACCESS_KEY=...
DISKOVA_BEDROCK_SECRET_KEY=...
DISKOVA_BEDROCK_REGION=us-east-1
```

Or create `.diskovaai/diskovaai.json` or `~/.diskovaai/diskovaai.json`:

```json
{
  "agents": [
    {"id": "build", "name": "Build", "model": "gpt-4o", "provider": "openai", "tools": ["*"]},
    {"id": "plan", "name": "Plan", "model": "claude-sonnet-4", "provider": "anthropic", "tools": ["read", "grep", "glob"]},
    {"id": "explore", "name": "Explore", "model": "gemini-2.0-flash", "provider": "google", "tools": ["grep", "glob"]}
  ],
  "providers": {
    "openai": {"api_key": "sk-...", "base_url": "https://api.openai.com/v1"},
    "ollama": {"base_url": "http://localhost:11434"}
  },
  "server": {"host": "0.0.0.0", "port": 4096},
  "session": {"db_path": "~/.diskovaai/sessions.db"}
}
```

## Usage

### TUI Mode

```
.\bin\diskovaai.exe
```

| Key | Action |
|-----|--------|
| `Tab` | Switch agent (build/plan/explore) |
| `Enter` | Send message |
| `Ctrl+N` | New session |
| `Ctrl+D` | Delete current session |
| `Ctrl+S` | Toggle session list |
| `↑/↓` / `j/k` | Navigate session list |
| `r` | Rename session (in session list) |
| `d` | Delete session (in session list) |
| `Home` / `End` | Start/end of input |
| `Delete` | Forward delete |
| `Esc` | Close session list / diff view |
| `q` / `Ctrl+C` | Quit |

Slash commands: `/model`, `/provider`, `/session`, `/tokens`, `/sessions`, `/diff`, `/undo`, `/redo`, `/clear`, `/help`

### Server Mode

```bash
.\bin\diskovaai-server.exe
# Server starts on :4096, Web UI on :4100
```

### HTTP API

```
GET  /health                  → {"status":"ok"}
POST /sessions                → Create session
GET  /sessions                → List sessions
GET  /sessions/{id}           → Get session
DELETE /sessions/{id}         → Delete session
POST /sessions/{id}/chat      → SSE streaming chat
POST /sessions/{id}/undo      → Undo last git change
POST /sessions/{id}/redo      → Redo last undo
GET  /sessions/{id}/tokens    → Session token usage
GET  /agents                  → List agents
GET  /tokens                  → Total cost
GET  /ws                      → WebSocket
GET  /auth/providers          → OAuth providers
POST /auth/{provider}/login   → Start OAuth device flow
POST /auth/{provider}/poll    → Poll OAuth token
```

### WebSocket API

Connect to `ws://localhost:4096/ws`. Message types: `ping`, `chat`, `create_session`, `list_sessions`, `list_agents`.

### Web UI

Open http://localhost:4100 in browser. Full chat interface with SSE streaming, session management, agent switching.

### VS Code Extension

```bash
cd editors/vscode
npm install
npm run compile
# Install the extension from the out/ directory
```

## Project Structure

```
diskovaai/
├── cmd/
│   ├── diskovaai/              # CLI + TUI entry point
│   └── diskovaai-server/       # Headless server binary
├── internal/
│   ├── server/                 # HTTP/WS server (chi router)
│   ├── agent/                  # Agent system (build, plan, explore)
│   ├── llm/                    # 9 provider adapters
│   ├── tools/                  # Tool registry (filesystem, bash, search, LSP)
│   ├── session/                # SQLite session store
│   ├── tui/                    # Bubble Tea terminal UI
│   ├── auth/                   # API key auth + OAuth (GitHub/OpenAI)
│   ├── diff/                   # LCS diff engine
│   ├── token/                  # Token counter + cost tracking
│   ├── git/                    # Git auto-snapshot
│   ├── skills/                 # Plugin/skills system
│   ├── plugin/                 # MCP protocol + plugin marketplace
│   ├── ws/                     # WebSocket transport
│   ├── config/                 # Config management
│   ├── permission/             # Access control
│   └── test/integration/       # E2E integration tests
├── editors/vscode/             # VS Code extension (TypeScript + Go protocol)
├── web/                        # Web UI dashboard
├── pkg/types/                  # Shared domain types
├── .diskovaai/                 # Project-level config
├── packaging/                  # Package distribution (scoop, choco, brew)
├── .github/workflows/ci.yml    # CI/CD pipeline
├── Dockerfile                  # Multi-stage alpine build
└── install.ps1                 # Windows installer
```

## License

MIT
