# Hedgehog — Remote AI Agent Orchestrator

## Architecture Overview

```
                    ┌──────────────┐
                    │  Telegram    │
                    │  (you+phone) │
                    └──────┬───────┘
                           │
                    ┌──────▼───────┐
                    │  hedgehog    │
                    │  daemon      │
                    │  (long-run)  │
                    └──────┬───────┘
                           │
              ┌────────────┼────────────┐
              │            │            │
       ┌──────▼──┐  ┌──────▼──┐  ┌──────▼──┐
       │ Claude  │  │ Codex   │  │ Gemini  │
       │ Code    │  │ CLI     │  │ CLI     │
       │ -p mode │  │ exec    │  │ --non-i │
       └─────────┘  └─────────┘  └─────────┘
```

## Tech Stack

| Component       | Library                          | Why                                    |
|-----------------|----------------------------------|----------------------------------------|
| CLI framework   | cobra                            | Industry standard, composable commands |
| TUI/styling     | charmbracelet/lipgloss + huh     | Beautiful terminal output              |
| Telegram bot    | go-telegram/bot                  | Modern, clean API, actively maintained |
| Subprocess mgmt | os/exec + bufio.Scanner          | Native Go, goroutine-friendly          |
| Job persistence | modernc.org/sqlite (CGo-free)    | Zero external deps, pure Go SQLite     |
| Config          | spf13/viper + TOML               | Standard Go config management          |
| Logging         | charmbracelet/log                | Beautiful structured logging           |

## Project Structure

```
hedgehog/
├── main.go                          # entrypoint
├── go.mod
├── go.sum
├── config.example.toml              # example config
│
├── cmd/                             # cobra commands
│   ├── root.go                      # root command, global flags
│   ├── start.go                     # `hedgehog start` — run daemon
│   ├── run.go                       # `hedgehog run <prompt>` — one-shot task
│   ├── status.go                    # `hedgehog status` — list jobs
│   ├── stop.go                      # `hedgehog stop <job_id>`
│   ├── output.go                    # `hedgehog output <job_id>` — view output
│   ├── config_cmd.go                # `hedgehog config` — manage config
│   └── version.go                   # `hedgehog version`
│
├── internal/
│   ├── agent/                       # agent runners
│   │   ├── agent.go                 # Agent interface + types
│   │   ├── claude.go                # Claude Code runner
│   │   ├── codex.go                 # Codex CLI runner
│   │   ├── gemini.go                # Gemini CLI runner
│   │   └── registry.go             # agent registry
│   │
│   ├── bot/                         # telegram bot
│   │   ├── bot.go                   # bot setup + lifecycle
│   │   ├── handlers.go             # command handlers
│   │   ├── middleware.go            # auth middleware (user_id whitelist)
│   │   ├── formatter.go            # output formatting for telegram
│   │   └── keyboards.go            # inline keyboards
│   │
│   ├── daemon/                      # daemon orchestration
│   │   ├── daemon.go               # main daemon loop
│   │   └── signals.go              # graceful shutdown
│   │
│   ├── job/                         # job management
│   │   ├── manager.go              # JobManager — create, track, cancel
│   │   ├── model.go                # Job struct, Status enum
│   │   └── store.go                # SQLite persistence
│   │
│   ├── config/                      # configuration
│   │   ├── config.go               # Config struct + loading
│   │   └── defaults.go             # default values
│   │
│   ├── security/                    # security layer
│   │   ├── filter.go               # command blacklist filter
│   │   └── sandbox.go              # working dir restrictions
│   │
│   └── ui/                          # CLI UI components
│       ├── banner.go               # ASCII art banner
│       ├── styles.go               # lipgloss styles
│       ├── spinner.go              # progress spinners
│       └── table.go                # status tables
│
└── PLAN.md
```

## Implementation Plan — Detailed Tasks

### Phase 1: Foundation (tasks 1-5)

