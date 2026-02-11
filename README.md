# hedgehog

Remote AI Agent Orchestrator. Run **Claude Code**, **Codex CLI**, and **Gemini CLI** from a single interface &mdash; locally via terminal or remotely via Telegram bot.

Hedgehog does **not** manage accounts or API keys. You install each CLI tool yourself, log into your own account, and hedgehog orchestrates them in headless mode.

```
       ╱╲  ╱╲  ╱╲  ╱╲
      ╱▓▓╲╱▓▓╲╱▓▓╲╱▓▓╲
     ╱▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓╲
    ┌────────────────────┐
    │   (◕)        (◕)   │
    │       ╲    ╱       │
    │        ╲  ╱        │
    │    ╰────╲╱────╯    │
    └────────────────────┘
         │  ════  │
         ╰────────╯
```

## Features

- **Council mode** &mdash; multi-agent discussion with 3-stage Karpathy pipeline (independent analysis → peer review → chairman synthesis)
- **Debate mode** &mdash; iterative Du et al. protocol with convergence detection
- **Live TUI dashboard** &mdash; Bubbletea alt-screen with per-agent spinners, streaming text preview, scrollable viewport
- **Telegram bot** &mdash; submit jobs, stream output, stop tasks remotely
- **Daemon** &mdash; background process with SQLite job persistence, security filtering, multi-agent job runner
- **One-shot mode** &mdash; `hedgehog run` for quick single-agent tasks

## Prerequisites

Install at least two of the following CLI tools and authenticate:

| Agent | Install | Auth |
|-------|---------|------|
| **Claude Code** | [claude.ai/download](https://claude.ai/download) | `claude auth login` |
| **Codex CLI** | `npm i -g @openai/codex` | `codex auth login` or set `CODEX_API_KEY` |
| **Gemini CLI** | `npm i -g @anthropic-ai/gemini-cli` | `gemini auth login` or Google Cloud auth |

Hedgehog calls these binaries in headless mode. It never touches your credentials &mdash; each CLI manages its own auth session.

## Install

```bash
git clone https://github.com/lubluniky/hedgehog.git
cd hedgehog
go build -o hedgehog .
```

Optionally move the binary to your PATH:

```bash
sudo mv hedgehog /usr/local/bin/
```

Requires **Go 1.21+**.

## Quick start

### 1. Setup

Interactive wizard that creates `~/.hedgehog/config.toml`:

```bash
hedgehog config init
```

It asks which agents to enable, default security level, and optionally a Telegram bot token.

Or configure manually:

```bash
hedgehog config set telegram.token "YOUR_BOT_TOKEN"
hedgehog config set telegram.user YOUR_TELEGRAM_USER_ID
hedgehog config set defaults.agent claude
hedgehog config set defaults.level work
```

### 2. Council &mdash; multi-agent discussion

```bash
# Council mode (3 stages: analysis → peer review → chairman synthesis)
hedgehog council "Should we use tabs or spaces?"

# Debate mode (iterative convergence)
hedgehog council "Best programming language for CLI tools" --mode debate --rounds 3

# Choose specific agents and chairman
hedgehog council "Review this architecture" --agents claude,codex --chairman claude

# Plain mode for pipes / CI (no TUI)
hedgehog council "What is 2+2?" --tui=false
```

The TUI shows live per-agent streaming, spinners, elapsed timers, and scrollable history. Navigate with `j`/`k`/arrows, quit with `q`.

### 3. Daemon + Telegram bot

Start the daemon from your project directory:

```bash
cd /path/to/your/project
hedgehog start
```

Then interact via Telegram:

```
/run explain the codebase structure
/run -codex -yolo fix the broken tests
/status
/output <job_id>
/stop <job_id>
/limits
/config
```

Stop the daemon:

```bash
hedgehog stop
```

### 4. One-shot run

```bash
hedgehog run "list all TODO comments" --agent claude --level safe
```

## Configuration

Config lives at `~/.hedgehog/config.toml`. See [`config.example.toml`](config.example.toml) for all options.

Key settings:

```toml
[telegram]
token = ""                    # Bot token from @BotFather
allowed_users = []            # Telegram user IDs (empty = open access)

[defaults]
agent = "claude"              # Default agent: claude, codex, gemini
level = "work"                # Default level: safe, work, yolo

[agents.claude]
binary = "claude"             # Binary name or path
enabled = true
```

### Security levels

| Level | Description |
|-------|-------------|
| `safe` | Read-only, research and review |
| `work` | Read + write, scoped tools |
| `yolo` | Full auto, no restrictions |

## Architecture

```
hedgehog
├── cmd/              # CLI commands (cobra)
├── internal/
│   ├── agent/        # Agent runners (claude, codex, gemini)
│   ├── bot/          # Telegram bot (go-telegram/bot)
│   ├── config/       # Config loading (viper)
│   ├── council/      # Multi-agent orchestration + TUI
│   ├── daemon/       # Background daemon
│   ├── job/          # Job manager + SQLite store
│   ├── security/     # Command filtering
│   └── ui/           # Terminal styling (lipgloss)
├── main.go
└── config.example.toml
```

## How it works

Hedgehog does **not** use any APIs directly. It spawns CLI processes (`claude`, `codex`, `gemini`) in headless/non-interactive mode, captures their stdout/stderr streams, and orchestrates the workflow.

This means:
- **Your accounts, your quotas** &mdash; hedgehog uses whatever plan you're on
- **No API keys in hedgehog config** &mdash; each CLI manages its own auth
- **Works offline** if the CLI supports it
- **Any CLI update** is picked up automatically

## License

MIT
