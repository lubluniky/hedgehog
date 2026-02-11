// Package daemon provides the long-running hedgehog process that manages
// agents, jobs, and the Telegram bot.
package daemon

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/lubluniky/hedgehog/internal/agent"
	"github.com/lubluniky/hedgehog/internal/bot"
	"github.com/lubluniky/hedgehog/internal/config"
	"github.com/lubluniky/hedgehog/internal/job"
	"github.com/lubluniky/hedgehog/internal/ui"
	"github.com/charmbracelet/lipgloss"
	clog "github.com/charmbracelet/log"
)

// Daemon is the main hedgehog process. It initialises the agent registry,
// job store, job manager, and (optionally) the Telegram bot.
type Daemon struct {
	cfg      *config.Config
	registry *agent.Registry
	store    *job.Store
	manager  *job.Manager
	workDir  string
	log      *clog.Logger
}

// registryAdapter wraps agent.Registry to satisfy job.AgentProvider.
type registryAdapter struct {
	r *agent.Registry
}

func (a *registryAdapter) Get(name string) (agent.Agent, bool) {
	ag, err := a.r.Get(name)
	if err != nil {
		return nil, false
	}
	return ag, true
}

// NewDaemon creates a Daemon from the given configuration but does not start
// anything yet. Call Start to begin processing.
func NewDaemon(cfg *config.Config) (*Daemon, error) {
	logger := clog.New(os.Stderr)
	switch cfg.Daemon.LogLevel {
	case "debug":
		logger.SetLevel(clog.DebugLevel)
	case "warn":
		logger.SetLevel(clog.WarnLevel)
	case "error":
		logger.SetLevel(clog.ErrorLevel)
	default:
		logger.SetLevel(clog.InfoLevel)
	}

	// Ensure the directory for the database exists.
	dbDir := filepath.Dir(cfg.Daemon.DbPath)
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		return nil, fmt.Errorf("creating db directory: %w", err)
	}

	store, err := job.NewStore(cfg.Daemon.DbPath)
	if err != nil {
		return nil, fmt.Errorf("opening job store: %w", err)
	}

	registry := agent.NewRegistry()
	// Apply binary overrides from config.
	if ag, err := registry.Get("claude"); err == nil {
		ag.(*agent.ClaudeAgent).Binary = cfg.Agents.Claude.Binary
	}
	if ag, err := registry.Get("codex"); err == nil {
		ag.(*agent.CodexAgent).Binary = cfg.Agents.Codex.Binary
	}
	if ag, err := registry.Get("gemini"); err == nil {
		ag.(*agent.GeminiAgent).Binary = cfg.Agents.Gemini.Binary
	}

	manager := job.NewManager(store, &registryAdapter{r: registry})

	// Working directory = where the daemon was launched.
	workDir, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("getting working directory: %w", err)
	}

	return &Daemon{
		cfg:      cfg,
		registry: registry,
		store:    store,
		manager:  manager,
		workDir:  workDir,
		log:      logger,
	}, nil
}

// Manager returns the daemon's job manager.
func (d *Daemon) Manager() *job.Manager {
	return d.manager
}

// Registry returns the daemon's agent registry.
func (d *Daemon) Registry() *agent.Registry {
	return d.registry
}

// Start runs the daemon until the context is cancelled.
func (d *Daemon) Start(ctx context.Context) error {
	fmt.Println(ui.Banner())
	fmt.Println()

	d.printAgentStatus()
	d.printLoginWarnings()

	fmt.Println(ui.RenderKeyValue("  Work dir", d.workDir))
	fmt.Println()

	if d.cfg.Telegram.Token != "" && d.cfg.Telegram.Token != "BOT_TOKEN_HERE" {
		tgBot, err := bot.New(d.cfg, d.manager, d.workDir)
		if err != nil {
			d.log.Error("failed to create Telegram bot", "err", err)
		} else {
			d.log.Info("starting Telegram bot")
			go tgBot.Start(ctx)
		}
	} else {
		d.log.Warn("No Telegram bot token configured — running without Telegram")
	}

	d.log.Info("daemon started", "db", d.cfg.Daemon.DbPath)
	fmt.Println()

	<-ctx.Done()

	d.log.Info("shutting down...")
	return d.Shutdown()
}

// Shutdown cleanly stops the daemon.
func (d *Daemon) Shutdown() error {
	return d.manager.Close()
}

// printAgentStatus displays which agents are available.
func (d *Daemon) printAgentStatus() {
	headerStyle := lipgloss.NewStyle().
		Foreground(ui.PrimaryColor).
		Bold(true)

	fmt.Println(headerStyle.Render("  Agent Status"))
	fmt.Println()

	agents := []struct {
		name    string
		style   lipgloss.Style
		enabled bool
	}{
		{"claude", ui.ClaudeStyle, d.cfg.Agents.Claude.Enabled},
		{"codex", ui.CodexStyle, d.cfg.Agents.Codex.Enabled},
		{"gemini", ui.GeminiStyle, d.cfg.Agents.Gemini.Enabled},
	}

	for _, a := range agents {
		ag, err := d.registry.Get(a.name)
		if err != nil {
			continue
		}

		status := ui.Error.Render("not found")
		if !a.enabled {
			status = ui.Muted.Render("disabled")
		} else if ag.IsAvailable() {
			status = ui.Success.Render("ready")
		}

		fmt.Printf("    %s  %s\n", a.style.Render(fmt.Sprintf("%-8s", a.name)), status)
	}
	fmt.Println()
}

// printLoginWarnings checks if enabled agents are logged in and prints loud
// warnings for those that aren't.
func (d *Daemon) printLoginWarnings() {
	type loginInfo struct {
		name    string
		style   lipgloss.Style
		enabled bool
		binary  string
		hint    string
	}

	agents := []loginInfo{
		{"claude", ui.ClaudeStyle, d.cfg.Agents.Claude.Enabled, d.cfg.Agents.Claude.Binary, "claude auth login"},
		{"codex", ui.CodexStyle, d.cfg.Agents.Codex.Enabled, d.cfg.Agents.Codex.Binary, "codex auth login  (or set CODEX_API_KEY)"},
		{"gemini", ui.GeminiStyle, d.cfg.Agents.Gemini.Enabled, d.cfg.Agents.Gemini.Binary, "gemini auth login (or use gcloud auth)"},
	}

	var warnings []string
	for _, a := range agents {
		if !a.enabled {
			continue
		}
		if _, err := exec.LookPath(a.binary); err != nil {
			warnings = append(warnings, fmt.Sprintf("    %s  %s",
				a.style.Render(fmt.Sprintf("%-8s", a.name)),
				ui.Muted.Render("→  "+a.hint),
			))
		}
	}

	if len(warnings) > 0 {
		box := lipgloss.NewStyle().
			BorderStyle(lipgloss.RoundedBorder()).
			BorderForeground(ui.RunningColor).
			Padding(0, 1).
			MarginLeft(2)

		var content strings.Builder
		content.WriteString(ui.Warning.Render("  LOGIN REQUIRED") + "\n")
		content.WriteString(ui.Muted.Render("  The following agents are not installed or not in PATH:") + "\n\n")
		for _, w := range warnings {
			content.WriteString(w + "\n")
		}
		content.WriteString("\n" + ui.Muted.Render("  Install & authenticate before sending tasks."))

		fmt.Println(box.Render(content.String()))
		fmt.Println()
	}
}