#### Task 1: Project scaffolding + CLI skeleton
- Initialize Go module, install deps
- Set up cobra root command with lipgloss banner
- Add `version`, `start`, `run`, `status`, `stop`, `output` subcommands (stubs)
- Beautiful `--help` output with lipgloss styling
- Files: main.go, cmd/*.go, internal/ui/*.go

#### Task 2: Configuration system
- Define Config struct with all fields (agents, security, telegram, defaults)
- TOML loading via viper
- `hedgehog config init` — generate example config
- `hedgehog config show` — display current config prettily
- Validation on load
- Files: internal/config/*.go, config.example.toml, cmd/config_cmd.go

#### Task 3: Agent interface + runners
- Define Agent interface:
  ```go
  type Agent interface {
      Name() string
      Run(ctx context.Context, opts RunOpts) (<-chan Event, error)
      Stop() error
      IsAvailable() bool
  }
  type RunOpts struct {
      Prompt      string
      WorkDir     string
      Level       SecurityLevel  // safe, work, yolo
      SessionID   string         // for --resume (claude)
      ExtraArgs   []string
  }
  type Event struct {
      Type    EventType  // text, tool_use, error, done
      Content string
      Raw     json.RawMessage
  }
  ```
- Implement ClaudeAgent:
  - `claude -p <prompt> --output-format stream-json --allowedTools <...>`
  - Level mapping: safe→read tools, work→read+write, yolo→--dangerously-skip-permissions
  - Parse stream-json events, emit Event structs
  - Support --resume via SessionID
- Implement CodexAgent:
  - `codex exec --json <prompt>`
  - Level mapping: safe→read-only, work→workspace-write, yolo→full-auto
  - Parse JSON Lines output
- Implement GeminiAgent:
  - `gemini --non-interactive --output-format ndjson <prompt>`
  - Level mapping: safe→no yolo, work/yolo→--yolo
  - Parse NDJSON output
- Agent registry for lookup by name
- Files: internal/agent/*.go

#### Task 4: Job manager + SQLite store
- Job model:
  ```go
  type Job struct {
      ID        string
      Agent     string
      Prompt    string
      Status    Status  // pending, running, completed, failed, cancelled
      Level     SecurityLevel
      WorkDir   string
      SessionID string
      Output    string
      CreatedAt time.Time
      UpdatedAt time.Time
  }
  ```
- JobManager:
  - Submit(prompt, agent, level) → Job
  - Cancel(jobID) → error
  - GetOutput(jobID) → string (streaming from buffer)
  - List() → []Job
  - Cleanup old jobs
- SQLite store with auto-migration
- In-memory output buffer per running job (ring buffer, last 10K lines)
- Files: internal/job/*.go

#### Task 5: Security layer
- Command blacklist filter:
  - Configurable patterns (regex)
  - Default blacklist: rm -rf /, push --force main, chmod 777, etc.
  - Check before subprocess launch AND scan agent output for dangerous commands
- Working directory sandbox:
  - Only allow execution in configured dirs
  - Validate paths don't escape sandbox
- Files: internal/security/*.go

### Phase 2: Telegram Bot (tasks 6-7)

#### Task 6: Telegram bot core
- Bot setup with go-telegram/bot
- Auth middleware — only whitelisted user IDs
- Command handlers:
  - `/start` — welcome + help
  - `/run <prompt>` — create job with default agent (claude) + level (work)
  - `/run_claude <prompt>`, `/run_codex <prompt>`, `/run_gemini <prompt>`
  - `/run -yolo <prompt>`, `/run -safe <prompt>` — level override
  - `/status` — list active/recent jobs (formatted table)
  - `/output <job_id>` — get current output
  - `/stop <job_id>` — cancel job
  - `/config` — show current config
- Inline keyboards for level selection
- Reply-to-continue: replying to a bot message → --resume with same session
- Files: internal/bot/*.go

#### Task 7: Live streaming to Telegram
- As agent produces output → batch updates every 3 seconds
- Use `editMessageText` to update existing message with latest output
- Truncate to Telegram's 4096 char limit (show last N lines)
- Final message: full output or file if too long
- Progress indicator while running
- Files: internal/bot/formatter.go, internal/bot/streamer.go

### Phase 3: Daemon (task 8)

#### Task 8: Daemon mode
- `hedgehog start` — launches daemon:
  - Starts Telegram bot polling
  - Initializes JobManager + SQLite
  - Loads config
  - Handles graceful shutdown (SIGINT/SIGTERM)
- `hedgehog run <prompt>` — local one-shot (no telegram, direct output to terminal)
  - Uses same agent runners
  - Beautiful TUI output with lipgloss
  - Live streaming in terminal
- Process management: PID file, prevent double-start
- Files: internal/daemon/*.go, cmd/start.go, cmd/run.go

### Phase 4: Polish (task 9)

#### Task 9: Beautiful CLI output + final polish
- ASCII art banner on startup
- Lipgloss-styled help, status tables, error messages
- Colored output per agent (claude=purple, codex=green, gemini=blue)
- Spinner animations for running jobs
- `hedgehog status` with beautiful table
- Comprehensive error messages
- Files: internal/ui/*.go

## Agent CLI Commands Reference

### Claude Code
```bash
# Level: safe (read-only)
claude -p "prompt" --output-format stream-json --allowedTools "Read,Glob,Grep,WebSearch,WebFetch"

# Level: work (read+write)
claude -p "prompt" --output-format stream-json --allowedTools "Read,Edit,Write,Glob,Grep,Bash(npm *),Bash(python *),Bash(node *),Bash(go *),Bash(git diff *),Bash(git status *),Bash(git log *),Bash(git add *),Bash(git commit *)"

# Level: yolo
claude -p "prompt" --output-format stream-json --dangerously-skip-permissions

# Continue session
claude -p "follow up" --resume <session_id> --output-format stream-json
```

### Codex CLI
```bash
# Level: safe
codex exec --sandbox read-only --json "prompt"

# Level: work
codex exec --sandbox workspace-write --json "prompt"

# Level: yolo
codex exec --full-auto --json "prompt"
```

### Gemini CLI
```bash
# Level: safe
gemini --non-interactive --output-format ndjson "prompt"

# Level: work / yolo
gemini --non-interactive --yolo --output-format ndjson "prompt"
```

## Config File (config.toml)

```toml
[daemon]
pid_file = "~/.hedgehog/hedgehog.pid"
db_path = "~/.hedgehog/jobs.db"
log_level = "info"

[telegram]
token = "BOT_TOKEN_HERE"
allowed_users = [123456789]

[defaults]
agent = "claude"
level = "work"
work_dir = "~/projects"

[agents.claude]
binary = "claude"
enabled = true

[agents.codex]
binary = "codex"
enabled = true

[agents.gemini]
binary = "gemini"
enabled = true

[security]
allowed_dirs = ["~/projects"]
blocked_patterns = [
    "rm -rf /",
    "rm -rf ~",
    "push --force.*main",
    "push --force.*master",
    "> /dev/",
    "chmod 777",
    "curl.*\\| bash",
    "wget.*\\| sh",
]
```
